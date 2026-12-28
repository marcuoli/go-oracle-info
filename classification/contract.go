package classification

import (
	"context"
	"encoding/json/jsontext"
	"errors"
	"reflect"
	"slices"
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

var (
	ErrInvalidRequest     = errors.New("invalid classification request")
	ErrInvalidEvidence    = errors.New("invalid classification evidence")
	ErrUnsupportedVersion = errors.New("unsupported classification release")
)

// Options selects raw evidence in one admitted container. Names are usernames
// for Users and object names for Objects. Only Objects accepts/requires Owners.
type Options struct {
	Context Context
	Owners  []string
	Names   []string
}

type Request struct {
	Options   Options
	Reference reference.Reference
	Limits    rowset.Limits
}

type Reader interface {
	Query(context.Context, session.Statement) (session.Result, error)
}

type Provenance struct {
	Source        string   `json:"source"`
	Scope         string   `json:"scope"`
	OracleVersion string   `json:"oracle_version"`
	Owners        []string `json:"owners,omitempty"`
	Names         []string `json:"names,omitempty"`
	Complete      bool     `json:"complete"`
}

// ReadError keeps the original cause available for private inspection.
type ReadError struct{ cause error }

func (e *ReadError) Error() string { return "Oracle classification read failed" }
func (e *ReadError) Unwrap() error { return e.cause }

type plan struct {
	query      string
	args       []any
	schema     []rowset.Column
	provenance Provenance
}

func (p *plan) filter(field string, names []string) (string, error) {
	if len(names) > 1000 {
		return "", ErrInvalidRequest
	}
	if len(names) == 0 {
		return "", nil
	}
	keys := make([]string, len(names))
	for i, name := range names {
		if !validName(name) {
			return "", ErrInvalidRequest
		}
		p.args = append(p.args, name)
		keys[i] = "NLSSORT(:" + strconv.Itoa(len(p.args)) + ", 'NLS_SORT=BINARY')"
	}
	return "NLSSORT(" + field + ", 'NLS_SORT=BINARY') IN (" + strings.Join(keys, ",") + ")", nil
}

func (p *plan) selectColumns(columns []string, flag bool, where, order string) {
	if flag {
		columns = append(columns, "ORACLE_MAINTAINED")
	}
	fields := make([]string, len(columns))
	for i, col := range columns {
		fields[i] = col + " AS " + col
		p.schema = append(p.schema, rowset.Column{Name: col, Kind: rowset.Text})
	}
	p.query = "SELECT " + strings.Join(fields, ", ") + " FROM SYS." + p.provenance.Source
	if where != "" {
		p.query += " WHERE " + where
	}
	p.query += " ORDER BY " + order
}

func accepts(value session.Value, names []string) bool {
	return !value.Null && validName(value.Text) && (len(names) == 0 || slices.Contains(names, value.Text))
}

func flagValue(index map[string]int, row []session.Value) *session.Value {
	if i, ok := index["ORACLE_MAINTAINED"]; ok {
		v := row[i]
		return &v
	}
	return nil
}

func read[T any](ctx context.Context, r Reader, req Request, p plan, decode func(session.Result, plan) (T, error)) (T, error) {
	var zero T
	if r == nil || req.Reference.Validate() != nil {
		return zero, ErrInvalidRequest
	}
	v := reflect.ValueOf(r)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Map, reflect.Pointer, reflect.Slice:
		if v.IsNil() {
			return zero, ErrInvalidRequest
		}
	}
	limits, err := rowset.Resolve(req.Limits)
	if err != nil {
		return zero, err
	}
	if err = ctx.Err(); err != nil {
		return zero, &ReadError{err}
	}
	result, err := r.Query(ctx, session.Statement{Text: p.query, Args: p.args, Reference: req.Reference})
	if err = errors.Join(err, ctx.Err()); err != nil {
		return zero, &ReadError{err}
	}
	if !projection.FitsBufferedLimits(result, limits) {
		return zero, &ReadError{rowset.ErrCapacity}
	}
	p.provenance.Complete = true
	facts, err := decode(result, p)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return zero, &ReadError{err}
	}
	return facts, nil
}

func readJSON[T any](ctx context.Context, q rowset.Queryer, p plan, limits rowset.Limits, decode func(session.Result, plan) (T, error)) (jsontext.Value, error) {
	p.provenance.Complete = true
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, p.query, p.args...), p.schema, limits, rowset.EnvelopeOptions{
		Provenance: p.provenance,
		Validate:   projection.ValidateRowset(ErrInvalidEvidence, func(r session.Result) error { _, err := decode(r, p); return err }),
	})
	return payload, projection.WrapEnvelopeErrorExcept(err, func(cause error) error { return &ReadError{cause} }, "limits", "header")
}
