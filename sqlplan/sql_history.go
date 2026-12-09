package sqlplan

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/marcuoli/go-oracle-info/internal/datetime"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
	"strconv"
	"strings"
)

// HistoryScope selects a single repository, instance and snapshot window.
// ContainerDBID is required on admitted multitenant-era releases. A pointer
// to zero selects Oracle's zero CON_DBID bucket when the repository records it.
type HistoryScope struct {
	DBID            uint32  `json:"dbid"`
	InstanceNumber  uint32  `json:"instance_number"`
	ContainerDBID   *uint32 `json:"container_dbid,omitempty"`
	AfterSnapshot   uint64  `json:"after_snapshot"`
	ThroughSnapshot uint64  `json:"through_snapshot"`
}

// SQLHistoryOptions selects AWR deltas for a single SQL ID. The caller must
// explicitly authorize Diagnostics Pack access for its admitted deployment.
type SQLHistoryOptions struct {
	OracleVersion             string
	SQLID                     string
	Scope                     HistoryScope
	DiagnosticsPackAuthorized bool
}

// SQLHistoryRequest supplies a caller reference and finite result limits.
type SQLHistoryRequest struct {
	Options   SQLHistoryOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// SQLHistoryRow preserves one AWR plan/snapshot observation. Delta counters
// cover the captured snapshot interval. NULL snapshot metadata can occur
// when the matching repository snapshot is unavailable to the reader.
type SQLHistoryRow struct {
	SnapshotID    session.Value
	SQLID         session.Value
	PlanHashValue session.Value
	Profile       session.Value
	ContainerID   *session.Value
	IntervalBegin session.Value
	IntervalEnd   session.Value
	StartupTime   session.Value
	Deltas        SQLCounters
}

// SQLHistoryResult contains the rows captured and visible for the selection.
type SQLHistoryResult struct {
	Provenance SQLProvenance
	Rows       []SQLHistoryRow
}

// SQLHistoryStatement selects per-snapshot AWR deltas with explicit bounds.
func SQLHistoryStatement(options SQLHistoryOptions) (string, []any, error) {
	p, err := sqlHistoryPlan(options)
	return p.sql, p.args, err
}

func sqlHistoryPlan(options SQLHistoryOptions) (sqlSelection, error) {
	if !options.DiagnosticsPackAuthorized {
		return sqlSelection{}, ErrDiagnosticsPackRequired
	}
	scope := options.Scope
	if !validSQLID(options.SQLID) || scope.DBID == 0 || scope.InstanceNumber == 0 ||
		scope.ThroughSnapshot <= scope.AfterSnapshot {
		return sqlSelection{}, ErrInvalidRequest
	}
	major, err := sqlVersion(options.OracleVersion)
	if err != nil {
		return sqlSelection{}, err
	}

	if (major >= 12) != (scope.ContainerDBID != nil) {
		return sqlSelection{}, ErrInvalidRequest
	}
	if scope.ContainerDBID != nil {
		container := *scope.ContainerDBID
		scope.ContainerDBID = &container
	}
	p := sqlSelection{
		deltas: true,
		args: []any{options.SQLID, scope.DBID, scope.InstanceNumber,
			strconv.FormatUint(scope.AfterSnapshot, 10), strconv.FormatUint(scope.ThroughSnapshot, 10)},
		provenance: SQLProvenance{
			Source: "DBA_HIST_SQLSTAT", Scope: "oracle_visible_awr_snapshot_deltas",
			OracleVersion: options.OracleVersion, SQLID: options.SQLID, History: &scope,
		},
	}
	selects := []string{
		p.addColumn("SNAP_ID", "h.SNAP_ID", true),
		p.addColumn("SQL_ID", "h.SQL_ID", false),
		p.addColumn("PLAN_HASH_VALUE", "h.PLAN_HASH_VALUE", true),
		p.addColumn("SQL_PROFILE", "h.SQL_PROFILE", false),
	}
	selects = append(selects,
		p.addColumn("INTERVAL_BEGIN", datetime.GregorianTimestamp9("s.BEGIN_INTERVAL_TIME"), false),
		p.addColumn("INTERVAL_END", datetime.GregorianTimestamp9("s.END_INTERVAL_TIME"), false),
		p.addColumn("STARTUP_TIME", datetime.GregorianTimestamp9("s.STARTUP_TIME"), false),
	)
	filter := "h.SQL_ID = :1 AND h.DBID = :2 AND h.INSTANCE_NUMBER = :3 AND h.SNAP_ID > TO_NUMBER(:4) AND h.SNAP_ID <= TO_NUMBER(:5)"
	order := "h.SNAP_ID, h.PLAN_HASH_VALUE"
	if scope.ContainerDBID != nil {
		selects = append(selects, p.addColumn("CON_ID", "h.CON_ID", true))
		p.args = append(p.args, *scope.ContainerDBID)
		filter += " AND h.CON_DBID = :6"
		order += ", h.CON_ID"
	}
	selects = p.appendCounters(selects, "h", "_DELTA")
	p.sql = "SELECT " + strings.Join(selects, ", ") + " FROM DBA_HIST_SQLSTAT h" +
		" LEFT JOIN DBA_HIST_SNAPSHOT s ON s.DBID = h.DBID AND s.INSTANCE_NUMBER = h.INSTANCE_NUMBER AND s.SNAP_ID = h.SNAP_ID" +
		" WHERE " + filter + " ORDER BY " + order
	return p, nil
}

// DecodeSQLHistory checks the snapshot window, SQL ID and exact counters of all rows.
func DecodeSQLHistory(result session.Result, options SQLHistoryOptions) (SQLHistoryResult, error) {
	p, err := sqlHistoryPlan(options)
	if err != nil {
		return SQLHistoryResult{}, err
	}
	return decodeSQLHistory(result, p)
}

func decodeSQLHistory(result session.Result, p sqlSelection) (SQLHistoryResult, error) {
	index, err := sqlColumns(result, p)
	if err != nil {
		return SQLHistoryResult{}, err
	}
	scope := p.provenance.History
	rows := make([]SQLHistoryRow, 0, len(result.Rows))
	for _, row := range result.Rows {
		fact := SQLHistoryRow{
			SnapshotID: row[index["SNAP_ID"]], SQLID: row[index["SQL_ID"]],
			PlanHashValue: row[index["PLAN_HASH_VALUE"]], Profile: row[index["SQL_PROFILE"]],
			IntervalBegin: row[index["INTERVAL_BEGIN"]], IntervalEnd: row[index["INTERVAL_END"]],
			StartupTime: row[index["STARTUP_TIME"]], Deltas: sqlCounters(row, index, "_DELTA"),
		}
		snap, err := strconv.ParseUint(fact.SnapshotID.Text, 10, 64)
		if err != nil || fact.SnapshotID.Null || snap <= scope.AfterSnapshot || snap > scope.ThroughSnapshot ||
			fact.SQLID.Null || fact.SQLID.Text != p.provenance.SQLID {
			return SQLHistoryResult{}, ErrInvalidEvidence
		}
		if i, ok := index["CON_ID"]; ok {
			value := row[i]
			fact.ContainerID = &value
		}
		rows = append(rows, fact)
	}
	return SQLHistoryResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadSQLHistory reads the admitted AWR source once and validates the full result.
func ReadSQLHistory(ctx context.Context, reader Reader, request SQLHistoryRequest) (SQLHistoryResult, error) {
	p, err := sqlHistoryPlan(request.Options)
	if err != nil {
		return SQLHistoryResult{}, err
	}
	facts, err := readSQLPerformance(ctx, reader, request.Reference, request.Limits, p, decodeSQLHistory)
	facts.Provenance.Complete = err == nil
	return facts, err
}

// SQLHistoryRows returns the actual caller-owned AWR cursor.
func SQLHistoryRows(ctx context.Context, q rowset.Queryer, options SQLHistoryOptions) (*sql.Rows, error) {
	p, err := sqlHistoryPlan(options)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// SQLHistoryJSON independently reads a complete, bounded AWR result.
func SQLHistoryJSON(ctx context.Context, q rowset.Queryer, options SQLHistoryOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := sqlHistoryPlan(options)
	if err != nil {
		return nil, err
	}
	return sqlPerformanceJSON(ctx, q, p, limits, decodeSQLHistory)
}
