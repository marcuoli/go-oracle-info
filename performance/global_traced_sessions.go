package performance

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// GlobalTracedSessionsOptions supplies the observed numeric server version.
type GlobalTracedSessionsOptions struct{ OracleVersion string }

// GlobalTracedSessionsRequest supplies the caller-owned reference.
type GlobalTracedSessionsRequest struct {
	Options   GlobalTracedSessionsOptions
	Reference reference.Reference
}

// GlobalTracedSessionsResult preserves reporting members seen through GV$SESSION.
// Source IDs describe the connected observer and are absent when no rows were
// visible. SourceContainerID is also absent on pre-multitenant releases.
// Compare ObservedInstanceIDs with expected members outside this API. Transport
// completion does not establish full RAC visibility.
type GlobalTracedSessionsResult struct {
	Provenance          Provenance
	SourceInstanceID    *session.Value
	SourceContainerID   *session.Value
	ObservedInstanceIDs []session.Value
	Rows                []TracedSession
}

// GlobalTracedSessionsStatement reports enabled rows and visible reporting
// members through one connection and one GV$SESSION predicate.
func GlobalTracedSessionsStatement(options GlobalTracedSessionsOptions) (string, error) {
	p, err := globalTracedSessionsPlan(options)
	return p.sql, err
}

func globalTracedSessionsPlan(options GlobalTracedSessionsOptions) (selection, error) {
	local, err := tracedSessionsPlan(TracedSessionsOptions(options))
	if err != nil {
		return selection{}, err
	}
	p := selection{
		provenance: Provenance{Source: "GV$SESSION", OracleMajor: local.provenance.OracleMajor, Scope: "visible_traced_sessions_and_reporting_members"},
		schema: []rowset.Column{
			{Name: "INST_ID", Kind: rowset.Integer},
			{Name: "SOURCE_INST_ID", Kind: rowset.Integer},
			{Name: "ROW_KIND", Kind: rowset.Text},
			{Name: "SID", Kind: rowset.Integer},
			{Name: "SERIAL_NUMBER", Kind: rowset.Integer},
			{Name: "USERNAME", Kind: rowset.Text},
			{Name: "SQL_TRACE", Kind: rowset.Text},
			{Name: "SQL_TRACE_WAITS", Kind: rowset.Text},
			{Name: "SQL_TRACE_BINDS", Kind: rowset.Text},
		},
	}

	// A visible nontraced session contributes only a member witness when that
	// member has no enabled row. Rank and trace use the same admitted row set.
	const observer = "TO_NUMBER(SYS_CONTEXT('USERENV', 'CON_ID'))"
	var query strings.Builder
	query.WriteString("SELECT s.INST_ID AS INST_ID, SYS_CONTEXT('USERENV', 'INSTANCE') AS SOURCE_INST_ID, " +
		"CASE WHEN s.SQL_TRACE = 'ENABLED' THEN 'TRACED' ELSE 'MEMBER' END AS ROW_KIND, " +
		"CASE WHEN s.SQL_TRACE = 'ENABLED' THEN TO_CHAR(s.SID, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') END AS SID, " +
		"CASE WHEN s.SQL_TRACE = 'ENABLED' THEN TO_CHAR(s.SERIAL#, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') END AS SERIAL_NUMBER, " +
		"CASE WHEN s.SQL_TRACE = 'ENABLED' THEN s.USERNAME END AS USERNAME, " +
		"CASE WHEN s.SQL_TRACE = 'ENABLED' THEN s.SQL_TRACE END AS SQL_TRACE, " +
		"CASE WHEN s.SQL_TRACE = 'ENABLED' THEN s.SQL_TRACE_WAITS END AS SQL_TRACE_WAITS, " +
		"CASE WHEN s.SQL_TRACE = 'ENABLED' THEN s.SQL_TRACE_BINDS END AS SQL_TRACE_BINDS")
	if p.provenance.OracleMajor >= 12 {
		query.WriteString(", CASE WHEN s.SQL_TRACE = 'ENABLED' THEN s.CON_ID END AS CON_ID, " + observer + " AS SOURCE_CON_ID")
		p.schema = append(p.schema, rowset.Column{Name: "CON_ID", Kind: rowset.Integer}, rowset.Column{Name: "SOURCE_CON_ID", Kind: rowset.Integer})
	}
	query.WriteString(" FROM (SELECT v.INST_ID, v.SID, v.SERIAL#, v.USERNAME, v.SQL_TRACE, v.SQL_TRACE_WAITS, v.SQL_TRACE_BINDS")
	if p.provenance.OracleMajor >= 12 {
		query.WriteString(", v.CON_ID")
	}
	query.WriteString(", ROW_NUMBER() OVER (PARTITION BY v.INST_ID ORDER BY " +
		"CASE WHEN v.SQL_TRACE = 'ENABLED' THEN 0 ELSE 1 END, v.SID, v.SERIAL#) AS MEMBER_RANK FROM GV$SESSION v")
	if p.provenance.OracleMajor >= 12 {
		query.WriteString(" WHERE (" + observer + " = 1 OR v.CON_ID = " + observer + ")")
	}
	query.WriteString(") s WHERE s.SQL_TRACE = 'ENABLED' OR s.MEMBER_RANK = 1 ORDER BY s.INST_ID, s.SID, s.SERIAL#")
	p.sql = query.String()
	return p, nil
}

