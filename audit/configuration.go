// Package audit reads configured Oracle auditing facts from an admitted container.
package audit

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// Source is one independently readable audit configuration source.
type Source string

const (
	LegacyStatement Source = "DBA_STMT_AUDIT_OPTS"
	LegacyPrivilege Source = "DBA_PRIV_AUDIT_OPTS"
	UnifiedPolicy   Source = "AUDIT_UNIFIED_POLICIES"
	UnifiedEnabled  Source = "AUDIT_UNIFIED_ENABLED_POLICIES"
)

// Options selects an observed numeric release and one dictionary source.
// PolicyName optionally restricts a unified source to one exact policy.
type Options struct {
	OracleVersion string
	Source        Source
	PolicyName    string
}

// Request describes one read on a caller-admitted connection.
// A zero Limits.MaxRows leaves the row count unrestricted for buffered reads
// when the reader supports per-query options. Limits.MaxBytes defaults when zero.
type Request struct {
	Options   Options
	Reference reference.Reference
	Limits    rowset.Limits
}

// Reader returns only complete buffered results on the admitted scope.
type Reader interface {
	Query(context.Context, session.Statement) (session.Result, error)
}

type queryOptionsReader interface {
	QueryWithOptions(context.Context, session.Statement, session.QueryOptions) (session.Result, error)
}

// Provenance identifies the selected dictionary source and reporting scope.
type Provenance struct {
	Source        Source `json:"source"`
	OracleVersion string `json:"oracle_version"`
	PolicyName    string `json:"policy_name,omitempty"`
	Scope         string `json:"scope"`
}

// Configuration preserves Oracle's configured values. Nil means the field was
// omitted from the projection. A nonnil field can retain SQL NULL.
type Configuration struct {
	PolicyName, AuditOption, OptionType, Condition, ConditionEval    *session.Value
	ObjectOwner, ObjectName, ObjectType, Common, Inherited           *session.Value
	EnabledOption, Principal, PrincipalType, Proxy, Success, Failure *session.Value
}

// Result contains the visible configuration rows, independently of audit events.
// Complete means the selected reader finished, even when Rows is empty.
type Result struct {
	Provenance Provenance
	Rows       []Configuration
	Complete   bool
}

var (
	ErrUnsupportedVersion = errors.New("unsupported Oracle audit configuration source")
	ErrInvalidRequest     = errors.New("invalid Oracle audit configuration request")
	ErrInvalidEvidence    = errors.New("invalid Oracle audit configuration evidence")
)

// Error retains the original Oracle or transport cause for private inspection.
type Error struct{ cause error }

func (e *Error) Error() string { return "Oracle audit configuration read failed" }
func (e *Error) Unwrap() error { return e.cause }

type selection struct {
	sql        string
	args       []any
	schema     []rowset.Column
	provenance Provenance
}

func selectConfiguration(options Options) (selection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return selection{}, ErrUnsupportedVersion
	}
	version, _ := oracleversion.Parse(options.OracleVersion)
	if options.PolicyName != "" && (len(options.PolicyName) > 128 || !utf8.ValidString(options.PolicyName) ||
		strings.ContainsRune(options.PolicyName, 0) || (options.Source != UnifiedPolicy && options.Source != UnifiedEnabled)) {
		return selection{}, ErrInvalidRequest
	}
	var names, expressions []string
	var order string
	switch options.Source {
	case LegacyStatement, LegacyPrivilege:
		// The 26ai reference documents these deprecated views and retains
		// existing traditional settings. Read them without issuing AUDIT.
		names = []string{"PRINCIPAL", "PROXY", "AUDIT_OPTION", "SUCCESS", "FAILURE"}
		action := "AUDIT_OPTION"
		if options.Source == LegacyPrivilege {
			action = "PRIVILEGE"
		}
		expressions = []string{"USER_NAME", "PROXY_NAME", action, "SUCCESS", "FAILURE"}
		order = "PRINCIPAL, PROXY, AUDIT_OPTION"
	case UnifiedPolicy:
		if major < 12 {
			return selection{}, ErrUnsupportedVersion
		}
		names = strings.Fields("POLICY_NAME AUDIT_OPTION AUDIT_OPTION_TYPE AUDIT_CONDITION CONDITION_EVAL_OPT OBJECT_SCHEMA OBJECT_NAME OBJECT_TYPE COMMON")
		if major > 12 || version[1] > 1 {
			names = append(names, "INHERITED")
		}
		expressions = names
		order = "POLICY_NAME, AUDIT_OPTION_TYPE, AUDIT_OPTION, OBJECT_SCHEMA, OBJECT_NAME, OBJECT_TYPE"
	case UnifiedEnabled:
		if major < 12 {
			return selection{}, ErrUnsupportedVersion
		}
		names = []string{"POLICY_NAME", "ENABLED_OPTION", "PRINCIPAL", "SUCCESS", "FAILURE"}
		if major == 12 && version[1] == 1 {
			expressions = []string{"POLICY_NAME", "ENABLED_OPT", "USER_NAME", "SUCCESS", "FAILURE"}
		} else {
			expressions = []string{"POLICY_NAME", "ENABLED_OPTION", "ENTITY_NAME", "SUCCESS", "FAILURE", "ENTITY_TYPE"}
			names = append(names, "PRINCIPAL_TYPE")
		}
		order = "POLICY_NAME, ENABLED_OPTION, PRINCIPAL"
	default:
		return selection{}, ErrInvalidRequest
	}
	schema := make([]rowset.Column, len(names))
	fields := make([]string, len(names))
	for i, name := range names {
		schema[i] = rowset.Column{Name: name, Kind: rowset.Text}
		fields[i] = expressions[i] + " AS " + name
	}
	query := "SELECT " + strings.Join(fields, ", ") + " FROM " + string(options.Source)
	var args []any
	if options.PolicyName != "" {
		query += " WHERE NLSSORT(POLICY_NAME, 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY')"
		args = []any{options.PolicyName}
	}
	p := Provenance{Source: options.Source, OracleVersion: options.OracleVersion, Scope: "connected_container_visible_audit_configuration", PolicyName: options.PolicyName}
	return selection{sql: query + " ORDER BY " + order, args: args, schema: schema, provenance: p}, nil
}

