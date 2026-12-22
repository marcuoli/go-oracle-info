package database

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// NLSSessionOptions identifies the observed numeric release of the admitted session.
type NLSSessionOptions struct{ OracleVersion string }

// NLSSessionRequest supplies a caller-owned SQL reference on the same session.
type NLSSessionRequest struct {
	Options   NLSSessionOptions
	Reference reference.Reference
}

// NLSSessionRow is an effective session setting, including projected SQL NULL.
type NLSSessionRow struct {
	Name  session.Value
	Value session.Value
}

// NLSSessionResult contains only settings observed for the executing session.
// Decode alone does not establish transport completion.
type NLSSessionResult struct {
	Provenance DatasetProvenance
	Rows       []NLSSessionRow
}

// NLSSessionStatement selects the executing session's effective NLS values.
func NLSSessionStatement(options NLSSessionOptions) (string, []any, error) {
	p, err := nlsSessionPlan(options)
	return p.sql, p.args, err
}

func nlsSessionPlan(options NLSSessionOptions) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	const query = `SELECT p.PARAMETER AS NAME, p.VALUE AS VALUE
FROM NLS_SESSION_PARAMETERS p ORDER BY p.PARAMETER`
	return datasetSelection{
		sql:    query,
		schema: []rowset.Column{{Name: "NAME", Kind: rowset.Text}, {Name: "VALUE", Kind: rowset.Text}},
		provenance: DatasetProvenance{
			Source: "NLS_SESSION_PARAMETERS", OracleMajor: major, Scope: "executing_session_effective_nls_values",
		},
	}, nil
}

// DecodeNLSSession validates every row and preserves names and value text.
func DecodeNLSSession(result session.Result, options NLSSessionOptions) (NLSSessionResult, error) {
	p, err := nlsSessionPlan(options)
	if err != nil {
		return NLSSessionResult{}, err
	}
	return decodeNLSSession(result, p)
}

func decodeNLSSession(result session.Result, p datasetSelection) (NLSSessionResult, error) {
	index, err := datasetColumns(result, p)
	if err != nil {
		return NLSSessionResult{}, err
	}
	rows := make([]NLSSessionRow, len(result.Rows))
	for i, row := range result.Rows {
		name := row[index["NAME"]]
		if name.Null || name.Text == "" {
			return NLSSessionResult{}, ErrInvalidEvidence
		}
		rows[i] = NLSSessionRow{Name: name, Value: row[index["VALUE"]]}
	}
	return NLSSessionResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadNLSSession executes once through the caller's admitted, complete reader.
// Keep the same physical session when comparing other session-scoped facts.
func ReadNLSSession(ctx context.Context, reader Reader, request NLSSessionRequest) (NLSSessionResult, error) {
	p, err := nlsSessionPlan(request.Options)
	if err != nil {
		return NLSSessionResult{}, err
	}
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
		return NLSSessionResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return NLSSessionResult{}, err
	}
	raw, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return NLSSessionResult{}, err
	}
	facts, err := decodeNLSSession(raw, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return NLSSessionResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// NLSSessionRows transfers the native cursor to its caller.
func NLSSessionRows(ctx context.Context, q rowset.Queryer, options NLSSessionOptions) (*sql.Rows, error) {
	p, err := nlsSessionPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return rows, nil
}

// NLSSessionJSON publishes a bounded observation after cursor close and validation.
func NLSSessionJSON(ctx context.Context, q rowset.Queryer, options NLSSessionOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := nlsSessionPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(raw session.Result) error {
		_, err := decodeNLSSession(raw, p)
		return err
	})
}
