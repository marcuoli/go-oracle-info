// Package storage exposes reviewed read-only storage facts over admitted caller handles.
package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"reflect"
	"regexp"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/datetime"
	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// Reader supplies complete finite-budget results, including terminal and close
// failures. Its caller retains admission, session lifetime and cancellation.
type Reader interface {
	Query(context.Context, session.Statement) (session.Result, error)
}

// Provenance identifies the admitted view and scope. Complete is true only after
// an owned reader or JSON cursor completes successfully. Visible instance rows
// never establish complete physical RAC membership or a common snapshot.
type Provenance struct {
	Source          string   `json:"source"`
	OracleMajor     int      `json:"oracle_major"`
	Scope           string   `json:"scope"`
	Instances       []int64  `json:"instances,omitempty"`
	Complete        bool     `json:"complete"`
	OptionalColumns []string `json:"optional_columns,omitempty"`
}

var (
	// ErrUnsupportedVersion rejects unsupported source releases or columns.
	ErrUnsupportedVersion = errors.New("unsupported Oracle storage source version")
	// ErrInvalidRequest rejects invalid filters, readers and SQL references.
	ErrInvalidRequest = errors.New("invalid Oracle storage request")
	// ErrInvalidEvidence rejects malformed shapes, exact integers or selection.
	ErrInvalidEvidence = errors.New("invalid Oracle storage evidence")
)

// Error exposes only a static source. Unwrap retains causes for errors.Is/As and
// deliberately private diagnostics; driver errors can contain sensitive inputs.
type Error struct {
	Source string
	cause  error
}

// Error returns a static source without formatting driver details.
func (e *Error) Error() string { return "storage read failed (" + e.Source + ")" }

// Unwrap preserves the original cause for deliberate inspection.
func (e *Error) Unwrap() error { return e.cause }

type selection struct {
	maxRows     int
	sql         string
	args        []any
	schema      []rowset.Column
	integerText []string
	provenance  Provenance
}

func columns(result session.Result, plan selection) (map[string]int, error) {
	names := make([]string, len(plan.schema))
	for i, c := range plan.schema {
		names[i] = c.Name
	}
	index, ok := projection.Columns(result, names...)
	if !ok {
		return nil, &Error{plan.provenance.Source, ErrInvalidEvidence}
	}
	integers := map[string]bool{}
	for _, c := range plan.schema {
		if c.Kind == rowset.Integer {
			integers[c.Name] = true
		}
	}
	for _, name := range plan.integerText {
		integers[name] = true
	}
	for _, row := range result.Rows {
		for _, name := range []string{"INST_ID", "SOURCE_INST_ID"} {
			pos, exists := index[name]
			if !exists {
				continue
			}
			// DBA_TEMP_FILES.INST_ID is an optional owning ID, not reporting identity.
			if plan.provenance.Source == "DBA_TEMP_FILES" && name == "INST_ID" {
				continue
			}
			v := row[pos]
			id, err := strconv.ParseInt(v.Text, 10, 64)
			if v.Null || err != nil || id <= 0 {
				return nil, &Error{plan.provenance.Source, ErrInvalidEvidence}
			}
		}

		for _, c := range plan.schema {
			v := row[index[c.Name]]
			if !utf8.ValidString(v.Text) || (v.Null && v.Text != "") {
				return nil, &Error{plan.provenance.Source, ErrInvalidEvidence}
			}
			if !v.Null && integers[c.Name] {
				// Preserve exact nonnegative Oracle NUMBER text without float rounding.
				if !numeric.IsUnsignedInteger(v.Text) {
					return nil, &Error{plan.provenance.Source, ErrInvalidEvidence}
				}
			}
		}
		if pos, exists := index["INST_ID"]; exists && len(plan.provenance.Instances) > 0 {
			v := row[pos]
			id, err := strconv.ParseInt(v.Text, 10, 64)
			admitted := false
			for _, selected := range plan.provenance.Instances {
				admitted = admitted || selected == id
			}
			if err != nil || v.Null || !admitted {
				return nil, &Error{plan.provenance.Source, ErrInvalidEvidence}
			}
		}
	}
	return index, nil
}

func optional(row []session.Value, index map[string]int, name string) *session.Value {
	if pos, ok := index[name]; ok {
		v := row[pos]
		return &v
	}
	return nil
}

