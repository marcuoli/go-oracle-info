package identity

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

const pdbSupplementalLoggingSQL = `SELECT ` + pdbLoggingSessionID + ` AS CON_ID, ` + pdbLoggingSessionName + ` AS CON_NAME,
       s.MINIMAL AS MINIMAL
FROM SYS.DBA_SUPPLEMENTAL_LOGGING s
WHERE ` + pdbLoggingSessionMatch

// PDBSupplementalLoggingRow preserves the PDB's raw MINIMAL flag, including SQL NULL.
type PDBSupplementalLoggingRow struct {
	ContainerID   uint32
	ContainerName string
	Minimal       session.Value
}

// PDBSupplementalLoggingResult distinguishes completed empty from a row with SQL NULL.
// Pure Decode does not establish transport completion.
type PDBSupplementalLoggingResult struct {
	Provenance DatasetProvenance
	Rows       []PDBSupplementalLoggingRow
}

// PDBSupplementalLoggingStatement selects only minimal supplemental logging for the exact current PDB.
func PDBSupplementalLoggingStatement(options PDBLoggingOptions) (string, []any, error) {
	p, err := pdbSupplementalLoggingPlan(options)
	return p.sql, p.args, err
}

func pdbSupplementalLoggingPlan(options PDBLoggingOptions) (datasetSelection, error) {
	return pdbLoggingPlan(options, 0, "SYS.DBA_SUPPLEMENTAL_LOGGING", pdbSupplementalLoggingSQL,
		rowset.Column{Name: "MINIMAL", Kind: rowset.Text})
}

// DecodePDBSupplementalLogging validates the shape, cardinality and exact PDB identity.
func DecodePDBSupplementalLogging(result session.Result, options PDBLoggingOptions) (PDBSupplementalLoggingResult, error) {
	p, err := pdbSupplementalLoggingPlan(options)
	if err != nil {
		return PDBSupplementalLoggingResult{}, err
	}
	return decodePDBSupplementalLogging(result, p, options)
}

func decodePDBSupplementalLogging(result session.Result, p datasetSelection, options PDBLoggingOptions) (PDBSupplementalLoggingResult, error) {
	index, err := pdbLoggingColumns(result, p, options)
	if err != nil {
		return PDBSupplementalLoggingResult{}, err
	}
	rows := make([]PDBSupplementalLoggingRow, len(result.Rows))
	for i, row := range result.Rows {
		rows[i] = PDBSupplementalLoggingRow{
			ContainerID: options.ContainerID, ContainerName: row[index["CON_NAME"]].Text,
			Minimal: row[index["MINIMAL"]],
		}
	}
	return PDBSupplementalLoggingResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadPDBSupplementalLogging executes one complete read on the admitted PDB reader.
func ReadPDBSupplementalLogging(ctx context.Context, reader Reader, request PDBLoggingRequest) (PDBSupplementalLoggingResult, error) {
	p, err := pdbSupplementalLoggingPlan(request.Options)
	if err != nil {
		return PDBSupplementalLoggingResult{}, err
	}
	return readPDBLogging(ctx, reader, request, p, decodePDBSupplementalLogging)
}

// PDBSupplementalLoggingRows returns the caller-native cursor. The caller owns iteration,
// terminal errors, closing, deadlines and budgets.
func PDBSupplementalLoggingRows(ctx context.Context, q rowset.Queryer, options PDBLoggingOptions) (*sql.Rows, error) {
	p, err := pdbSupplementalLoggingPlan(options)
	if err != nil {
		return nil, err
	}
	return pdbLoggingRows(ctx, q, p)
}

// PDBSupplementalLoggingJSON publishes a complete bounded result after validating PDB identity.
func PDBSupplementalLoggingJSON(ctx context.Context, q rowset.Queryer, options PDBLoggingOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := pdbSupplementalLoggingPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodePDBSupplementalLogging(result, p, options)
		return err
	})
}
