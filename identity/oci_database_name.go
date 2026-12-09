package identity

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// OCIDatabaseNameOptions admits the observed numeric version on a caller-admitted
// OPEN Autonomous Database PDB using the same release families as CloudIdentity.
type OCIDatabaseNameOptions struct{ OracleVersion string }

// OCIDatabaseNameRequest supplies the admitted source and caller-owned reference.
type OCIDatabaseNameRequest struct {
	Options   OCIDatabaseNameOptions
	Reference reference.Reference
}

// OCIDatabaseNameRow preserves the OCI Database Name, including SQL NULL.
// It is distinct from OCI displayName and the internal database/PDB identifiers.
type OCIDatabaseNameRow struct{ Name session.Value }

// OCIDatabaseNameResult distinguishes no visible row from a nullable name.
// Pure Decode validates supplied evidence without claiming transport completion.
type OCIDatabaseNameResult struct {
	Provenance DatasetProvenance
	Rows       []OCIDatabaseNameRow
}

// OCIDatabaseNameStatement selects only CloudIdentity's configured database name.
func OCIDatabaseNameStatement(options OCIDatabaseNameOptions) (string, []any, error) {
	p, err := ociDatabaseNamePlan(options)
	return p.sql, p.args, err
}

func ociDatabaseNamePlan(options OCIDatabaseNameOptions) (datasetSelection, error) {
	// Share qualification, the exact field expression and current-PDB scope with
	// CloudIdentity. The punctual property does not collect OCIDs or network data.
	p, err := cloudIdentityPlan(CloudIdentityOptions(options))
	if err != nil {
		return datasetSelection{}, err
	}
	p.sql = "SELECT " + cloudIdentityDatabaseNameColumn + "\n" + cloudIdentityCurrentPDB
	p.schema = []rowset.Column{{Name: "DATABASE_NAME", Kind: rowset.Text}}
	p.provenance.Source = "V$PDBS.CLOUD_IDENTITY.DATABASE_NAME"
	return p, nil
}

// DecodeOCIDatabaseName validates the complete shape and scalar cardinality.
func DecodeOCIDatabaseName(result session.Result, options OCIDatabaseNameOptions) (OCIDatabaseNameResult, error) {
	p, err := ociDatabaseNamePlan(options)
	if err != nil {
		return OCIDatabaseNameResult{}, err
	}
	return decodeOCIDatabaseName(result, p)
}

func decodeOCIDatabaseName(result session.Result, p datasetSelection) (OCIDatabaseNameResult, error) {
	index, err := datasetColumns(result, p)
	if err != nil || len(result.Rows) > 1 {
		return OCIDatabaseNameResult{}, ErrInvalidEvidence
	}
	rows := make([]OCIDatabaseNameRow, len(result.Rows))
	for i, row := range result.Rows {
		rows[i] = OCIDatabaseNameRow{Name: row[index["DATABASE_NAME"]]}
	}
	return OCIDatabaseNameResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadOCIDatabaseName executes once through the admitted complete bounded reader.
// It returns no facts after a query, decode, terminal, close or cancellation error.
func ReadOCIDatabaseName(ctx context.Context, reader Reader, request OCIDatabaseNameRequest) (OCIDatabaseNameResult, error) {
	p, err := ociDatabaseNamePlan(request.Options)
	if err != nil {
		return OCIDatabaseNameResult{}, err
	}
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
		return OCIDatabaseNameResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return OCIDatabaseNameResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return OCIDatabaseNameResult{}, err
	}
	facts, err := decodeOCIDatabaseName(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return OCIDatabaseNameResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// OCIDatabaseNameRows returns the actual caller-native cursor. Its caller owns
// iteration, Err, Close, deadlines, budgets and current-PDB admission.
func OCIDatabaseNameRows(ctx context.Context, q rowset.Queryer, options OCIDatabaseNameOptions) (*sql.Rows, error) {
	p, err := ociDatabaseNamePlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{Source: p.provenance.Source, cause: err}
	}
	return rows, nil
}

// OCIDatabaseNameJSON reads a separate complete bounded source cursor. Query,
// scan, finalization, validation, cancellation and capacity errors return nil JSON.
func OCIDatabaseNameJSON(ctx context.Context, q rowset.Queryer, options OCIDatabaseNameOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := ociDatabaseNamePlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeOCIDatabaseName(result, p)
		return err
	})
}