func query(ctx context.Context, reader Reader, ref reference.Reference, plan selection) (session.Result, error) {
	if reader == nil || (reflect.ValueOf(reader).Kind() == reflect.Pointer && reflect.ValueOf(reader).IsNil()) || ref.Validate() != nil {
		return session.Result{}, ErrInvalidRequest
	}
	if err := ctx.Err(); err != nil {
		return session.Result{}, &Error{plan.provenance.Source, err}
	}
	result, err := reader.Query(ctx, session.Statement{Reference: ref, Text: plan.sql, Args: plan.args})
	if err = errors.Join(err, ctx.Err()); err != nil {
		return session.Result{}, &Error{plan.provenance.Source, err}
	}
	return result, nil
}

func open(ctx context.Context, q rowset.Queryer, plan selection) (*sql.Rows, error) {
	rows, err := rowset.Query(ctx, q, plan.sql, plan.args...)
	if err != nil {
		return nil, &Error{plan.provenance.Source, err}
	}
	return rows, nil
}

func readJSON(ctx context.Context, q rowset.Queryer, plan selection, limits rowset.Limits, validate func(session.Result) error) (json.RawMessage, error) {
	plan.provenance.Complete = true
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, plan.sql, plan.args...), plan.schema, limits, rowset.EnvelopeOptions{
		MaxRows:    plan.maxRows,
		Provenance: plan.provenance,
		Validate:   projection.ValidateRowset(ErrInvalidEvidence, validate),
	})
	return payload, projection.WrapEnvelopeErrorExcept(err, func(cause error) error {
		return &Error{plan.provenance.Source, cause}
	}, "limits")
}

// The dictionary summaries retain their reviewed version and reader contracts,
// separately from the file inventory projections.
func fileSummaryMajor(major int) error {
	switch major {
	case 19, 21, 23:
		return nil
	default:
		return ErrUnsupportedVersion
	}
}

func validFileSummaryReader(reader Reader) bool {
	if reader == nil {
		return false
	}
	v := reflect.ValueOf(reader)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return !v.IsNil()
	}
	return true
}

func fileSummaryReadError(ctx context.Context, p selection, err error) error {
	if err = errors.Join(err, ctx.Err()); err != nil {
		return &Error{p.provenance.Source, err}
	}
	return nil
}

func readFileSummaryJSON(ctx context.Context, q rowset.Queryer, p selection, limits rowset.Limits, validate func(session.Result) error) (json.RawMessage, error) {
	p.provenance.Complete = true
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, p.sql, p.args...), p.schema, limits, rowset.EnvelopeOptions{
		Provenance: p.provenance,
		Validate:   projection.ValidateRowset(ErrInvalidEvidence, validate),
	})
	return payload, projection.WrapMovedEnvelopeError(err, func(cause error) error {
		return &Error{p.provenance.Source, cause}
	}, "limits", "header")
}

// Request admits a source version and caller-owned SQL execution reference.
type Request struct {
	OracleMajor int
	Reference   reference.Reference
}

// TempfileOptions explicitly admits optional local-tempfile columns. IncludeLocal
// requires 18+; the common 11g projection never fabricates owning-instance data.
type TempfileOptions struct {
	OracleMajor  int
	IncludeLocal bool
}

// TempfileRequest supplies the explicit column capability and caller reference.
type TempfileRequest struct {
	Options   TempfileOptions
	Reference reference.Reference
}

const (
	fileSourceInstanceSQL  = "TO_NUMBER(SYS_CONTEXT('USERENV','INSTANCE'))"
	fileSourceContainerSQL = "TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))"
)

// FileHealthOptions uses the caller-observed numeric database release. Oracle
// determines visible rows from the already-admitted handle and its privileges.
type FileHealthOptions struct {
	OracleVersion string
}

