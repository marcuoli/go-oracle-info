package database

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// EncryptedTablespaceRow preserves the visible tablespace state without
// interpreting it as wallet availability. Status is unprojected before 12.2.
type EncryptedTablespaceRow struct {
	TDEIdentity
	TablespaceID session.Value
	Algorithm    session.Value
	Encrypted    session.Value
	Status       *session.Value
}

// EncryptedTablespacesResult can be complete and empty. It is separate from
// the dictionary definitions counted by ReadEncryption.
type EncryptedTablespacesResult struct {
	Provenance DatasetProvenance
	Rows       []EncryptedTablespaceRow
}

func encryptedTablespacesPlan(options TDEOptions) (datasetSelection, error) {
	version, ok := oracleversion.Parse(options.OracleVersion)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	fields := []rowset.Column{
		{Name: "TABLESPACE_ID", Kind: rowset.Integer},
		{Name: "ENCRYPTIONALG", Kind: rowset.Text},
		{Name: "ENCRYPTEDTS", Kind: rowset.Text},
	}
	expressions := []string{"v.TS# AS TABLESPACE_ID", "v.ENCRYPTIONALG AS ENCRYPTIONALG", "v.ENCRYPTEDTS AS ENCRYPTEDTS"}
	if version[0] > 12 || (version[0] == 12 && version[1] >= 2) {
		fields = append(fields, rowset.Column{Name: "STATUS", Kind: rowset.Text})
		expressions = append(expressions, "v.STATUS AS STATUS")
	}
	return tdePlan(options, "V$ENCRYPTED_TABLESPACES", 11, fields, expressions, "TABLESPACE_ID")
}

// EncryptedTablespacesStatement selects the documented OPEN tablespace projection.
func EncryptedTablespacesStatement(options TDEOptions) (string, error) {
	p, err := encryptedTablespacesPlan(options)
	return p.sql, err
}

// DecodeEncryptedTablespaces validates every row and retains raw flags and scope.
func DecodeEncryptedTablespaces(result session.Result, options TDEOptions) (EncryptedTablespacesResult, error) {
	p, err := encryptedTablespacesPlan(options)
	if err != nil {
		return EncryptedTablespacesResult{}, err
	}
	return decodeEncryptedTablespaces(result, p)
}

func decodeEncryptedTablespaces(result session.Result, p datasetSelection) (EncryptedTablespacesResult, error) {
	integerFields := []string{"TABLESPACE_ID", "INST_ID"}
	if p.provenance.OracleMajor >= 12 {
		integerFields = append(integerFields, "CON_ID", "OBSERVER_CON_ID")
	}
	index, err := tdeIndex(result, p, integerFields...)
	if err != nil {
		return EncryptedTablespacesResult{}, err
	}
	rows := make([]EncryptedTablespaceRow, len(result.Rows))
	for i, row := range result.Rows {
		rows[i] = EncryptedTablespaceRow{
			TDEIdentity:  tdeIdentity(row, index),
			TablespaceID: row[index["TABLESPACE_ID"]],
			Algorithm:    row[index["ENCRYPTIONALG"]],
			Encrypted:    row[index["ENCRYPTEDTS"]],
			Status:       tdeOptional(row, index, "STATUS"),
		}
	}
	return EncryptedTablespacesResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadEncryptedTablespaces reads one complete visible inventory on the admitted OPEN session.
func ReadEncryptedTablespaces(ctx context.Context, reader Reader, request TDERequest) (EncryptedTablespacesResult, error) {
	p, err := encryptedTablespacesPlan(request.Options)
	if err != nil {
		return EncryptedTablespacesResult{}, err
	}
	result, err := queryTDE(ctx, reader, request, p)
	if err != nil {
		return EncryptedTablespacesResult{}, err
	}
	facts, err := decodeEncryptedTablespaces(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return EncryptedTablespacesResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// EncryptedTablespacesRows returns the actual caller-owned native cursor.
func EncryptedTablespacesRows(ctx context.Context, q rowset.Queryer, options TDEOptions) (*sql.Rows, error) {
	p, err := encryptedTablespacesPlan(options)
	if err != nil {
		return nil, err
	}
	return tdeRows(ctx, q, p)
}

// EncryptedTablespacesJSON consumes a separate cursor and publishes only complete bounded JSON.
func EncryptedTablespacesJSON(ctx context.Context, q rowset.Queryer, options TDEOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := encryptedTablespacesPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeEncryptedTablespaces(r, p); return err })
}
