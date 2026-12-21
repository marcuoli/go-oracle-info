// Package database selects connected database configuration and capabilities.
// Callers admit dictionary privileges and root/PDB/instance scope; no scope changes occur here.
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

// ConfigurationRow preserves source values and SQL NULL without application policy.
type ConfigurationRow struct{ Value session.Value }

// ConfigurationOptions admits the independently reviewed source selection.
// New projections admit numeric majors 19, 21 and 23. Oracle 26ai uses its
// observed numeric version. Older compatibility selectors remain unchanged.
type ConfigurationOptions struct{ OracleMajor int }

// ConfigurationRequest supplies admitted options and a caller-owned SQL reference.
type ConfigurationRequest struct {
	Options   ConfigurationOptions
	Reference reference.Reference
}

// ConfigurationResult retains source order and duplicates. Pure Decode does not
// establish transport completion; successful owned Read/JSON does.
type ConfigurationResult struct {
	Provenance DatasetProvenance
	Rows       []ConfigurationRow
}

// ConfigurationStatement selects reviewed SQL with bound values, owning no connection.
func ConfigurationStatement(options ConfigurationOptions) (string, []any, error) {
	return ConfigurationStatementForRelease(options, "")
}

// ConfigurationStatementForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ConfigurationStatement admission.
func ConfigurationStatementForRelease(options ConfigurationOptions, version string) (string, []any, error) {
	p, err := configurationDatasetPlanForRelease(options, version)
	return p.sql, p.args, err
}

func configurationDatasetPlan(options ConfigurationOptions) (datasetSelection, error) {
	return configurationDatasetPlanForRelease(options, "")
}

func configurationDatasetPlanForRelease(options ConfigurationOptions, version string) (datasetSelection, error) {
	if version == "" {
		if err := datasetMajor(options.OracleMajor); err != nil {
			return datasetSelection{}, err
		}
	} else if !oracleversion.MatchesFamily(version, options.OracleMajor, 9, 2) {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	query := "SELECT VALUE AS VALUE FROM V$PARAMETER WHERE NAME='cluster_database'"
	return datasetSelection{sql: query, args: nil, schema: []rowset.Column{{Name: "VALUE", Kind: rowset.Text}}, provenance: DatasetProvenance{Source: "V$PARAMETER", OracleMajor: options.OracleMajor, Scope: "current_session_cluster_database_parameter_raw"}}, nil
}

// DecodeConfiguration validates the entire shape and every row before returning facts.
func DecodeConfiguration(result session.Result, options ConfigurationOptions) (ConfigurationResult, error) {
	return DecodeConfigurationForRelease(result, options, "")
}

// DecodeConfigurationForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains DecodeConfiguration admission.
func DecodeConfigurationForRelease(result session.Result, options ConfigurationOptions, version string) (ConfigurationResult, error) {
	p, err := configurationDatasetPlanForRelease(options, version)
	if err != nil {
		return ConfigurationResult{}, err
	}
	return decodeDatasetConfiguration(result, p)
}

func decodeDatasetConfiguration(result session.Result, p datasetSelection) (ConfigurationResult, error) {
	index, err := datasetColumns(result, p)
	if err != nil {
		return ConfigurationResult{}, err
	}
	if len(result.Rows) > 1 {
		return ConfigurationResult{}, ErrInvalidEvidence
	}
	rows := make([]ConfigurationRow, len(result.Rows))
	for i, r := range result.Rows {
		rows[i] = ConfigurationRow{Value: r[index["VALUE"]]}
	}
	return ConfigurationResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadConfiguration executes once through an admitted complete bounded reader.
// Query/terminal/close/cancellation/domain failures publish no successful prefix.
func ReadConfiguration(ctx context.Context, reader Reader, request ConfigurationRequest) (ConfigurationResult, error) {
	return ReadConfigurationForRelease(ctx, reader, request, "")
}

// ReadConfigurationForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ReadConfiguration admission.
func ReadConfigurationForRelease(ctx context.Context, reader Reader, request ConfigurationRequest, version string) (ConfigurationResult, error) {
	p, err := configurationDatasetPlanForRelease(request.Options, version)
	if err != nil {
		return ConfigurationResult{}, err
	}
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
		return ConfigurationResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return ConfigurationResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return ConfigurationResult{}, err
	}
	facts, err := decodeDatasetConfiguration(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return ConfigurationResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ConfigurationRows returns the actual caller-native cursor; its caller owns
// Next/Scan/Err/Close, affinity, cancellation and finite stream budgets.
func ConfigurationRows(ctx context.Context, q rowset.Queryer, options ConfigurationOptions) (*sql.Rows, error) {
	return ConfigurationRowsForRelease(ctx, q, options, "")
}

// ConfigurationRowsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ConfigurationRows admission.
func ConfigurationRowsForRelease(ctx context.Context, q rowset.Queryer, options ConfigurationOptions, version string) (*sql.Rows, error) {
	p, err := configurationDatasetPlanForRelease(options, version)
	if err != nil {
		return nil, err
	}
	r, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return r, nil
}

// ConfigurationJSON consumes an independent complete cursor through shared rowset,
// validates domain facts and publishes nothing on any failure or budget overflow.
func ConfigurationJSON(ctx context.Context, q rowset.Queryer, options ConfigurationOptions, limits rowset.Limits) (json.RawMessage, error) {
	return ConfigurationJSONForRelease(ctx, q, options, limits, "")
}

// ConfigurationJSONForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ConfigurationJSON admission.
func ConfigurationJSONForRelease(ctx context.Context, q rowset.Queryer, options ConfigurationOptions, limits rowset.Limits, version string) (json.RawMessage, error) {
	p, err := configurationDatasetPlanForRelease(options, version)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeDatasetConfiguration(r, p); return err })
}

// ConfigurationSQL reads the cluster configuration parameter, not proven RAC membership.
const ConfigurationSQL = `SELECT CASE WHEN VALUE='TRUE' THEN 'RAC' ELSE 'Single Instance' END AS VALUE FROM V$PARAMETER WHERE NAME='cluster_database'`
