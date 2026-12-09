package sqlplan

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// SQLCacheOptions selects the visible cached children of one SQL ID.
type SQLCacheOptions struct {
	OracleVersion string
	SQLID         string
}

// SQLCacheRequest supplies the caller-owned reference and finite result limits.
type SQLCacheRequest struct {
	Options   SQLCacheOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// CachedCursor preserves cumulative counters for one loaded child cursor.
// Optional fields are nil only when the release does not project them.
type CachedCursor struct {
	InstanceNumber session.Value
	SQLID          session.Value
	ChildNumber    session.Value
	ChildAddress   session.Value
	PlanHashValue  session.Value
	Profile        session.Value
	Baseline       *session.Value
	ContainerID    *session.Value
	SQLCounters
}

// SQLCacheResult contains visible child cursors, ordered by instance and cursor.
type SQLCacheResult struct {
	Provenance SQLProvenance
	Rows       []CachedCursor
}

// SQLCacheStatement selects per-child counters without running the observed SQL.
func SQLCacheStatement(options SQLCacheOptions) (string, []any, error) {
	p, err := sqlCachePlan(options)
	return p.sql, p.args, err
}

func sqlCachePlan(options SQLCacheOptions) (sqlSelection, error) {
	if !validSQLID(options.SQLID) {
		return sqlSelection{}, ErrInvalidRequest
	}
	major, err := sqlVersion(options.OracleVersion)
	if err != nil {
		return sqlSelection{}, err
	}
	p := sqlSelection{
		args: []any{options.SQLID},
		provenance: SQLProvenance{
			Source: "GV$SQL", Scope: "oracle_visible_child_cursors",
			OracleVersion: options.OracleVersion, SQLID: options.SQLID,
		},
	}
	selects := []string{
		p.addColumn("INSTANCE_NUMBER", "q.INST_ID", true),
		p.addColumn("SQL_ID", "q.SQL_ID", false),
		p.addColumn("CHILD_NUMBER", "q.CHILD_NUMBER", true),
		p.addColumn("CHILD_ADDRESS", "RAWTOHEX(q.CHILD_ADDRESS)", false),
		p.addColumn("PLAN_HASH_VALUE", "q.PLAN_HASH_VALUE", true),
		p.addColumn("SQL_PROFILE", "q.SQL_PROFILE", false),
	}
	order := "q.INST_ID"
	if major >= 11 {
		selects = append(selects, p.addColumn("SQL_PLAN_BASELINE", "q.SQL_PLAN_BASELINE", false))
	}
	if major >= 12 {
		selects = append(selects, p.addColumn("CON_ID", "q.CON_ID", true))
		order += ", q.CON_ID"
	}
	selects = p.appendCounters(selects, "q", "")
	p.sql = "SELECT " + strings.Join(selects, ", ") + " FROM GV$SQL q WHERE q.SQL_ID = :1" +
		" ORDER BY " + order + ", q.CHILD_NUMBER, q.CHILD_ADDRESS"
	return p, nil
}

// DecodeSQLCache validates the shape, counters and exact SQL ID of every row.
func DecodeSQLCache(result session.Result, options SQLCacheOptions) (SQLCacheResult, error) {
	p, err := sqlCachePlan(options)
	if err != nil {
		return SQLCacheResult{}, err
	}
	return decodeSQLCache(result, p)
}

func decodeSQLCache(result session.Result, p sqlSelection) (SQLCacheResult, error) {
	index, err := sqlColumns(result, p)
	if err != nil {
		return SQLCacheResult{}, err
	}
	rows := make([]CachedCursor, 0, len(result.Rows))
	for _, row := range result.Rows {
		cursor := CachedCursor{
			InstanceNumber: row[index["INSTANCE_NUMBER"]], SQLID: row[index["SQL_ID"]],
			ChildNumber: row[index["CHILD_NUMBER"]], ChildAddress: row[index["CHILD_ADDRESS"]],
			PlanHashValue: row[index["PLAN_HASH_VALUE"]], Profile: row[index["SQL_PROFILE"]],
			SQLCounters: sqlCounters(row, index, ""),
		}
		if cursor.SQLID.Null || cursor.SQLID.Text != p.provenance.SQLID ||
			cursor.InstanceNumber.Null || strings.TrimLeft(cursor.InstanceNumber.Text, "0") == "" ||
			cursor.ChildNumber.Null || cursor.ChildAddress.Null || cursor.ChildAddress.Text == "" {
			return SQLCacheResult{}, ErrInvalidEvidence
		}
		if i, ok := index["SQL_PLAN_BASELINE"]; ok {
			value := row[i]
			cursor.Baseline = &value
		}
		if i, ok := index["CON_ID"]; ok {
			value := row[i]
			cursor.ContainerID = &value
		}
		rows = append(rows, cursor)
	}
	return SQLCacheResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadSQLCache reads the complete visible cache observation once.
func ReadSQLCache(ctx context.Context, reader Reader, request SQLCacheRequest) (SQLCacheResult, error) {
	p, err := sqlCachePlan(request.Options)
	if err != nil {
		return SQLCacheResult{}, err
	}
	facts, err := readSQLPerformance(ctx, reader, request.Reference, request.Limits, p, decodeSQLCache)
	facts.Provenance.Complete = err == nil
	return facts, err
}

// SQLCacheRows returns a caller-owned native cursor.
func SQLCacheRows(ctx context.Context, q rowset.Queryer, options SQLCacheOptions) (*sql.Rows, error) {
	p, err := sqlCachePlan(options)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// SQLCacheJSON consumes a separate cursor and returns bounded, validated JSON.
func SQLCacheJSON(ctx context.Context, q rowset.Queryer, options SQLCacheOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := sqlCachePlan(options)
	if err != nil {
		return nil, err
	}
	return sqlPerformanceJSON(ctx, q, p, limits, decodeSQLCache)
}
