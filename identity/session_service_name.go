package identity

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

const sessionServiceNameSQL = "SELECT SYS_CONTEXT('USERENV','SERVICE_NAME') AS SERVICE_NAME FROM DUAL"

// SessionServiceNameOptions carries the independently observed numeric Oracle release.
type SessionServiceNameOptions struct {
	OracleVersion string
}

// SessionServiceNameRequest supplies the admitted release and a caller-owned reference.
type SessionServiceNameRequest struct {
	Options   SessionServiceNameOptions
	Reference reference.Reference
}

// SessionServiceNameRow preserves the executing session's original service name or SQL NULL.
type SessionServiceNameRow struct {
	ServiceName session.Value
}

// SessionServiceNameResult retains the selected source and its zero or one rows.
// Only successful Read and JSON calls attest complete consumption.
type SessionServiceNameResult struct {
	Provenance DatasetProvenance
	Rows       []SessionServiceNameRow
}

// SessionServiceNameStatement selects the executing session's SERVICE_NAME context.
func SessionServiceNameStatement(options SessionServiceNameOptions) (string, []any, error) {
	plan, err := sessionServiceNamePlan(options)
	return plan.sql, plan.args, err
}

func sessionServiceNamePlan(options SessionServiceNameOptions) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok || major < 10 {
		// The Oracle 9.2 USERENV contract omits SERVICE_NAME. Oracle documents it in 10.1.
		return datasetSelection{}, ErrUnsupportedVersion
	}
	return datasetSelection{
		sql:    sessionServiceNameSQL,
		schema: []rowset.Column{{Name: "SERVICE_NAME", Kind: rowset.Text}},
		provenance: DatasetProvenance{
			Source: "SYS_CONTEXT(USERENV.SERVICE_NAME)", OracleMajor: major,
			Scope: "executing_session_service_name",
		},
	}, nil
}

// DecodeSessionServiceName validates the projection and preserves empty evidence separately from NULL.
func DecodeSessionServiceName(result session.Result, options SessionServiceNameOptions) (SessionServiceNameResult, error) {
	plan, err := sessionServiceNamePlan(options)
	if err != nil {
		return SessionServiceNameResult{}, err
	}
	return decodeSessionServiceName(result, plan)
}

func decodeSessionServiceName(result session.Result, plan datasetSelection) (SessionServiceNameResult, error) {
	columns, err := datasetColumns(result, plan)
	if err != nil || len(result.Rows) > 1 {
		return SessionServiceNameResult{}, ErrInvalidEvidence
	}
	rows := make([]SessionServiceNameRow, len(result.Rows))
	for i, row := range result.Rows {
		rows[i].ServiceName = row[columns["SERVICE_NAME"]]
	}
	return SessionServiceNameResult{Provenance: plan.provenance, Rows: rows}, nil
}

// ReadSessionServiceName reads the context once through an admitted complete reader.
func ReadSessionServiceName(ctx context.Context, reader Reader, request SessionServiceNameRequest) (SessionServiceNameResult, error) {
	plan, err := sessionServiceNamePlan(request.Options)
	if err != nil {
		return SessionServiceNameResult{}, err
	}
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
		return SessionServiceNameResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, plan, nil); err != nil {
		return SessionServiceNameResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: plan.sql, Reference: request.Reference})
	if err = datasetReadError(ctx, plan, err); err != nil {
		return SessionServiceNameResult{}, err
	}
	facts, err := decodeSessionServiceName(result, plan)
	if err = datasetReadError(ctx, plan, err); err != nil {
		return SessionServiceNameResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// SessionServiceNameRows returns the caller-native cursor. The caller owns its
// iteration, close, session affinity and stream budget.
func SessionServiceNameRows(ctx context.Context, q rowset.Queryer, options SessionServiceNameOptions) (*sql.Rows, error) {
	plan, err := sessionServiceNamePlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, plan.sql)
	if err != nil {
		return nil, &DatasetError{Source: plan.provenance.Source, cause: err}
	}
	return rows, nil
}

// SessionServiceNameJSON independently consumes the selected source through a
// bounded native cursor and returns no JSON on query, validation or close failure.
func SessionServiceNameJSON(ctx context.Context, q rowset.Queryer, options SessionServiceNameOptions, limits rowset.Limits) (json.RawMessage, error) {
	plan, err := sessionServiceNamePlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, plan, limits, func(result session.Result) error {
		_, err := decodeSessionServiceName(result, plan)
		return err
	})
}
