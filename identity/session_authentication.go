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

// SessionAuthenticationRow retains Oracle's current session context as returned,
// including exact text and SQL NULL. Treat identity values as caller-private.
type SessionAuthenticationRow struct {
	SessionUser           session.Value
	AuthenticatedIdentity session.Value
	AuthenticationMethod  session.Value
	CurrentSchema         session.Value
	ProxyUser             session.Value
	IsDBA                 session.Value
}

// SessionAuthenticationOptions supplies the observed Oracle major release for
// 11g and later. Use a WithVersion entry point when selecting for 10g Release 2.
type SessionAuthenticationOptions struct{ OracleMajor int }

// SessionAuthenticationRequest supplies the release and caller-owned SQL reference.
type SessionAuthenticationRequest struct {
	Options   SessionAuthenticationOptions
	Reference reference.Reference
}

// SessionAuthenticationResult retains typed context and query provenance.
// Pure Decode does not establish transport completion.
type SessionAuthenticationResult struct {
	Provenance DatasetProvenance
	Rows       []SessionAuthenticationRow
}

// SessionAuthenticationStatement selects the current executing session's
// authentication and name-resolution context without changing session state.
func SessionAuthenticationStatement(options SessionAuthenticationOptions) (string, []any, error) {
	p, err := sessionAuthenticationPlan(options)
	return p.sql, p.args, err
}

// SessionAuthenticationStatementWithVersion also admits Oracle 10g Release 2
// when the observed numeric version establishes the source's availability.
func SessionAuthenticationStatementWithVersion(oracleVersion string) (string, []any, error) {
	p, err := sessionAuthenticationVersionPlan(oracleVersion)
	return p.sql, p.args, err
}

func sessionAuthenticationVersionPlan(oracleVersion string) (datasetSelection, error) {
	version, ok := oracleversion.Parse(oracleVersion)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	// 10g Release 1 lacked two of the projected USERENV attributes.
	if version[0] == 10 && version[1] == 2 {
		return sessionAuthenticationProjection(10), nil
	}
	return sessionAuthenticationPlan(SessionAuthenticationOptions{OracleMajor: int(version[0])})
}

func sessionAuthenticationPlan(options SessionAuthenticationOptions) (datasetSelection, error) {
	switch options.OracleMajor {
	case 11, 12, 18, 19, 21, 23:
		return sessionAuthenticationProjection(options.OracleMajor), nil
	default:
		return datasetSelection{}, ErrUnsupportedVersion
	}
}

func sessionAuthenticationProjection(major int) datasetSelection {
	return datasetSelection{
		sql: `SELECT SYS_CONTEXT('USERENV','SESSION_USER') AS SESSION_USER,
       SYS_CONTEXT('USERENV','AUTHENTICATED_IDENTITY') AS AUTHENTICATED_IDENTITY,
       SYS_CONTEXT('USERENV','AUTHENTICATION_METHOD') AS AUTHENTICATION_METHOD,
       SYS_CONTEXT('USERENV','CURRENT_SCHEMA') AS CURRENT_SCHEMA,
       SYS_CONTEXT('USERENV','PROXY_USER') AS PROXY_USER,
       SYS_CONTEXT('USERENV','ISDBA') AS ISDBA
FROM SYS.DUAL`,
		schema: []rowset.Column{
			{Name: "SESSION_USER", Kind: rowset.Text},
			{Name: "AUTHENTICATED_IDENTITY", Kind: rowset.Text},
			{Name: "AUTHENTICATION_METHOD", Kind: rowset.Text},
			{Name: "CURRENT_SCHEMA", Kind: rowset.Text},
			{Name: "PROXY_USER", Kind: rowset.Text},
			{Name: "ISDBA", Kind: rowset.Text},
		},
		provenance: DatasetProvenance{Source: "SYS_CONTEXT(USERENV)", OracleMajor: major, Scope: "executing_session_authentication_and_schema"},
	}
}

// DecodeSessionAuthentication validates the complete scalar shape and preserves
// an empty result separately from one row with SQL NULL values.
func DecodeSessionAuthentication(result session.Result, options SessionAuthenticationOptions) (SessionAuthenticationResult, error) {
	p, err := sessionAuthenticationPlan(options)
	if err != nil {
		return SessionAuthenticationResult{}, err
	}
	return decodeSessionAuthentication(result, p)
}

// DecodeSessionAuthenticationWithVersion validates the complete scalar shape
// using the observed numeric release.
func DecodeSessionAuthenticationWithVersion(result session.Result, oracleVersion string) (SessionAuthenticationResult, error) {
	p, err := sessionAuthenticationVersionPlan(oracleVersion)
	if err != nil {
		return SessionAuthenticationResult{}, err
	}
	return decodeSessionAuthentication(result, p)
}

