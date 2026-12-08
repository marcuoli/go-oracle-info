package performance

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// TracedSession retains Oracle's point-in-time trace flags for an observed session.
// Container fields are nil when the Oracle release does not project them.
type TracedSession struct {
	InstanceID        session.Value
	SID               session.Value
	SerialNumber      session.Value
	Username          session.Value
	SQLTrace          session.Value
	SQLTraceWaits     session.Value
	SQLTraceBinds     session.Value
	ContainerID       *session.Value
	SourceContainerID *session.Value
}

// TracedSessionsOptions supplies the observed numeric Oracle version.
type TracedSessionsOptions struct{ OracleVersion string }

// TracedSessionsRequest supplies the version and caller-owned statement reference.
type TracedSessionsRequest struct {
	Options   TracedSessionsOptions
	Reference reference.Reference
}

// TracedSessionsResult contains the selected visible rows and their provenance.
type TracedSessionsResult struct {
	Provenance Provenance
	Rows       []TracedSession
}

// TracedSessionsStatement selects current SQL-traced sessions on the admitted instance.
func TracedSessionsStatement(options TracedSessionsOptions) (string, error) {
	p, err := tracedSessionsPlan(options)
	return p.sql, err
}

func tracedSessionsPlan(options TracedSessionsOptions) (selection, error) {
	version, ok := oracleversion.Parse(options.OracleVersion)
	if !ok {
		return selection{}, ErrUnsupportedVersion
	}
	switch version[0] {
	case 10:
		if version[1] != 2 {
			return selection{}, ErrUnsupportedVersion
		}
	case 11, 12:
		if version[1] != 1 && version[1] != 2 {
			return selection{}, ErrUnsupportedVersion
		}
	case 18, 19, 21, 23:
	default:
		return selection{}, ErrUnsupportedVersion
	}

	p := selection{
		provenance: Provenance{Source: "V$SESSION", OracleMajor: int(version[0]), Scope: "connected_instance_visible_traced_sessions"},
		schema: []rowset.Column{
			{Name: "INST_ID", Kind: rowset.Integer},
			{Name: "SID", Kind: rowset.Integer},
			{Name: "SERIAL_NUMBER", Kind: rowset.Integer},
			{Name: "USERNAME", Kind: rowset.Text},
			{Name: "SQL_TRACE", Kind: rowset.Text},
			{Name: "SQL_TRACE_WAITS", Kind: rowset.Text},
			{Name: "SQL_TRACE_BINDS", Kind: rowset.Text},
		},
	}
	const observer = "TO_NUMBER(SYS_CONTEXT('USERENV', 'CON_ID'))"
	p.sql = "SELECT SYS_CONTEXT('USERENV', 'INSTANCE') AS INST_ID, " +
		"TO_CHAR(s.SID, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS SID, " +
		"TO_CHAR(s.SERIAL#, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS SERIAL_NUMBER, " +
		"s.USERNAME AS USERNAME, s.SQL_TRACE AS SQL_TRACE, " +
		"s.SQL_TRACE_WAITS AS SQL_TRACE_WAITS, s.SQL_TRACE_BINDS AS SQL_TRACE_BINDS"
	if version[0] >= 12 {
		p.sql += ", s.CON_ID AS CON_ID, " + observer + " AS SOURCE_CON_ID"
		p.schema = append(p.schema, rowset.Column{Name: "CON_ID", Kind: rowset.Integer},
			rowset.Column{Name: "SOURCE_CON_ID", Kind: rowset.Integer})
	}
	p.sql += " FROM V$SESSION s WHERE s.SQL_TRACE = 'ENABLED'"
	if version[0] >= 12 {
		// Root keeps Oracle-visible rows. A PDB or non-CDB keeps its own CON_ID.
		p.sql += " AND (" + observer + " = 1 OR s.CON_ID = " + observer + ")"
	}
	p.sql += " ORDER BY s.SID, s.SERIAL#"
	return p, nil
}

// DecodeTracedSessions checks all rows without asserting transport completion.
func DecodeTracedSessions(result session.Result, options TracedSessionsOptions) (TracedSessionsResult, error) {
	p, err := tracedSessionsPlan(options)
	if err != nil {
		return TracedSessionsResult{}, err
	}
	return decodeTracedSessions(result, p)
}

func decodeTracedSessions(result session.Result, p selection) (TracedSessionsResult, error) {
	integerFields := []string{"INST_ID", "SID", "SERIAL_NUMBER"}
	if p.provenance.OracleMajor >= 12 {
		integerFields = append(integerFields, "CON_ID", "SOURCE_CON_ID")
	}
	index, err := columns(result, p, integerFields...)
	if err != nil {
		return TracedSessionsResult{}, err
	}
	rows := make([]TracedSession, len(result.Rows))
	container, hasContainer := index["CON_ID"]
	var observer session.Value
	for i, r := range result.Rows {
		row := TracedSession{
			InstanceID: r[index["INST_ID"]], SID: r[index["SID"]], SerialNumber: r[index["SERIAL_NUMBER"]],
			Username: r[index["USERNAME"]], SQLTrace: r[index["SQL_TRACE"]],
			SQLTraceWaits: r[index["SQL_TRACE_WAITS"]], SQLTraceBinds: r[index["SQL_TRACE_BINDS"]],
		}
		if row.InstanceID.Null || strings.TrimLeft(row.InstanceID.Text, "0") == "" || row.SID.Null || row.SerialNumber.Null ||
			row.SQLTrace.Null || row.SQLTrace.Text != "ENABLED" || (i > 0 && row.InstanceID != rows[0].InstanceID) {
			return TracedSessionsResult{}, ErrInvalidEvidence
		}
		if hasContainer {
			source := r[index["SOURCE_CON_ID"]]
			target := r[container]
			if source.Null || target.Null || (source.Text != "1" && source.Text != target.Text) ||
				(i > 0 && source != observer) {
				return TracedSessionsResult{}, ErrInvalidEvidence
			}
			observer = source
			row.ContainerID = &target
			row.SourceContainerID = &source
		}
		rows[i] = row
	}
	return TracedSessionsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadTracedSessions performs one read on an admitted connected-instance reader.
func ReadTracedSessions(ctx context.Context, reader Reader, request TracedSessionsRequest) (TracedSessionsResult, error) {
	p, err := tracedSessionsPlan(request.Options)
	if err != nil {
		return TracedSessionsResult{}, err
	}
	if !validReader(reader) || request.Reference.Validate() != nil {
		return TracedSessionsResult{}, ErrInvalidRequest
	}
	if err = readError(ctx, p, nil); err != nil {
		return TracedSessionsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Reference: request.Reference})
	if err = readError(ctx, p, err); err != nil {
		return TracedSessionsResult{}, err
	}
	facts, err := decodeTracedSessions(result, p)
	if err = readError(ctx, p, err); err != nil {
		return TracedSessionsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// TracedSessionsRows returns the caller's native cursor.
func TracedSessionsRows(ctx context.Context, q rowset.Queryer, options TracedSessionsOptions) (*sql.Rows, error) {
	p, err := tracedSessionsPlan(options)
	if err != nil {
		return nil, err
	}
	r, err := rowset.Query(ctx, q, p.sql)
	if err != nil {
		return nil, &Error{p.provenance.Source, err}
	}
	return r, nil
}

// TracedSessionsJSON returns complete, validated, bounded JSON.
func TracedSessionsJSON(ctx context.Context, q rowset.Queryer, options TracedSessionsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := tracedSessionsPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeTracedSessions(result, p)
		return err
	})
}
