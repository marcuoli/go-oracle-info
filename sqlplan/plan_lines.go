package sqlplan

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// PlanSource selects one Oracle plan artifact.
type PlanSource string

const (
	PlanCursor   PlanSource = "cursor"
	PlanAWR      PlanSource = "awr"
	PlanBaseline PlanSource = "baseline"
)

// PlanFormat is a supported DBMS_XPLAN display format.
type PlanFormat string

const (
	PlanTypical      PlanFormat = "TYPICAL"
	PlanBasic        PlanFormat = "BASIC"
	PlanAllStatsLast PlanFormat = "ALLSTATS LAST"
)

// PlanTarget identifies exactly one artifact. Supply SQLID and ChildNumber
// for a local cursor, SQLID/PlanHashValue/DBID for AWR, or SQLHandle/PlanName
// for a baseline. Modern AWR display additionally requires ContainerDBID.
type PlanTarget struct {
	Source        PlanSource `json:"source"`
	SQLID         string     `json:"sql_id,omitempty"`
	ChildNumber   *uint32    `json:"child_number,omitempty"`
	PlanHashValue uint32     `json:"plan_hash_value,omitempty"`
	DBID          uint32     `json:"dbid,omitempty"`
	ContainerDBID *uint32    `json:"container_dbid,omitempty"`
	SQLHandle     string     `json:"sql_handle,omitempty"`
	PlanName      string     `json:"plan_name,omitempty"`
	Format        PlanFormat `json:"format"`
}

// PlanLinesOptions selects a DBMS_XPLAN source on the caller's admitted
// session. Cursor display uses the connected member and container at read time.
type PlanLinesOptions struct {
	OracleVersion             string
	Target                    PlanTarget
	DiagnosticsPackAuthorized bool
}