// DecodeGlobalTracedSessions decodes the entire observed row set without
// asserting that its transport completed.
func DecodeGlobalTracedSessions(result session.Result, options GlobalTracedSessionsOptions) (GlobalTracedSessionsResult, error) {
	p, err := globalTracedSessionsPlan(options)
	if err != nil {
		return GlobalTracedSessionsResult{}, err
	}
	return decodeGlobalTracedSessions(result, p)
}

func decodeGlobalTracedSessions(result session.Result, p selection) (GlobalTracedSessionsResult, error) {
	integers := []string{"INST_ID", "SOURCE_INST_ID", "SID", "SERIAL_NUMBER"}
	if p.provenance.OracleMajor >= 12 {
		integers = append(integers, "CON_ID", "SOURCE_CON_ID")
	}
	index, err := columns(result, p, integers...)
	if err != nil {
		return GlobalTracedSessionsResult{}, err
	}
	out := GlobalTracedSessionsResult{
		Provenance: p.provenance, ObservedInstanceIDs: make([]session.Value, 0), Rows: make([]TracedSession, 0),
	}
	members := make(map[string]string)
	conID, hasContainer := index["CON_ID"]
	for _, item := range result.Rows {
		inst := item[index["INST_ID"]]
		source := item[index["SOURCE_INST_ID"]]
		member := strings.TrimLeft(inst.Text, "0")
		if inst.Null || member == "" || source.Null || strings.TrimLeft(source.Text, "0") == "" ||
			(out.SourceInstanceID != nil && *out.SourceInstanceID != source) {
			return GlobalTracedSessionsResult{}, ErrInvalidEvidence
		}
		out.SourceInstanceID = &source
		var container, sourceContainer *session.Value
		if hasContainer {
			target := item[conID]
			observer := item[index["SOURCE_CON_ID"]]
			if observer.Null || (out.SourceContainerID != nil && *out.SourceContainerID != observer) {
				return GlobalTracedSessionsResult{}, ErrInvalidEvidence
			}
			container, sourceContainer = &target, &observer
			out.SourceContainerID = sourceContainer
		}
		kind := item[index["ROW_KIND"]].Text
		seen := members[member]
		if seen != "" && (seen != "TRACED" || kind != "TRACED") {
			return GlobalTracedSessionsResult{}, ErrInvalidEvidence
		}
		row := TracedSession{
			InstanceID: inst, SID: item[index["SID"]], SerialNumber: item[index["SERIAL_NUMBER"]],
			Username: item[index["USERNAME"]], SQLTrace: item[index["SQL_TRACE"]],
			SQLTraceWaits: item[index["SQL_TRACE_WAITS"]], SQLTraceBinds: item[index["SQL_TRACE_BINDS"]],
			ContainerID: container, SourceContainerID: sourceContainer,
		}
		switch kind {
		case "MEMBER":
			if !row.SID.Null || !row.SerialNumber.Null || !row.Username.Null || !row.SQLTrace.Null ||
				!row.SQLTraceWaits.Null || !row.SQLTraceBinds.Null || (container != nil && !container.Null) {
				return GlobalTracedSessionsResult{}, ErrInvalidEvidence
			}
		case "TRACED":
			if row.SID.Null || row.SerialNumber.Null || row.SQLTrace.Null || row.SQLTrace.Text != "ENABLED" ||
				(container != nil && (container.Null || (sourceContainer.Text != "1" && sourceContainer.Text != container.Text))) {
				return GlobalTracedSessionsResult{}, ErrInvalidEvidence
			}
			out.Rows = append(out.Rows, row)
		default:
			return GlobalTracedSessionsResult{}, ErrInvalidEvidence
		}
		if seen == "" {
			out.ObservedInstanceIDs = append(out.ObservedInstanceIDs, inst)
		}
		members[member] = kind
	}
	return out, nil
}

// ReadGlobalTracedSessions reads visible trace rows and member witnesses on the
// already admitted caller-owned connection.
func ReadGlobalTracedSessions(ctx context.Context, reader Reader, request GlobalTracedSessionsRequest) (GlobalTracedSessionsResult, error) {
	p, err := globalTracedSessionsPlan(request.Options)
	if err != nil {
		return GlobalTracedSessionsResult{}, err
	}
	if !validReader(reader) || request.Reference.Validate() != nil {
		return GlobalTracedSessionsResult{}, ErrInvalidRequest
	}
	if err = readError(ctx, p, nil); err != nil {
		return GlobalTracedSessionsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Reference: request.Reference})
	if err = readError(ctx, p, err); err != nil {
		return GlobalTracedSessionsResult{}, err
	}
	facts, err := decodeGlobalTracedSessions(result, p)
	if err = readError(ctx, p, err); err != nil {
		return GlobalTracedSessionsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// GlobalTracedSessionsRows transfers the native rectangular cursor to the caller.
// ROW_KIND distinguishes traced rows from member witnesses.
func GlobalTracedSessionsRows(ctx context.Context, q rowset.Queryer, options GlobalTracedSessionsOptions) (*sql.Rows, error) {
	p, err := globalTracedSessionsPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql)
	if err != nil {
		return nil, &Error{p.provenance.Source, err}
	}
	return rows, nil
}

// GlobalTracedSessionsJSON reports complete bounded rectangular evidence,
// including distinct member-witness records when a member has no enabled rows.
func GlobalTracedSessionsJSON(ctx context.Context, q rowset.Queryer, options GlobalTracedSessionsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := globalTracedSessionsPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeGlobalTracedSessions(result, p)
		return err
	})
}
