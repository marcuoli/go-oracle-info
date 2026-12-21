package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

const tableAccessStatsLimit = 1000

// TableAccessStatsRow preserves one visible table or partition scan count since
// the reporting instance started. The connected PDB ID records read scope.
type TableAccessStatsRow struct {
	Owner         session.Value
	TableName     session.Value
	PartitionName session.Value
	InstanceID    session.Value
	ReadCount     session.Value
	ContainerID   session.Value
}

// TableAccessStatsOptions supplies the observed release of a caller-confirmed
// OPEN Autonomous Serverless PDB with access to DBA_TABLE_ACCESS_STATS.
type TableAccessStatsOptions struct{ OracleVersion string }

// TableAccessStatsRequest supplies scope and a stable caller reference.
type TableAccessStatsRequest struct {
	Options   TableAccessStatsOptions
	Reference reference.Reference
}

// TableAccessStatsResult keeps exact row and instance evidence. Read counts
// are scans rather than optimizer statistics or table row counts.
type TableAccessStatsResult struct {
	Provenance DatasetProvenance
	Rows       []TableAccessStatsRow
}

func tableAccessStatsPlan(options TableAccessStatsOptions, limit int) (datasetSelection, error) {
	major, ok := oracleversion.AutonomousServiceMajor(options.OracleVersion)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	if limit != rowset.UnlimitedRows && (limit < 1 || limit > rowset.MaxRows) {
		return datasetSelection{}, ErrInvalidRequest
	}
	query := `SELECT v.TABLE_OWNER AS TABLE_OWNER,
       v.TABLE_NAME AS TABLE_NAME,
       v.PARTITION_NAME AS PARTITION_NAME,
       TO_CHAR(v.INSTANCE_ID,'TM9') AS INSTANCE_ID,
       TO_CHAR(v.READ_COUNT,'TM9') AS READ_COUNT,
       SYS_CONTEXT('USERENV','CON_ID') AS CON_ID
FROM SYS.DBA_TABLE_ACCESS_STATS v
WHERE TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID')) > 2`
	if limit != rowset.UnlimitedRows {
		query += " AND ROWNUM <= " + strconv.Itoa(limit+1)
	}
	return datasetSelection{
		sql: query + "\nORDER BY v.TABLE_OWNER, v.TABLE_NAME, v.PARTITION_NAME NULLS FIRST, v.INSTANCE_ID",
		schema: []rowset.Column{
			{Name: "TABLE_OWNER", Kind: rowset.Text},
			{Name: "TABLE_NAME", Kind: rowset.Text},
			{Name: "PARTITION_NAME", Kind: rowset.Text},
			{Name: "INSTANCE_ID", Kind: rowset.Text},
			{Name: "READ_COUNT", Kind: rowset.Text},
			{Name: "CON_ID", Kind: rowset.Text},
		},
		provenance: DatasetProvenance{Source: "DBA_TABLE_ACCESS_STATS", OracleMajor: major, Scope: "current_pdb_application_table_scans_since_instance_startup"},
	}, nil
}

// TableAccessStatsStatement selects table scans within the admitted PDB.
func TableAccessStatsStatement(options TableAccessStatsOptions) (string, []any, error) {
	return TableAccessStatsStatementWithLimit(options, tableAccessStatsLimit)
}

// TableAccessStatsStatementWithLimit uses a finite positive cap and an overflow
// sentinel row, or rowset.UnlimitedRows for all visible rows in the current PDB.
func TableAccessStatsStatementWithLimit(options TableAccessStatsOptions, limit int) (string, []any, error) {
	p, err := tableAccessStatsPlan(options, limit)
	return p.sql, p.args, err
}

// DecodeTableAccessStats validates complete shape and scope after a caller-owned read.
func DecodeTableAccessStats(result session.Result, options TableAccessStatsOptions) (TableAccessStatsResult, error) {
	return DecodeTableAccessStatsWithLimit(result, options, tableAccessStatsLimit)
}

// DecodeTableAccessStatsWithLimit validates all rows using the selected cap.
func DecodeTableAccessStatsWithLimit(result session.Result, options TableAccessStatsOptions, limit int) (TableAccessStatsResult, error) {
	p, err := tableAccessStatsPlan(options, limit)
	if err != nil {
		return TableAccessStatsResult{}, err
	}
	return decodeTableAccessStats(result, p, limit)
}

