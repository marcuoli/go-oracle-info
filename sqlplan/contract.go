// Package sqlplan selects and decodes read-only Oracle sqlplan facts.
package sqlplan

import (
	"context"
	"encoding/json"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// Options selects an already admitted Oracle release and exact dictionary scope.
// Empty name/owner lists retain every dictionary-visible row in the connected
// container. It does not establish complete CDB/RAC visibility or authorization.
type Options struct {
	OracleMajor int
	Owners      []string
	Names       []string
}

// Reader supplies complete, bounded results and retains terminal/close failures.
// Its owner retains admission, deadlines, session lifetime and recovery policy.
type Reader interface {
	Query(context.Context, session.Statement) (session.Result, error)
}

// Request supplies a stable caller reference and finite result limits. Zero
// limits use shared safe defaults; the reader also needs transport/LOB budgets.
type Request struct {
	Options   Options
	Reference reference.Reference
	Limits    rowset.Limits
}

// Provenance retains the selected source, release and dictionary visibility.
// Successful empty records mean an empty admitted selection, never unavailable.
type Provenance struct {
	Source      string   `json:"source"`
	OracleMajor int      `json:"oracle_major"`
	Scope       string   `json:"scope"`
	Owners      []string `json:"owners,omitempty"`
	Names       []string `json:"names,omitempty"`
}

var (
	// ErrUnsupportedVersion rejects sources before Oracle 11g.
	ErrUnsupportedVersion = errors.New("Oracle dictionary facts require Oracle 11g or later")
	// ErrInvalidRequest rejects invalid scopes, limits, readers or references.
	ErrInvalidRequest = errors.New("invalid Oracle dictionary fact request")
	// ErrInvalidEvidence rejects malformed or partial dictionary observations.
	ErrInvalidEvidence = errors.New("invalid Oracle dictionary fact evidence")
)

// Error retains a private cause for errors.Is/As without formatting source data.
type Error struct {
	Operation string
	cause     error
}

func (e *Error) Error() string { return "Oracle dictionary " + e.Operation + " failed" }

func (e *Error) Unwrap() error { return e.cause }

type selection struct {
	ownerColumn string
	nameColumn  string

	sql        string
	args       []any
	schema     []rowset.Column
	integers   []string
	provenance Provenance
}

func validate(options Options) error {
	if options.OracleMajor < 11 {
		return ErrUnsupportedVersion
	}
	for _, values := range [][]string{options.Owners, options.Names} {
		if len(values) > 1000 {
			return ErrInvalidRequest
		}
		for _, value := range values {
			if value == "" || len(value) > 128 || !utf8.ValidString(value) || strings.ContainsRune(value, 0) {
				return ErrInvalidRequest
			}
		}
	}
	return nil
}

func containsScope(values []string, value session.Value) bool {
	if len(values) == 0 {
		return true
	}
	if value.Null {
		return false
	}
	for _, v := range values {
		if v == value.Text {
			return true
		}
	}
	return false
}

func scopeFilter(statement string, args []any, column string, values []string) (string, []any) {
	if len(values) == 0 {
		return statement, args
	}
	binds := make([]string, len(values))
	for i, value := range values {
		args = append(args, value)
		binds[i] = "NLSSORT(:" + strconv.Itoa(len(args)) + ", 'NLS_SORT=BINARY')"
	}
	conjunction := " WHERE "
	if strings.Contains(statement, " WHERE ") {
		conjunction = " AND "
	}
	return statement + conjunction + "NLSSORT(" + column + ", 'NLS_SORT=BINARY') IN (" + strings.Join(binds, ",") + ")", args
}

func columns(result session.Result, plan selection) (map[string]int, error) {
	index, ok := projection.TypedColumns(result, plan.schema)
	if !ok {
		return nil, ErrInvalidEvidence
	}
	for _, row := range result.Rows {
		if plan.ownerColumn != "" && !containsScope(plan.provenance.Owners, row[index[plan.ownerColumn]]) {
			return nil, ErrInvalidEvidence
		}
		if plan.nameColumn != "" && !containsScope(plan.provenance.Names, row[index[plan.nameColumn]]) {
			return nil, ErrInvalidEvidence
		}
		for _, name := range plan.integers {
			v := row[index[name]]
			if !v.Null && !numeric.IsSignedInteger(v.Text) {
				return nil, ErrInvalidEvidence
			}
		}
	}
	return index, nil
}

func query(ctx context.Context, reader Reader, request Request, plan selection) (session.Result, error) {
	if reader == nil || (reflect.ValueOf(reader).Kind() == reflect.Pointer && reflect.ValueOf(reader).IsNil()) || request.Reference.Validate() != nil {
		return session.Result{}, ErrInvalidRequest
	}
	limits, err := rowset.Resolve(request.Limits)
	if err != nil {
		return session.Result{}, err
	}
	if err = ctx.Err(); err != nil {
		return session.Result{}, &Error{Operation: "query", cause: err}
	}
	result, err := reader.Query(ctx, session.Statement{Reference: request.Reference, Text: plan.sql, Args: plan.args})
	if err = errors.Join(err, ctx.Err()); err != nil {
		return session.Result{}, &Error{Operation: "query", cause: err}
	}
	if !projection.FitsBufferedLimits(result, limits) {
		return session.Result{}, &Error{Operation: "budget", cause: rowset.ErrCapacity}
	}
	return result, nil
}

func readJSON(ctx context.Context, q rowset.Queryer, plan selection, limits rowset.Limits) (json.RawMessage, error) {
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, plan.sql, plan.args...), plan.schema, limits, rowset.EnvelopeOptions{
		Provenance: plan.provenance,
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(result session.Result) error {
			_, err := columns(result, plan)
			return err
		}),
	})
	return payload, projection.WrapColumnEnvelopeError(err, func(operation string, cause error) error {
		return &Error{Operation: operation, cause: cause}
	})
}