// FileHealthRequest adds a caller-owned statement reference and buffered limits.
type FileHealthRequest struct {
	Options   FileHealthOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// FileHealthIdentity keeps a file's container separate from its observer.
// Nil container fields denote the pre-multitenant projection.
type FileHealthIdentity struct {
	FileID              session.Value
	ReportingInstanceID session.Value
	ContainerID         *session.Value
	SourceContainerID   *session.Value
}

type storageField struct {
	name, expression string
	kind             rowset.Kind
	exactInteger     bool
}

func storageRaw(name string) storageField {
	return storageField{name: name, expression: "v." + name, kind: rowset.Text}
}

func storageNumber(expr, name string) storageField {
	return storageField{name: name, expression: "TO_CHAR(" + expr + ", 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''')", kind: rowset.Text}
}

func storageExact(expr, name string) storageField {
	f := storageNumber(expr, name)
	f.exactInteger = true
	return f
}

func storageDate(expr, name string) storageField {
	return storageField{name: name, expression: datetime.GregorianDate(expr), kind: rowset.Text}
}

func fileHealthSelection(options FileHealthOptions, source, scope, reporter string, fields []storageField) (selection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return selection{}, ErrUnsupportedVersion
	}
	fields = append([]storageField{
		{name: "FILE_ID", expression: "v.FILE#", kind: rowset.Integer},
		{name: "INST_ID", expression: reporter, kind: rowset.Integer},
	}, fields...)
	return storageView(major, source, scope, fields), nil
}

func storageView(major int, source, scope string, fields []storageField) selection {
	provenance := Provenance{Source: source, OracleMajor: major, Scope: scope}
	if major >= 12 {
		fields = append(fields,
			storageField{name: "CON_ID", expression: "v.CON_ID", kind: rowset.Integer},
			storageField{name: "SOURCE_CON_ID", expression: fileSourceContainerSQL, kind: rowset.Integer})
		provenance.OptionalColumns = []string{"CON_ID", "SOURCE_CON_ID"}
	}
	p := selection{provenance: provenance}
	expressions := make([]string, 0, len(fields))
	for _, f := range fields {
		expressions = append(expressions, f.expression+" AS "+f.name)
		p.schema = append(p.schema, rowset.Column{Name: f.name, Kind: f.kind})
		if f.exactInteger {
			p.integerText = append(p.integerText, f.name)
		}
	}
	p.sql = "SELECT " + strings.Join(expressions, ", ") + " FROM " + source + " v"
	return p
}

func fileHealthOrder(p selection) string {
	if p.provenance.OracleMajor >= 12 {
		return "CON_ID, FILE_ID, INST_ID"
	}
	return "FILE_ID, INST_ID"
}

func fileHealthIndex(result session.Result, p selection) (map[string]int, error) {
	index, err := columns(result, p)
	if err != nil {
		return nil, err
	}
	for _, row := range result.Rows {
		f := row[index["FILE_ID"]]
		n, err := strconv.ParseInt(f.Text, 10, 64)
		if f.Null || err != nil || n < 1 {
			return nil, &Error{p.provenance.Source, ErrInvalidEvidence}
		}
		if i, ok := index["SOURCE_CON_ID"]; ok && row[i].Null {
			return nil, &Error{p.provenance.Source, ErrInvalidEvidence}
		}
	}
	return index, nil
}

func fileHealthIdentity(row []session.Value, index map[string]int) FileHealthIdentity {
	return FileHealthIdentity{
		FileID: row[index["FILE_ID"]], ReportingInstanceID: row[index["INST_ID"]],
		ContainerID: optional(row, index, "CON_ID"), SourceContainerID: optional(row, index, "SOURCE_CON_ID"),
	}
}

func readBoundedStorage(ctx context.Context, reader Reader, ref reference.Reference, bounds rowset.Limits, p selection) (session.Result, error) {
	if !validFileSummaryReader(reader) {
		return session.Result{}, ErrInvalidRequest
	}
	limits, err := rowset.Resolve(bounds)
	if err != nil {
		return session.Result{}, err
	}
	result, err := query(ctx, reader, ref, p)
	if err != nil {
		return session.Result{}, err
	}
	if !projection.FitsBufferedLimits(result, limits) {
		return session.Result{}, &Error{p.provenance.Source, errors.Join(rowset.ErrCapacity, ctx.Err())}
	}
	return result, nil
}

func validFileHealthDate(v session.Value) bool {
	if v.Null {
		return true
	}
	_, err := time.Parse("2006-01-02T15:04:05", v.Text)
	return err == nil && len(v.Text) == len("2006-01-02T15:04:05")
}

