package database

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// TDEActivationRow reports the recorded control-file flag for one visible
// source container. The flag conveys no keystore availability.
type TDEActivationRow struct {
	TDEIdentity
	MasterKeyActivated session.Value
}

// TDEActivationResult preserves the visible rows and independent completion.
type TDEActivationResult struct {
	Provenance DatasetProvenance
	Rows       []TDEActivationRow
}

func tdeActivationPlan(options TDEOptions) (datasetSelection, error) {
	// Oracle documents MASTERKEY_ACTIVATED from 18c even though the view is older.
	return tdePlan(options, "V$DATABASE_KEY_INFO", 18,
		[]rowset.Column{{Name: "MASTERKEY_ACTIVATED", Kind: rowset.Text}},
		[]string{"v.MASTERKEY_ACTIVATED AS MASTERKEY_ACTIVATED"}, "")
}

// TDEActivationStatement selects only the activation flag and scope evidence.
func TDEActivationStatement(options TDEOptions) (string, error) {
	p, err := tdeActivationPlan(options)
	return p.sql, err
}

// DecodeTDEActivation validates shape and scope without assuming transport completion.
func DecodeTDEActivation(result session.Result, options TDEOptions) (TDEActivationResult, error) {
	p, err := tdeActivationPlan(options)
	if err != nil {
		return TDEActivationResult{}, err
	}
	return decodeTDEActivation(result, p)
}

func decodeTDEActivation(result session.Result, p datasetSelection) (TDEActivationResult, error) {
	index, err := tdeIndex(result, p, "INST_ID", "CON_ID", "OBSERVER_CON_ID")
	if err != nil {
		return TDEActivationResult{}, err
	}
	rows := make([]TDEActivationRow, len(result.Rows))
	for i, row := range result.Rows {
		rows[i] = TDEActivationRow{TDEIdentity: tdeIdentity(row, index), MasterKeyActivated: row[index["MASTERKEY_ACTIVATED"]]}
	}
	return TDEActivationResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadTDEActivation reads the recorded activation flag from an admitted OPEN session.
func ReadTDEActivation(ctx context.Context, reader Reader, request TDERequest) (TDEActivationResult, error) {
	p, err := tdeActivationPlan(request.Options)
	if err != nil {
		return TDEActivationResult{}, err
	}
	result, err := queryTDE(ctx, reader, request, p)
	if err != nil {
		return TDEActivationResult{}, err
	}
	facts, err := decodeTDEActivation(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return TDEActivationResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// TDEActivationRows returns the actual caller-owned native cursor.
func TDEActivationRows(ctx context.Context, q rowset.Queryer, options TDEOptions) (*sql.Rows, error) {
	p, err := tdeActivationPlan(options)
	if err != nil {
		return nil, err
	}
	return tdeRows(ctx, q, p)
}

// TDEActivationJSON consumes a separate cursor and publishes only complete bounded JSON.
func TDEActivationJSON(ctx context.Context, q rowset.Queryer, options TDEOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := tdeActivationPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeTDEActivation(r, p); return err })
}