func decodeSessionAuthentication(result session.Result, p datasetSelection) (SessionAuthenticationResult, error) {
	index, err := datasetColumns(result, p)
	if err != nil {
		return SessionAuthenticationResult{}, err
	}
	if len(result.Rows) > 1 {
		return SessionAuthenticationResult{}, ErrInvalidEvidence
	}
	rows := make([]SessionAuthenticationRow, len(result.Rows))
	for i, row := range result.Rows {
		rows[i] = SessionAuthenticationRow{
			SessionUser:           row[index["SESSION_USER"]],
			AuthenticatedIdentity: row[index["AUTHENTICATED_IDENTITY"]],
			AuthenticationMethod:  row[index["AUTHENTICATION_METHOD"]],
			CurrentSchema:         row[index["CURRENT_SCHEMA"]],
			ProxyUser:             row[index["PROXY_USER"]],
			IsDBA:                 row[index["ISDBA"]],
		}
	}
	return SessionAuthenticationResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadSessionAuthentication reads once through the supplied admitted reader.
// Query, decode and post-query cancellation failures publish no prefix.
func ReadSessionAuthentication(ctx context.Context, reader Reader, request SessionAuthenticationRequest) (SessionAuthenticationResult, error) {
	p, err := sessionAuthenticationPlan(request.Options)
	if err != nil {
		return SessionAuthenticationResult{}, err
	}
	return readSessionAuthentication(ctx, reader, p, request.Reference)
}

// ReadSessionAuthenticationWithVersion reads through the admitted reader using
// the observed numeric release and caller-owned SQL reference.
func ReadSessionAuthenticationWithVersion(ctx context.Context, reader Reader, oracleVersion string, ref reference.Reference) (SessionAuthenticationResult, error) {
	p, err := sessionAuthenticationVersionPlan(oracleVersion)
	if err != nil {
		return SessionAuthenticationResult{}, err
	}
	return readSessionAuthentication(ctx, reader, p, ref)
}

func readSessionAuthentication(ctx context.Context, reader Reader, p datasetSelection, ref reference.Reference) (SessionAuthenticationResult, error) {
	if !validDatasetReader(reader) || ref.Validate() != nil {
		return SessionAuthenticationResult{}, ErrInvalidRequest
	}
	if err := datasetReadError(ctx, p, nil); err != nil {
		return SessionAuthenticationResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: ref})
	if err = datasetReadError(ctx, p, err); err != nil {
		return SessionAuthenticationResult{}, err
	}
	facts, err := decodeSessionAuthentication(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return SessionAuthenticationResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// SessionAuthenticationRows returns the actual caller-native cursor. The
// caller owns iteration, Err, Close, cancellation and stream budgets.
func SessionAuthenticationRows(ctx context.Context, q rowset.Queryer, options SessionAuthenticationOptions) (*sql.Rows, error) {
	p, err := sessionAuthenticationPlan(options)
	if err != nil {
		return nil, err
	}
	return sessionAuthenticationRows(ctx, q, p)
}

// SessionAuthenticationRowsWithVersion returns the caller-native cursor using
// the observed numeric release. The caller owns iteration and close.
func SessionAuthenticationRowsWithVersion(ctx context.Context, q rowset.Queryer, oracleVersion string) (*sql.Rows, error) {
	p, err := sessionAuthenticationVersionPlan(oracleVersion)
	if err != nil {
		return nil, err
	}
	return sessionAuthenticationRows(ctx, q, p)
}

func sessionAuthenticationRows(ctx context.Context, q rowset.Queryer, p datasetSelection) (*sql.Rows, error) {
	r, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return r, nil
}

// SessionAuthenticationJSON owns a separate cursor and publishes bounded JSON
// only after complete iteration, validation and successful close.
func SessionAuthenticationJSON(ctx context.Context, q rowset.Queryer, options SessionAuthenticationOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := sessionAuthenticationPlan(options)
	if err != nil {
		return nil, err
	}
	return sessionAuthenticationJSON(ctx, q, p, limits)
}

// SessionAuthenticationJSONWithVersion consumes a separate bounded cursor
// using the observed numeric release.
func SessionAuthenticationJSONWithVersion(ctx context.Context, q rowset.Queryer, oracleVersion string, limits rowset.Limits) (json.RawMessage, error) {
	p, err := sessionAuthenticationVersionPlan(oracleVersion)
	if err != nil {
		return nil, err
	}
	return sessionAuthenticationJSON(ctx, q, p, limits)
}

func sessionAuthenticationJSON(ctx context.Context, q rowset.Queryer, p datasetSelection, limits rowset.Limits) (json.RawMessage, error) {
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error {
		_, err := decodeSessionAuthentication(r, p)
		return err
	})
}
