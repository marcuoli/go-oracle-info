package grants

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// RoleIdentitiesOptions selects roles visible in the caller's connected dictionary.
// Names contains exact role names. An empty list selects all visible roles.
type RoleIdentitiesOptions struct {
	OracleRelease string
	Names         []string
}

// RoleIdentitiesRequest supplies an admitted scope, reference and read limits.
type RoleIdentitiesRequest struct {
	Options   RoleIdentitiesOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// RoleIdentitiesProvenance records the source and the selected dictionary scope.
// Complete describes transport completion within that scope.
type RoleIdentitiesProvenance struct {
	Provenance
	OracleRelease string `json:"oracle_release"`
	Complete      bool   `json:"complete"`
}

// RoleIdentity preserves the role name and raw Oracle flags. OracleMaintained
// is Y, N or SQL NULL. Common is YES, NO or SQL NULL and belongs to the role.
type RoleIdentity struct {
	Role             session.Value
	OracleMaintained session.Value
	Common           session.Value
}

// RoleIdentitiesResult contains the visible roles in dictionary result order.
type RoleIdentitiesResult struct {
	Provenance RoleIdentitiesProvenance
	Records    []RoleIdentity
}

func roleIdentitiesPlan(options RoleIdentitiesOptions) (selection, error) {
	base, err := catalogRoleProvenance(options.OracleRelease)
	if err != nil {
		return selection{}, err
	}
	if err := validate(Options{OracleMajor: base.OracleMajor, Names: options.Names}); err != nil {
		return selection{}, err
	}
	const sql = "SELECT r.ROLE AS ROLE, r.ORACLE_MAINTAINED AS ORACLE_MAINTAINED, r.COMMON AS COMMON FROM SYS.DBA_ROLES r"
	query, args := scopeFilter(sql, nil, "r.ROLE", options.Names)
	return selection{
		sql:        query + " ORDER BY NLSSORT(r.ROLE, 'NLS_SORT=BINARY')",
		args:       args,
		nameColumn: "ROLE",
		schema: []rowset.Column{
			{Name: "ROLE", Kind: rowset.Text},
			{Name: "ORACLE_MAINTAINED", Kind: rowset.Text},
			{Name: "COMMON", Kind: rowset.Text},
		},
		provenance: Provenance{
			Source: "SYS.DBA_ROLES", OracleMajor: base.OracleMajor,
			Scope: base.Scope, Names: slices.Clone(options.Names),
		},
	}, nil
}

// RoleIdentitiesStatement returns the selected role identity projection and binds.
func RoleIdentitiesStatement(options RoleIdentitiesOptions) (string, []any, error) {
	p, err := roleIdentitiesPlan(options)
	return p.sql, p.args, err
}

// DecodeRoleIdentities validates all rows without marking transport complete.
func DecodeRoleIdentities(result session.Result, options RoleIdentitiesOptions) (RoleIdentitiesResult, error) {
	p, err := roleIdentitiesPlan(options)
	if err != nil {
		return RoleIdentitiesResult{}, err
	}
	return decodeRoleIdentities(result, p, options.OracleRelease)
}

func decodeRoleIdentities(result session.Result, p selection, version string) (RoleIdentitiesResult, error) {
	index, err := columns(result, p)
	if err != nil {
		return RoleIdentitiesResult{}, &Error{Operation: "decode", cause: err}
	}
	records := make([]RoleIdentity, len(result.Rows))
	for i, row := range result.Rows {
		role, maintained, common := row[index["ROLE"]], row[index["ORACLE_MAINTAINED"]], row[index["COMMON"]]
		if role.Null || role.Text == "" ||
			(!maintained.Null && maintained.Text != "Y" && maintained.Text != "N") ||
			(!common.Null && common.Text != "YES" && common.Text != "NO") {
			return RoleIdentitiesResult{}, &Error{Operation: "decode", cause: ErrInvalidEvidence}
		}
		records[i] = RoleIdentity{Role: role, OracleMaintained: maintained, Common: common}
	}
	return RoleIdentitiesResult{
		Provenance: RoleIdentitiesProvenance{Provenance: p.provenance, OracleRelease: version},
		Records:    records,
	}, nil
}

// ReadRoleIdentities reads and validates the connected dictionary selection.
func ReadRoleIdentities(ctx context.Context, reader Reader, request RoleIdentitiesRequest) (RoleIdentitiesResult, error) {
	p, err := roleIdentitiesPlan(request.Options)
	if err != nil {
		return RoleIdentitiesResult{}, err
	}
	result, err := query(ctx, reader, Request{Reference: request.Reference, Limits: request.Limits}, p)
	if err != nil {
		return RoleIdentitiesResult{}, err
	}
	facts, err := decodeRoleIdentities(result, p, request.Options.OracleRelease)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return RoleIdentitiesResult{}, &Error{Operation: "read", cause: err}
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// RoleIdentitiesRows transfers the driver's cursor. The caller owns iteration,
// limits, terminal error checks and close.
func RoleIdentitiesRows(ctx context.Context, q rowset.Queryer, options RoleIdentitiesOptions) (*sql.Rows, error) {
	p, err := roleIdentitiesPlan(options)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// RoleIdentitiesJSON returns JSON after complete validation and cursor close.
func RoleIdentitiesJSON(ctx context.Context, q rowset.Queryer, options RoleIdentitiesOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := roleIdentitiesPlan(options)
	if err != nil {
		return nil, err
	}
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, p.sql, p.args...), p.schema, limits, rowset.EnvelopeOptions{
		Provenance: RoleIdentitiesProvenance{Provenance: p.provenance, OracleRelease: options.OracleRelease, Complete: true},
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(result session.Result) error {
			_, err := decodeRoleIdentities(result, p, options.OracleRelease)
			return err
		}),
	})
	return payload, projection.WrapColumnEnvelopeError(err, func(operation string, cause error) error {
		return &Error{Operation: operation, cause: cause}
	})
}