// ConfigurationStatement returns the selected bound read-only projection.
func ConfigurationStatement(options Options) (string, []any, error) {
	p, err := selectConfiguration(options)
	return p.sql, p.args, err
}

// DecodeConfiguration validates the entire shape and preserves raw flags.
func DecodeConfiguration(raw session.Result, options Options) (Result, error) {
	p, err := selectConfiguration(options)
	if err != nil {
		return Result{}, err
	}
	return decodeConfiguration(raw, p)
}

func decodeConfiguration(raw session.Result, p selection) (Result, error) {
	index, valid := projection.TypedColumns(raw, p.schema)
	if !valid {
		return Result{}, ErrInvalidEvidence
	}
	rows := make([]Configuration, 0, len(raw.Rows))
	for _, row := range raw.Rows {
		field := func(name string) *session.Value {
			i, ok := index[name]
			if !ok {
				return nil
			}
			value := row[i]
			return &value
		}
		fact := Configuration{
			PolicyName: field("POLICY_NAME"), AuditOption: field("AUDIT_OPTION"), OptionType: field("AUDIT_OPTION_TYPE"),
			Condition: field("AUDIT_CONDITION"), ConditionEval: field("CONDITION_EVAL_OPT"), ObjectOwner: field("OBJECT_SCHEMA"),
			ObjectName: field("OBJECT_NAME"), ObjectType: field("OBJECT_TYPE"), Common: field("COMMON"), Inherited: field("INHERITED"),
			EnabledOption: field("ENABLED_OPTION"), Principal: field("PRINCIPAL"), PrincipalType: field("PRINCIPAL_TYPE"),
			Proxy: field("PROXY"), Success: field("SUCCESS"), Failure: field("FAILURE"),
		}
		if (fact.PolicyName != nil && (fact.PolicyName.Null || fact.PolicyName.Text == "" ||
			(p.provenance.PolicyName != "" && fact.PolicyName.Text != p.provenance.PolicyName))) ||
			(fact.AuditOption != nil && (fact.AuditOption.Null || fact.AuditOption.Text == "")) {
			return Result{}, ErrInvalidEvidence
		}
		rows = append(rows, fact)
	}
	return Result{Provenance: p.provenance, Rows: rows}, nil
}

// ReadConfiguration executes one fact selection on the caller's admitted reader.
func ReadConfiguration(ctx context.Context, reader Reader, request Request) (Result, error) {
	p, err := selectConfiguration(request.Options)
	if err != nil {
		return Result{}, err
	}
	limits, err := rowset.Resolve(request.Limits)
	if err != nil {
		return Result{}, err
	}
	if reader == nil || (reflect.ValueOf(reader).Kind() == reflect.Pointer && reflect.ValueOf(reader).IsNil()) || request.Reference.Validate() != nil {
		return Result{}, ErrInvalidRequest
	}
	if err := ctx.Err(); err != nil {
		return Result{}, &Error{err}
	}
	if request.Limits.MaxRows == 0 {
		// Session treats zero as inheritance. Its largest positive bound lets
		// the retained byte budget govern without the connection's row ceiling.
		limits.MaxRows = math.MaxInt
	}
	statement := session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference}
	var raw session.Result
	if capable, ok := reader.(queryOptionsReader); ok {
		raw, err = capable.QueryWithOptions(ctx, statement, session.QueryOptions{MaxRows: limits.MaxRows, MaxBytes: limits.MaxBytes})
	} else {
		raw, err = reader.Query(ctx, statement)
	}
	if err = errors.Join(err, ctx.Err()); err != nil {
		return Result{}, &Error{err}
	}
	if !projection.FitsBufferedLimits(raw, limits) {
		return Result{}, &Error{rowset.ErrCapacity}
	}
	out, err := decodeConfiguration(raw, p)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return Result{}, &Error{err}
	}
	out.Complete = true
	return out, nil
}

// ConfigurationRows returns the actual caller-native audit configuration cursor.
func ConfigurationRows(ctx context.Context, q rowset.Queryer, options Options) (*sql.Rows, error) {
	p, err := selectConfiguration(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &Error{err}
	}
	return rows, nil
}

// ConfigurationJSON owns a separate cursor and encodes complete bounded records.
func ConfigurationJSON(ctx context.Context, q rowset.Queryer, options Options, limits rowset.Limits) (json.RawMessage, error) {
	p, err := selectConfiguration(options)
	if err != nil {
		return nil, err
	}
	return rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, p.sql, p.args...), p.schema, limits, rowset.EnvelopeOptions{
		Provenance: p.provenance,
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(raw session.Result) error {
			_, err := decodeConfiguration(raw, p)
			return err
		}),
	})
}