// RecoveryAreaOptions admits the caller-observed numeric database release.
// Oracle determines visibility from the admitted connection and database state.
type RecoveryAreaOptions struct {
	OracleVersion string
}

// RecoveryAreaRequest supplies the caller's SQL reference and buffered bounds.
type RecoveryAreaRequest struct {
	Options   RecoveryAreaOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

func recoveryAreaMajor(options RecoveryAreaOptions) (int, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok || major < 10 {
		return 0, ErrUnsupportedVersion
	}
	return major, nil
}

func recoveryAreaSelection(major int, source string, fields []storageField) selection {
	fields = append([]storageField{{name: "INST_ID", expression: fileSourceInstanceSQL, kind: rowset.Integer}}, fields...)
	return storageView(major, source, "visible_recovery_area", fields)
}

func recoveryAreaIndex(result session.Result, p selection) (map[string]int, error) {
	index, err := columns(result, p)
	if err != nil {
		return nil, err
	}
	if i, ok := index["SOURCE_CON_ID"]; ok {
		for _, row := range result.Rows {
			if row[i].Null {
				return nil, &Error{p.provenance.Source, ErrInvalidEvidence}
			}
		}
	}
	return index, nil
}

var recoveryAreaPercent = regexp.MustCompile(`^(?:[0-9]+(?:\.[0-9]*)?|\.[0-9]+)(?:[Ee][+-]?[0-9]+)?$`)

func validRecoveryAreaPercent(v session.Value) bool {
	return v.Null || recoveryAreaPercent.MatchString(v.Text)
}

// PhysicalFileScope is the caller-verified database scope for database-wide
// file views. Verify the root/non-CDB and mounted or open state before reading.
type PhysicalFileScope string

const (
	PhysicalFileNonCDB PhysicalFileScope = "non_cdb"
	PhysicalFileRoot   PhysicalFileScope = "cdb_root"
)

// PhysicalFileOptions admits a caller-observed release and physical file scope.
type PhysicalFileOptions struct {
	OracleVersion string
	Scope         PhysicalFileScope
}

// PhysicalFileRequest supplies source options, a caller reference and budgets.
type PhysicalFileRequest struct {
	Options   PhysicalFileOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// PhysicalFileIdentity retains the local observer separately from the Oracle
// row's container attribution. Pre-12c projections omit both container fields.
type PhysicalFileIdentity struct {
	ReportingInstanceID session.Value
	ContainerID         *session.Value
	SourceContainerID   *session.Value
}

// ErrUnsupportedScope rejects PDB, unknown and incompatible physical file scopes.
var ErrUnsupportedScope = errors.New("unsupported Oracle physical file scope")

func physicalFileMajor(options PhysicalFileOptions, minimum int) (int, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok || major < minimum {
		return 0, ErrUnsupportedVersion
	}
	if options.Scope != PhysicalFileNonCDB && options.Scope != PhysicalFileRoot ||
		options.Scope == PhysicalFileRoot && major < 12 ||
		options.Scope == PhysicalFileNonCDB && major >= 21 {
		return 0, ErrUnsupportedScope
	}
	return major, nil
}

func physicalFileView(major int, scope PhysicalFileScope, source string, fields []storageField) selection {
	fields = append([]storageField{{name: "INST_ID", expression: fileSourceInstanceSQL, kind: rowset.Integer}}, fields...)
	return storageView(major, source, string(scope), fields)
}

func physicalFileIndex(result session.Result, p selection) (map[string]int, error) {
	index, err := columns(result, p)
	if err != nil {
		return nil, err
	}
	if pos, ok := index["SOURCE_CON_ID"]; ok {
		expected := "0"
		if p.provenance.Scope == string(PhysicalFileRoot) {
			expected = "1"
		}
		for _, row := range result.Rows {
			if row[pos].Null || row[pos].Text != expected {
				return nil, &Error{p.provenance.Source, ErrInvalidEvidence}
			}
		}
	}
	return index, nil
}

func physicalFileIdentity(row []session.Value, index map[string]int) PhysicalFileIdentity {
	return PhysicalFileIdentity{
		ReportingInstanceID: row[index["INST_ID"]],
		ContainerID:         optional(row, index, "CON_ID"), SourceContainerID: optional(row, index, "SOURCE_CON_ID"),
	}
}
