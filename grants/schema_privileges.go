package grants

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// SchemaPrivilegesOptions requires at least one exact grantee or schema.
// A nonempty list restricts that dimension. PUBLIC is an ordinary exact bind.
type SchemaPrivilegesOptions struct {
	OracleVersion     string
	Grantees, Schemas []string
}

// SchemaPrivilegesRequest uses an already admitted dictionary reader.
type SchemaPrivilegesRequest struct {
	Options   SchemaPrivilegesOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// SchemaPrivilege preserves the dictionary grant. It does not imply a grantor,
// expand role membership or classify the grantee.
type SchemaPrivilege struct {
	Grantee, Privilege, Schema     session.Value
	AdminOption, Common, Inherited session.Value
}

// SchemaPrivilegesProvenance distinguishes a decoded rowset from a completed read.
type SchemaPrivilegesProvenance struct {
	Provenance
	OracleVersion string `json:"oracle_version"`
	Complete      bool   `json:"complete"`
}

// SchemaPrivilegesResult preserves every direct grant in dictionary order.
type SchemaPrivilegesResult struct {
	Provenance SchemaPrivilegesProvenance
	Records    []SchemaPrivilege
}

func schemaPrivilegesPlan(o SchemaPrivilegesOptions) (selection, error) {
	v, ok := oracleversion.Parse(o.OracleVersion)
	if !ok {
		return selection{}, ErrInvalidRequest
	}
	// The current reference explicitly dates this projection to 26ai.
	// Numeric major 23 alone cannot establish this dictionary shape.
	if v[0] != 23 || v[1] != 26 {
		return selection{}, ErrUnsupportedVersion
	}
	if len(o.Grantees)+len(o.Schemas) == 0 {
		return selection{}, ErrInvalidRequest
	}
	if err := validate(Options{OracleMajor: 23, Names: o.Grantees, Owners: o.Schemas}); err != nil {
		return selection{}, err
	}
	const base = `SELECT p.GRANTEE AS GRANTEE, p.PRIVILEGE AS PRIVILEGE, p."SCHEMA" AS "SCHEMA",
       p.ADMIN_OPTION AS ADMIN_OPTION, p.COMMON AS COMMON, p.INHERITED AS INHERITED
  FROM SYS.DBA_SCHEMA_PRIVS p`
	sql, args := scopeFilter(base, nil, "p.GRANTEE", o.Grantees)
	sql, args = scopeFilter(sql, args, `p."SCHEMA"`, o.Schemas)
	sql += ` ORDER BY NLSSORT(p.GRANTEE, 'NLS_SORT=BINARY'), NLSSORT(p."SCHEMA", 'NLS_SORT=BINARY'), p.PRIVILEGE, p.ADMIN_OPTION, p.COMMON, p.INHERITED`
	return selection{sql: sql, args: args, ownerColumn: "SCHEMA", nameColumn: "GRANTEE",
		schema:     []rowset.Column{{Name: "GRANTEE", Kind: rowset.Text}, {Name: "PRIVILEGE", Kind: rowset.Text}, {Name: "SCHEMA", Kind: rowset.Text}, {Name: "ADMIN_OPTION", Kind: rowset.Text}, {Name: "COMMON", Kind: rowset.Text}, {Name: "INHERITED", Kind: rowset.Text}},
		provenance: Provenance{Source: "SYS.DBA_SCHEMA_PRIVS", OracleMajor: 23, Scope: "connected_container_schema_privileges", Names: slices.Clone(o.Grantees), Owners: slices.Clone(o.Schemas)}}, nil
}

// SchemaPrivilegesStatement returns the exact projection and positional binds.
func SchemaPrivilegesStatement(o SchemaPrivilegesOptions) (string, []any, error) {
	p, err := schemaPrivilegesPlan(o)
	return p.sql, p.args, err
}

// DecodeSchemaPrivileges verifies a buffered result without certifying completion.
func DecodeSchemaPrivileges(result session.Result, o SchemaPrivilegesOptions) (SchemaPrivilegesResult, error) {
	p, err := schemaPrivilegesPlan(o)
	if err != nil {
		return SchemaPrivilegesResult{}, err
	}
	return decodeSchemaPrivileges(result, p, o.OracleVersion)
}

func decodeSchemaPrivileges(result session.Result, p selection, version string) (SchemaPrivilegesResult, error) {
	index, err := columns(result, p)
	if err != nil {
		return SchemaPrivilegesResult{}, err
	}
	records := make([]SchemaPrivilege, len(result.Rows))
	for i, row := range result.Rows {
		r := SchemaPrivilege{Grantee: row[index["GRANTEE"]], Privilege: row[index["PRIVILEGE"]], Schema: row[index["SCHEMA"]], AdminOption: row[index["ADMIN_OPTION"]], Common: row[index["COMMON"]], Inherited: row[index["INHERITED"]]}
		if r.Grantee.Null || r.Grantee.Text == "" || r.Privilege.Null || r.Privilege.Text == "" || r.Schema.Null || r.Schema.Text == "" {
			return SchemaPrivilegesResult{}, ErrInvalidEvidence
		}
		for _, v := range []session.Value{r.AdminOption, r.Common, r.Inherited} {
			if !v.Null && v.Text != "YES" && v.Text != "NO" {
				return SchemaPrivilegesResult{}, ErrInvalidEvidence
			}
		}
		records[i] = r
	}
	return SchemaPrivilegesResult{Provenance: SchemaPrivilegesProvenance{Provenance: p.provenance, OracleVersion: version}, Records: records}, nil
}

// ReadSchemaPrivileges returns a complete bounded observation, including empty.
func ReadSchemaPrivileges(ctx context.Context, reader Reader, request SchemaPrivilegesRequest) (SchemaPrivilegesResult, error) {
	p, err := schemaPrivilegesPlan(request.Options)
	if err != nil {
		return SchemaPrivilegesResult{}, err
	}
	result, err := query(ctx, reader, Request{Reference: request.Reference, Limits: request.Limits}, p)
	if err != nil {
		return SchemaPrivilegesResult{}, err
	}
	facts, err := decodeSchemaPrivileges(result, p, request.Options.OracleVersion)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return SchemaPrivilegesResult{}, &Error{Operation: "read", cause: err}
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// SchemaPrivilegesRows transfers the actual cursor, iteration and close to the caller.
func SchemaPrivilegesRows(ctx context.Context, q rowset.Queryer, o SchemaPrivilegesOptions) (*sql.Rows, error) {
	p, err := schemaPrivilegesPlan(o)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// SchemaPrivilegesJSON publishes only a fully validated, closed result.
func SchemaPrivilegesJSON(ctx context.Context, q rowset.Queryer, o SchemaPrivilegesOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := schemaPrivilegesPlan(o)
	if err != nil {
		return nil, err
	}
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, p.sql, p.args...), p.schema, limits, rowset.EnvelopeOptions{
		Provenance: SchemaPrivilegesProvenance{Provenance: p.provenance, OracleVersion: o.OracleVersion, Complete: true},
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(result session.Result) error {
			_, err := decodeSchemaPrivileges(result, p, o.OracleVersion)
			return err
		}),
	})
	return payload, projection.WrapColumnEnvelopeError(err, func(operation string, cause error) error { return &Error{Operation: operation, cause: cause} })
}
