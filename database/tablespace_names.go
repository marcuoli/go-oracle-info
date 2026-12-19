package database

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// TablespaceNameRow preserves the visible ID, raw name and reporting scope.
type TablespaceNameRow struct {
	TDEIdentity
	TablespaceID session.Value
	Name         session.Value
}

// TablespaceNamesResult is a separate visible inventory that can be complete and empty.
type TablespaceNamesResult struct {
	Provenance DatasetProvenance
	Rows       []TablespaceNameRow
}

func tablespaceNamesPlan(options TDEOptions) (datasetSelection, error) {
	fields := []rowset.Column{
		{Name: "TABLESPACE_ID", Kind: rowset.Integer},
		{Name: "TABLESPACE_NAME", Kind: rowset.Text},
	}
	expressions := []string{"v.TS# AS TABLESPACE_ID", "v.NAME AS TABLESPACE_NAME"}
	// Qualifying the fixed view keeps the evidence independent of the session's
	// current-schema name resolution.
	return tdePlan(options, "SYS.V_$TABLESPACE", 9, fields, expressions, "TABLESPACE_ID")
}

// TablespaceNamesStatement selects the documented visible names in the admitted OPEN scope.
func TablespaceNamesStatement(options TDEOptions) (string, error) {
	p, err := tablespaceNamesPlan(options)
	return p.sql, err
}

// DecodeTablespaceNames validates the full projection and preserves raw names and scope.
func DecodeTablespaceNames(result session.Result, options TDEOptions) (TablespaceNamesResult, error) {
	p, err := tablespaceNamesPlan(options)
	if err != nil {
		return TablespaceNamesResult{}, err
	}
	return decodeTablespaceNames(result, p)
}

func decodeTablespaceNames(result session.Result, p datasetSelection) (TablespaceNamesResult, error) {
	integerFields := []string{"TABLESPACE_ID", "INST_ID"}
	if p.provenance.OracleMajor >= 12 {
		integerFields = append(integerFields, "CON_ID", "OBSERVER_CON_ID")
	}
	index, err := tdeIndex(result, p, integerFields...)
	if err != nil {
		return TablespaceNamesResult{}, err
	}
	rows := make([]TablespaceNameRow, len(result.Rows))
	for i, row := range result.Rows {
		rows[i] = TablespaceNameRow{
			TDEIdentity:  tdeIdentity(row, index),
			TablespaceID: row[index["TABLESPACE_ID"]],
			Name:         row[index["TABLESPACE_NAME"]],
		}
	}
	return TablespaceNamesResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadTablespaceNames reads the complete visible inventory on the admitted OPEN session.
func ReadTablespaceNames(ctx context.Context, reader Reader, request TDERequest) (TablespaceNamesResult, error) {
	p, err := tablespaceNamesPlan(request.Options)
	if err != nil {
		return TablespaceNamesResult{}, err
	}
	result, err := queryTDE(ctx, reader, request, p)
	if err != nil {
		return TablespaceNamesResult{}, err
	}
	facts, err := decodeTablespaceNames(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return TablespaceNamesResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// TablespaceNamesRows returns the actual caller-owned native cursor.
func TablespaceNamesRows(ctx context.Context, q rowset.Queryer, options TDEOptions) (*sql.Rows, error) {
	p, err := tablespaceNamesPlan(options)
	if err != nil {
		return nil, err
	}
	return tdeRows(ctx, q, p)
}

// TablespaceNamesJSON consumes a separate cursor and publishes only complete bounded JSON.
func TablespaceNamesJSON(ctx context.Context, q rowset.Queryer, options TDEOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := tablespaceNamesPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeTablespaceNames(r, p); return err })
}
