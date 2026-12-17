package identity

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

const pdbForceLoggingSQL = `SELECT TO_CHAR(p.PDB_ID,'TM9') AS CON_ID, p.PDB_NAME AS CON_NAME,
       p.FORCE_LOGGING AS FORCE_LOGGING, p.FORCE_NOLOGGING AS FORCE_NOLOGGING
FROM SYS.DBA_PDBS p
WHERE p.PDB_ID = TO_NUMBER(` + pdbLoggingSessionID + `)
  AND NLSSORT(p.PDB_NAME,'NLS_SORT=BINARY') = NLSSORT(` + pdbLoggingSessionName + `,'NLS_SORT=BINARY')
  AND ` + pdbLoggingSessionMatch

// PDBForceLoggingRow preserves the two independent PDB flags, including SQL NULL.
type PDBForceLoggingRow struct {
	ContainerID    uint32
	ContainerName  string
	ForceLogging   session.Value
	ForceNoLogging session.Value
}

// PDBForceLoggingResult distinguishes completed empty from a row with SQL NULL.
// Pure Decode does not establish transport completion.
type PDBForceLoggingResult struct {
	Provenance DatasetProvenance
	Rows       []PDBForceLoggingRow
}

// PDBForceLoggingStatement selects the exact current user-PDB dictionary row.
func PDBForceLoggingStatement(options PDBLoggingOptions) (string, []any, error) {
	p, err := pdbForceLoggingPlan(options)
	return p.sql, p.args, err
}

func pdbForceLoggingPlan(options PDBLoggingOptions) (datasetSelection, error) {
	return pdbLoggingPlan(options, 2, "SYS.DBA_PDBS", pdbForceLoggingSQL,
		rowset.Column{Name: "FORCE_LOGGING", Kind: rowset.Text}, rowset.Column{Name: "FORCE_NOLOGGING", Kind: rowset.Text})
}

// DecodePDBForceLogging validates the shape, cardinality and exact PDB identity.
func DecodePDBForceLogging(result session.Result, options PDBLoggingOptions) (PDBForceLoggingResult, error) {
	p, err := pdbForceLoggingPlan(options)
	if err != nil {
		return PDBForceLoggingResult{}, err
	}
	return decodePDBForceLogging(result, p, options)
}

func decodePDBForceLogging(result session.Result, p datasetSelection, options PDBLoggingOptions) (PDBForceLoggingResult, error) {
	index, err := pdbLoggingColumns(result, p, options)
	if err != nil {
		return PDBForceLoggingResult{}, err
	}
	rows := make([]PDBForceLoggingRow, len(result.Rows))
	for i, row := range result.Rows {
		rows[i] = PDBForceLoggingRow{
			ContainerID: options.ContainerID, ContainerName: row[index["CON_NAME"]].Text,
			ForceLogging:   row[index["FORCE_LOGGING"]],
			ForceNoLogging: row[index["FORCE_NOLOGGING"]],
		}
	}
	return PDBForceLoggingResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadPDBForceLogging executes one complete read on the admitted PDB reader.
func ReadPDBForceLogging(ctx context.Context, reader Reader, request PDBLoggingRequest) (PDBForceLoggingResult, error) {
	p, err := pdbForceLoggingPlan(request.Options)
	if err != nil {
		return PDBForceLoggingResult{}, err
	}
	return readPDBLogging(ctx, reader, request, p, decodePDBForceLogging)
}

// PDBForceLoggingRows returns the caller-native cursor. The caller owns iteration,
// terminal errors, closing, deadlines and budgets.
func PDBForceLoggingRows(ctx context.Context, q rowset.Queryer, options PDBLoggingOptions) (*sql.Rows, error) {
	p, err := pdbForceLoggingPlan(options)
	if err != nil {
		return nil, err
	}
	return pdbLoggingRows(ctx, q, p)
}

// PDBForceLoggingJSON publishes a complete bounded result after validating PDB identity.
func PDBForceLoggingJSON(ctx context.Context, q rowset.Queryer, options PDBLoggingOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := pdbForceLoggingPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodePDBForceLogging(result, p, options)
		return err
	})
}
