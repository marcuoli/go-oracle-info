package users

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ProfileLimitsOptions selects exactly one visible username or profile in the
// admitted container. A username selects that account's assigned profile.
type ProfileLimitsOptions struct {
	OracleVersion string
	Username      string
	Profile       string
}

// ProfileLimitsRequest supplies caller-owned bounds and a statement reference.
type ProfileLimitsRequest struct {
	Options   ProfileLimitsOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// ProfileLimit preserves the raw resource and limit, including DEFAULT,
// UNLIMITED, and SQL NULL. It does not resolve inheritance or actual enforcement.
type ProfileLimit struct {
	Username     session.Value
	Profile      session.Value
	ResourceType session.Value
	ResourceName session.Value
	Limit        session.Value
}

func profileLimitsPlan(options ProfileLimitsOptions) (selection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return selection{}, ErrUnsupportedVersion
	}
	if (options.Username == "") == (options.Profile == "") {
		return selection{}, ErrInvalidRequest
	}
	key := options.Profile
	where := "p.PROFILE"
	source := "DBA_PROFILES"
	scopeName := "connected_container_exact_profile"
	username := "CAST(NULL AS VARCHAR2(128))"
	var join string
	plan := selection{nameColumn: "PROFILE"}
	if options.Username != "" {
		key, where = options.Username, "u.USERNAME"
		source = "DBA_USERS/DBA_PROFILES"
		scopeName = "connected_container_assigned_profile"
		username = "u.USERNAME"
		join = " JOIN DBA_USERS u ON NLSSORT(u.PROFILE, 'NLS_SORT=BINARY') = NLSSORT(p.PROFILE, 'NLS_SORT=BINARY')"
		plan.nameColumn = "USERNAME"
	}
	if !validDictionaryName(key) {
		return selection{}, ErrInvalidRequest
	}
	plan.sql = "SELECT " + username + " AS USERNAME, p.PROFILE AS PROFILE, p.RESOURCE_TYPE AS RESOURCE_TYPE, " +
		"p.RESOURCE_NAME AS RESOURCE_NAME, p.LIMIT AS RESOURCE_LIMIT FROM DBA_PROFILES p" + join +
		" WHERE NLSSORT(" + where + ", 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY')" +
		" ORDER BY p.RESOURCE_TYPE, p.RESOURCE_NAME"
	plan.args = []any{key}
	plan.schema = []rowset.Column{{Name: "USERNAME", Kind: rowset.Text}, {Name: "PROFILE", Kind: rowset.Text},
		{Name: "RESOURCE_TYPE", Kind: rowset.Text}, {Name: "RESOURCE_NAME", Kind: rowset.Text}, {Name: "RESOURCE_LIMIT", Kind: rowset.Text}}
	plan.provenance = Provenance{Source: source, OracleMajor: major, Scope: scopeName, Names: []string{key}}
	return plan, nil
}

// ProfileLimitsStatement returns the bound exact-account or exact-profile read.
func ProfileLimitsStatement(options ProfileLimitsOptions) (string, []any, error) {
	p, err := profileLimitsPlan(options)
	return p.sql, p.args, err
}

// DecodeProfileLimits decodes a complete shape without assuming transport success.
func DecodeProfileLimits(result session.Result, options ProfileLimitsOptions) ([]ProfileLimit, error) {
	p, err := profileLimitsPlan(options)
	if err != nil {
		return nil, err
	}
	return decodeProfileLimits(result, p)
}

func decodeProfileLimits(result session.Result, plan selection) ([]ProfileLimit, error) {
	i, err := columns(result, plan)
	if err != nil {
		return nil, err
	}
	rows := make([]ProfileLimit, 0, len(result.Rows))
	var profile session.Value
	for _, row := range result.Rows {
		fact := ProfileLimit{row[i["USERNAME"]], row[i["PROFILE"]], row[i["RESOURCE_TYPE"]], row[i["RESOURCE_NAME"]], row[i["RESOURCE_LIMIT"]]}
		if (plan.nameColumn == "PROFILE" && !fact.Username.Null) || fact.Profile.Null || fact.Profile.Text == "" ||
			fact.ResourceType.Null || fact.ResourceType.Text == "" || fact.ResourceName.Null || fact.ResourceName.Text == "" ||
			(len(rows) > 0 && profile != fact.Profile) {
			return nil, ErrInvalidEvidence
		}
		profile = fact.Profile
		rows = append(rows, fact)
	}
	return rows, nil
}

// ReadProfileLimits collects the exact visible profile rows under the supplied bound.
func ReadProfileLimits(ctx context.Context, reader Reader, request ProfileLimitsRequest) ([]ProfileLimit, error) {
	p, err := profileLimitsPlan(request.Options)
	if err != nil {
		return nil, err
	}
	raw, err := query(ctx, reader, Request{Reference: request.Reference, Limits: request.Limits}, p)
	if err != nil {
		return nil, err
	}
	rows, err := decodeProfileLimits(raw, p)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return nil, &Error{Operation: "profile limits", cause: err}
	}
	return rows, nil
}

// ProfileLimitsRows returns the actual caller-owned cursor.
func ProfileLimitsRows(ctx context.Context, q rowset.Queryer, options ProfileLimitsOptions) (*sql.Rows, error) {
	p, err := profileLimitsPlan(options)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// ProfileLimitsJSON consumes and validates bounded, scoped profile evidence.
func ProfileLimitsJSON(ctx context.Context, q rowset.Queryer, options ProfileLimitsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := profileLimitsPlan(options)
	if err != nil {
		return nil, err
	}
	return readValidatedJSON(ctx, q, p, limits, func(raw session.Result) error {
		_, err := decodeProfileLimits(raw, p)
		return err
	})
}