// ErrDiagnosticsPackRequired is returned before an AWR query can run when
// the caller has not authorized access for this deployment.
var ErrDiagnosticsPackRequired = errors.New("Oracle Diagnostics Pack authorization required")

// SQLProvenance describes an Oracle-visible selection, without claiming that
// every instance, container or execution was visible to the admitted account.
type SQLProvenance struct {
	Source        string        `json:"source"`
	Scope         string        `json:"scope"`
	OracleVersion string        `json:"oracle_version"`
	SQLID         string        `json:"sql_id,omitempty"`
	History       *HistoryScope `json:"history,omitempty"`

	Plan     *PlanTarget `json:"plan,omitempty"`
	Complete bool        `json:"complete"`
}

// SQLCounters uses Oracle's integer units. Elapsed and CPU times are in
// microseconds. For parallel execution the elapsed counter can include time
// from the query coordinator and parallel workers.
type SQLCounters struct {
	Executions    session.Value
	ElapsedMicros session.Value
	CPUMicros     session.Value
	BufferGets    session.Value
	DiskReads     session.Value
	RowsProcessed session.Value
	Fetches       session.Value
	ParseCalls    session.Value
}

var sqlCounterColumns = [...]string{
	"EXECUTIONS", "ELAPSED_TIME", "CPU_TIME", "BUFFER_GETS",
	"DISK_READS", "ROWS_PROCESSED", "FETCHES", "PARSE_CALLS",
}

type sqlSelection struct {
	sql        string
	args       []any
	schema     []rowset.Column
	integers   []string
	deltas     bool
	provenance SQLProvenance
}

func sqlVersion(version string) (int, error) {
	major, ok := oracleversion.LegacyFactMajor(version)
	if !ok || major < 10 {
		return 0, ErrUnsupportedSQLPerformanceVersion
	}
	numbers, _ := oracleversion.Parse(version)
	if major == 10 && numbers[1] != 2 {
		return 0, ErrUnsupportedSQLPerformanceVersion
	}
	return major, nil
}

// ErrUnsupportedSQLPerformanceVersion rejects unavailable source contracts.
var ErrUnsupportedSQLPerformanceVersion = errors.New("Oracle version does not support the selected SQL performance source")

func validSQLID(id string) bool {
	if len(id) != 13 {
		return false
	}
	for i := range len(id) {
		if !strings.ContainsRune("0123456789abcdfghjkmnpqrstuvwxyz", rune(id[i])) {
			return false
		}
	}
	return true
}

func (p *sqlSelection) addColumn(alias, expression string, integer bool) string {
	p.schema = append(p.schema, rowset.Column{Name: alias, Kind: rowset.Text})
	if integer {
		p.integers = append(p.integers, alias)
		expression = "TO_CHAR(" + expression + ", 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''')"
	}
	return expression + " AS " + alias
}

func (p *sqlSelection) appendCounters(selects []string, qualifier, suffix string) []string {
	for _, name := range sqlCounterColumns {
		selects = append(selects, p.addColumn(name+suffix, qualifier+"."+name+suffix, true))
	}
	return selects
}

func sqlCounters(row []session.Value, index map[string]int, suffix string) SQLCounters {
	return SQLCounters{
		Executions: row[index["EXECUTIONS"+suffix]], ElapsedMicros: row[index["ELAPSED_TIME"+suffix]],
		CPUMicros: row[index["CPU_TIME"+suffix]], BufferGets: row[index["BUFFER_GETS"+suffix]],
		DiskReads: row[index["DISK_READS"+suffix]], RowsProcessed: row[index["ROWS_PROCESSED"+suffix]],
		Fetches: row[index["FETCHES"+suffix]], ParseCalls: row[index["PARSE_CALLS"+suffix]],
	}
}

func sqlColumns(result session.Result, p sqlSelection) (map[string]int, error) {
	index, ok := projection.TypedColumns(result, p.schema)
	if !ok {
		return nil, ErrInvalidEvidence
	}
	for _, row := range result.Rows {
		for _, name := range p.integers {
			value := row[index[name]]
			if !value.Null && !numeric.IsUnsignedInteger(value.Text) && !(p.deltas && strings.HasSuffix(name, "_DELTA") && numeric.IsSignedInteger(value.Text)) {
				return nil, ErrInvalidEvidence
			}
		}
	}
	return index, nil
}

func readSQLPerformance[T any](ctx context.Context, reader Reader, ref reference.Reference, limits rowset.Limits, p sqlSelection, decode func(session.Result, sqlSelection) (T, error)) (T, error) {
	var zero T
	result, err := query(ctx, reader, Request{Reference: ref, Limits: limits}, selection{sql: p.sql, args: p.args})
	if err != nil {
		return zero, err
	}
	facts, err := decode(result, p)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return zero, &Error{Operation: "read SQL performance", cause: err}
	}
	return facts, nil
}

func sqlPerformanceJSON[T any](ctx context.Context, q rowset.Queryer, p sqlSelection, limits rowset.Limits, decode func(session.Result, sqlSelection) (T, error)) (json.RawMessage, error) {
	p.provenance.Complete = true
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, p.sql, p.args...), p.schema, limits, rowset.EnvelopeOptions{
		Provenance: p.provenance,
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(result session.Result) error {
			_, err := decode(result, p)
			return err
		}),
	})
	return payload, projection.WrapColumnEnvelopeError(err, func(stage string, cause error) error {
		return &Error{Operation: stage + " SQL performance", cause: cause}
	})
}