// PlanLinesRequest supplies the caller reference and finite result limits.
type PlanLinesRequest struct {
	Options   PlanLinesOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// PlanLinesResult preserves Oracle's native output rows, including blank lines
// and any messages produced by DBMS_XPLAN when a plan is unavailable.
type PlanLinesResult struct {
	Provenance SQLProvenance
	Lines      []session.Value
}

// PlanLinesStatement selects the exact, caller-admitted DBMS_XPLAN artifact.
func PlanLinesStatement(options PlanLinesOptions) (string, []any, error) {
	p, err := planLinesPlan(options)
	return p.sql, p.args, err
}

func planLinesPlan(options PlanLinesOptions) (sqlSelection, error) {
	t := options.Target
	if t.Source == PlanAWR && !options.DiagnosticsPackAuthorized {
		return sqlSelection{}, ErrDiagnosticsPackRequired
	}
	major, err := sqlVersion(options.OracleVersion)
	if err != nil {
		return sqlSelection{}, err
	}
	if t.Format == "" {
		t.Format = PlanTypical
	}
	switch t.Format {
	case PlanTypical, PlanBasic:
	case PlanAllStatsLast:
		if t.Source != PlanCursor {
			return sqlSelection{}, ErrInvalidRequest
		}
	default:
		return sqlSelection{}, ErrInvalidRequest
	}

	format := string(t.Format) + " -PEEKED_BINDS"
	var function, call, scope string
	var args []any
	switch t.Source {
	case PlanCursor:
		if !validSQLID(t.SQLID) || t.ChildNumber == nil || t.PlanHashValue != 0 || t.DBID != 0 ||
			t.ContainerDBID != nil || t.SQLHandle != "" || t.PlanName != "" {
			return sqlSelection{}, ErrInvalidRequest
		}
		child := *t.ChildNumber
		t.ChildNumber = &child
		function, call, scope = "DISPLAY_CURSOR", "(:1, :2, :3)", "connected_instance_cursor"
		args = []any{t.SQLID, child, format}
	case PlanAWR:
		if !validSQLID(t.SQLID) || t.ChildNumber != nil || t.PlanHashValue == 0 ||
			t.DBID == 0 || t.SQLHandle != "" || t.PlanName != "" {
			return sqlSelection{}, ErrInvalidRequest
		}
		switch {
		case t.ContainerDBID == nil:
			function, call, scope = "DISPLAY_AWR", "(:1, :2, :3, :4)", "explicit_awr_repository"
			args = []any{t.SQLID, t.PlanHashValue, t.DBID, format}
		case major >= 19 && t.ContainerDBID != nil:
			container := *t.ContainerDBID
			t.ContainerDBID = &container
			function = "DISPLAY_WORKLOAD_REPOSITORY"
			call, scope = "(:1, :2, :3, :4, :5, 'AWR_ROOT')", "explicit_awr_root_repository_and_container"
			args = []any{t.SQLID, t.PlanHashValue, format, t.DBID, container}
		case major < 19:
			return sqlSelection{}, ErrUnsupportedSQLPerformanceVersion
		default:
			return sqlSelection{}, ErrInvalidRequest
		}
	case PlanBaseline:
		if major < 11 {
			return sqlSelection{}, ErrUnsupportedSQLPerformanceVersion
		}
		if !validPlanName(t.SQLHandle) || !validPlanName(t.PlanName) || t.SQLID != "" ||
			t.ChildNumber != nil || t.PlanHashValue != 0 || t.DBID != 0 || t.ContainerDBID != nil {
			return sqlSelection{}, ErrInvalidRequest
		}
		function, call, scope = "DISPLAY_SQL_PLAN_BASELINE", "(:1, :2, :3)", "connected_container_baseline"
		args = []any{t.SQLHandle, t.PlanName, format}
	default:
		return sqlSelection{}, ErrInvalidRequest
	}

	source := "DBMS_XPLAN." + function
	p := sqlSelection{
		args:       args,
		provenance: SQLProvenance{Source: source, Scope: scope, OracleVersion: options.OracleVersion, SQLID: t.SQLID, Plan: &t},
	}
	p.sql = "SELECT " + p.addColumn("PLAN_TABLE_OUTPUT", "p.PLAN_TABLE_OUTPUT", false) + " FROM TABLE(" + source + call + ") p"
	return p, nil
}

func validPlanName(name string) bool {
	return name != "" && len(name) <= 128 && utf8.ValidString(name) &&
		name == strings.TrimSpace(name) && strings.IndexFunc(name, unicode.IsControl) == -1
}

// DecodePlanLines validates the native single-column output and preserves order.
func DecodePlanLines(result session.Result, options PlanLinesOptions) (PlanLinesResult, error) {
	p, err := planLinesPlan(options)
	if err != nil {
		return PlanLinesResult{}, err
	}
	return decodePlanLines(result, p)
}

func decodePlanLines(result session.Result, p sqlSelection) (PlanLinesResult, error) {
	index, err := sqlColumns(result, p)
	if err != nil {
		return PlanLinesResult{}, err
	}
	lines := make([]session.Value, 0, len(result.Rows))
	for _, row := range result.Rows {
		lines = append(lines, row[index["PLAN_TABLE_OUTPUT"]])
	}
	return PlanLinesResult{Provenance: p.provenance, Lines: lines}, nil
}

// ReadPlanLines reads the complete Oracle-rendered artifact in one query.
func ReadPlanLines(ctx context.Context, reader Reader, request PlanLinesRequest) (PlanLinesResult, error) {
	p, err := planLinesPlan(request.Options)
	if err != nil {
		return PlanLinesResult{}, err
	}
	facts, err := readSQLPerformance(ctx, reader, request.Reference, request.Limits, p, decodePlanLines)
	facts.Provenance.Complete = err == nil
	return facts, err
}

// PlanLinesRows returns the actual caller-owned plan cursor.
func PlanLinesRows(ctx context.Context, q rowset.Queryer, options PlanLinesOptions) (*sql.Rows, error) {
	p, err := planLinesPlan(options)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// PlanLinesJSON preserves the Oracle-rendered lines in a bounded JSON rowset.
func PlanLinesJSON(ctx context.Context, q rowset.Queryer, options PlanLinesOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := planLinesPlan(options)
	if err != nil {
		return nil, err
	}
	return sqlPerformanceJSON(ctx, q, p, limits, decodePlanLines)
}
