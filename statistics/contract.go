// Package statistics reads configured optimizer statistics preferences and
// automatic collection metadata from an already admitted Oracle session.
package statistics

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// Reader supplies a complete result from the caller's admitted session.
type Reader interface {
	Query(context.Context, session.Statement) (session.Result, error)
}

// Request supplies source options, a caller-owned reference and buffered bounds.
type Request[Options any] struct {
	Options   Options
	Reference reference.Reference
	Limits    rowset.Limits
}

// Provenance scopes one observation to its connected dictionary or package.
// Complete describes transport completion within the selected scope.
type Provenance struct {
	Source        string                  `json:"source"`
	OracleVersion string                  `json:"oracle_version"`
	Scope         string                  `json:"scope"`
	Complete      bool                    `json:"complete"`
	Owner         string                  `json:"owner,omitempty"`
	Table         string                  `json:"table,omitempty"`
	Deployment    HighFrequencyDeployment `json:"deployment,omitempty"`
	Window        *ExecutionWindow        `json:"window,omitempty"`
}

// Result retains typed rows in source order.
type Result[Row any] struct {
	Provenance Provenance
	Rows       []Row
}

var (
	ErrUnsupportedVersion = errors.New("unsupported Oracle statistics source version")
	ErrUnsupportedScope   = errors.New("unsupported Oracle statistics source scope")
	ErrInvalidRequest     = errors.New("invalid Oracle statistics request")
	ErrInvalidEvidence    = errors.New("invalid Oracle statistics evidence")
	ErrSourceInaccessible = projection.ErrSourceInaccessible
	ErrSourceUnavailable  = projection.ErrSourceUnavailable
)

// Error retains the source name and underlying cause without printing SQL or binds.
type Error struct {
	Source string
	cause  error
}

func (e *Error) Error() string { return "Oracle statistics fact read failed (" + e.Source + ")" }
func (e *Error) Unwrap() error { return e.cause }

type plan[T any] struct {
	sql          string
	args         []any
	schema       []rowset.Column
	provenance   Provenance
	decodeRow    func(record) (T, bool)
	validateRows func([]T) bool
}

func newPlan[T any](version, source, scope string, major int, names ...string) (plan[T], string) {
	p := plan[T]{provenance: Provenance{Source: source, OracleVersion: version, Scope: scope}}
	for _, name := range names {
		p.schema = append(p.schema, rowset.Column{Name: name, Kind: rowset.Text})
	}
	if major >= 12 {
		p.schema = append(p.schema, rowset.Column{Name: "SOURCE_CON_ID", Kind: rowset.Integer})
		return p, ", TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID')) AS SOURCE_CON_ID"
	}
	return p, ""
}

type record struct {
	index     map[string]int
	values    []session.Value
	container *session.Value
}

func (r record) value(name string) session.Value { return r.values[r.index[name]] }

func (p plan[T]) decode(result session.Result) (Result[T], error) {
	index, ok := projection.TypedColumns(result, p.schema)
	if !ok {
		return Result[T]{}, ErrInvalidEvidence
	}
	rows := make([]T, 0, len(result.Rows))
	var container *session.Value
	for _, values := range result.Rows {
		r := record{index: index, values: values}
		if col, ok := index["SOURCE_CON_ID"]; ok {
			v := values[col]
			if v.Null || !numeric.IsUnsignedInteger(v.Text) || (container != nil && *container != v) {
				return Result[T]{}, ErrInvalidEvidence
			}
			r.container = &v
			container = &v
		}
		row, ok := p.decodeRow(r)
		if !ok {
			return Result[T]{}, ErrInvalidEvidence
		}
		rows = append(rows, row)
	}
	if p.validateRows != nil && !p.validateRows(rows) {
		return Result[T]{}, ErrInvalidEvidence
	}
	return Result[T]{Provenance: p.provenance, Rows: rows}, nil
}

func read[T, O any](ctx context.Context, reader Reader, request Request[O], p plan[T]) (Result[T], error) {
	if nilReader(reader) || request.Reference.Validate() != nil {
		return Result[T]{}, ErrInvalidRequest
	}
	limits, err := rowset.Resolve(request.Limits)
	if err != nil {
		return Result[T]{}, err
	}
	if err := ctx.Err(); err != nil {
		return Result[T]{}, p.wrap(err)
	}
	raw, err := reader.Query(ctx, session.Statement{Reference: request.Reference, Text: p.sql, Args: p.args})
	if err := errors.Join(projection.ClassifySourceError(err), ctx.Err()); err != nil {
		return Result[T]{}, p.wrap(err)
	}
	if !projection.FitsBufferedLimits(raw, limits) {
		return Result[T]{}, p.wrap(rowset.ErrCapacity)
	}
	result, err := p.decode(raw)
	if err := errors.Join(err, ctx.Err()); err != nil {
		return Result[T]{}, p.wrap(err)
	}
	result.Provenance.Complete = true
	return result, nil
}

func (p plan[T]) rows(ctx context.Context, q rowset.Queryer) (*sql.Rows, error) {
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	return rows, p.wrap(projection.ClassifySourceError(err))
}

func (p plan[T]) json(ctx context.Context, q rowset.Queryer, limits rowset.Limits) (json.RawMessage, error) {
	provenance := p.provenance
	provenance.Complete = true
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, p.sql, p.args...), p.schema, limits, rowset.EnvelopeOptions{
		Provenance: provenance,
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(r session.Result) error {
			_, err := p.decode(r)
			return err
		}),
	})
	return payload, projection.WrapEnvelopeErrorExcept(err, func(cause error) error {
		return p.wrap(projection.ClassifySourceError(cause))
	}, "limits", "header")
}

func (p plan[T]) wrap(err error) error {
	if err == nil {
		return nil
	}
	return &Error{Source: p.provenance.Source, cause: err}
}

func nilReader(reader Reader) bool {
	if reader == nil {
		return true
	}
	v := reflect.ValueOf(reader)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return v.IsNil()
	default:
		return false
	}
}

func releaseMajor(version string, floor int) (int, error) {
	major, ok := oracleversion.LegacyFactMajor(version)
	if !ok || major < floor {
		return 0, ErrUnsupportedVersion
	}
	return major, nil
}

func exactText(text string) bool {
	return text != "" && len(text) <= 128 && utf8.ValidString(text) && !strings.ContainsRune(text, 0)
}

func present(value session.Value) bool { return !value.Null && value.Text != "" }

func exactPredicate(column, bind string) string {
	return "NLSSORT(" + column + ", 'NLS_SORT=BINARY') = NLSSORT(" + bind + ", 'NLS_SORT=BINARY')"
}