func decodeTableAccessStats(result session.Result, p datasetSelection, limit int) (TableAccessStatsResult, error) {
	index, err := datasetColumns(result, p, "READ_COUNT", "INSTANCE_ID", "CON_ID")
	if err != nil {
		return TableAccessStatsResult{}, err
	}
	if len(result.Rows) > limit {
		return TableAccessStatsResult{}, rowset.ErrCapacity
	}
	out := TableAccessStatsResult{Provenance: p.provenance, Rows: make([]TableAccessStatsRow, 0, len(result.Rows))}
	var observedID string
	for _, row := range result.Rows {
		id := row[index["CON_ID"]]
		conID, err := strconv.ParseInt(id.Text, 10, 32)
		if id.Null || err != nil || conID <= 2 || (observedID != "" && observedID != id.Text) {
			return TableAccessStatsResult{}, ErrInvalidEvidence
		}
		observedID = id.Text
		out.Rows = append(out.Rows, TableAccessStatsRow{
			Owner:         row[index["TABLE_OWNER"]],
			TableName:     row[index["TABLE_NAME"]],
			PartitionName: row[index["PARTITION_NAME"]],
			InstanceID:    row[index["INSTANCE_ID"]],
			ReadCount:     row[index["READ_COUNT"]],
			ContainerID:   row[index["CON_ID"]],
		})
	}
	return out, nil
}

// ReadTableAccessStats executes once through the caller-admitted complete reader.
func ReadTableAccessStats(ctx context.Context, reader Reader, request TableAccessStatsRequest) (TableAccessStatsResult, error) {
	return ReadTableAccessStatsWithLimit(ctx, reader, request, tableAccessStatsLimit)
}

// ReadTableAccessStatsWithLimit uses a finite count or rowset.UnlimitedRows.
// The caller's reader still owns its own count and byte budgets.
func ReadTableAccessStatsWithLimit(ctx context.Context, reader Reader, request TableAccessStatsRequest, limit int) (TableAccessStatsResult, error) {
	p, err := tableAccessStatsPlan(request.Options, limit)
	if err != nil {
		return TableAccessStatsResult{}, err
	}
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
		return TableAccessStatsResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return TableAccessStatsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return TableAccessStatsResult{}, err
	}
	facts, err := decodeTableAccessStats(result, p, limit)
	if err = datasetReadError(ctx, p, err); err != nil {
		return TableAccessStatsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// TableAccessStatsRows returns the actual caller-owned cursor for the same SQL.
func TableAccessStatsRows(ctx context.Context, q rowset.Queryer, options TableAccessStatsOptions) (*sql.Rows, error) {
	return TableAccessStatsRowsWithLimit(ctx, q, options, tableAccessStatsLimit)
}

// TableAccessStatsRowsWithLimit returns the actual cursor. When limit is finite,
// the caller must check for the extra sentinel row before accepting the result.
func TableAccessStatsRowsWithLimit(ctx context.Context, q rowset.Queryer, options TableAccessStatsOptions, limit int) (*sql.Rows, error) {
	p, err := tableAccessStatsPlan(options, limit)
	if err != nil {
		return nil, err
	}
	r, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return r, nil
}

// TableAccessStatsJSON owns a separate bounded cursor and publishes only after
// successful validation, iteration and close.
func TableAccessStatsJSON(ctx context.Context, q rowset.Queryer, options TableAccessStatsOptions, limits rowset.Limits) (json.RawMessage, error) {
	return TableAccessStatsJSONWithLimit(ctx, q, options, tableAccessStatsLimit, limits)
}

// TableAccessStatsJSONWithLimit preserves the selected SQL cap and separate
// transport limits. Both must allow the result before any JSON is returned.
func TableAccessStatsJSONWithLimit(ctx context.Context, q rowset.Queryer, options TableAccessStatsOptions, limit int, limits rowset.Limits) (json.RawMessage, error) {
	p, err := tableAccessStatsPlan(options, limit)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeTableAccessStats(r, p, limit); return err })
}
