package grants

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strings"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// AutonomousPrincipalClass describes one participant in an admitted Autonomous
// Database dictionary observation.
type AutonomousPrincipalClass string

const (
	AutonomousPrincipalUnknown     AutonomousPrincipalClass = "unknown"
	AutonomousPrincipalApplication AutonomousPrincipalClass = "application"
	AutonomousPrincipalPlatform    AutonomousPrincipalClass = "platform"
	AutonomousPrincipalPublic      AutonomousPrincipalClass = "public"
)

var autonomousPlatformPrincipals = [...]struct {
	kind string
	name string
}{
	{"USER", "ADB_APP_STORE"},
	{"USER", "ADBSNMP"},
	{"USER", "ADMIN"},
	{"USER", "DATA_ACCESS_COMMON"},
	{"USER", "DCAT_ADMIN"},
	{"USER", "DS$ADMIN"},
	{"USER", "GGADMIN"},
	{"USER", "RMAN$CATALOG"},
	{"ROLE", "DS$ASSESSMENT_ROLE"},
}

// ClassifyAutonomousPrincipal classifies an exact name and kind within a
// caller-admitted Autonomous Database scope. Raw dictionary flags
// remain the caller's evidence and must describe the same principal. The
// function does not admit a database or infer how a grant was made.
func ClassifyAutonomousPrincipal(kind string, name, oracleMaintained session.Value) AutonomousPrincipalClass {
	if name.Null || name.Text == "" {
		return AutonomousPrincipalUnknown
	}
	if kind == "PUBLIC" && name.Text == "PUBLIC" {
		return AutonomousPrincipalPublic
	}
	if kind != "USER" && kind != "ROLE" || name.Text == "PUBLIC" {
		return AutonomousPrincipalUnknown
	}
	for _, principal := range autonomousPlatformPrincipals {
		if kind == principal.kind && name.Text == principal.name {
			return AutonomousPrincipalPlatform
		}
	}
	if !oracleMaintained.Null {
		switch oracleMaintained.Text {
		case "Y":
			return AutonomousPrincipalPlatform
		case "N":
			return AutonomousPrincipalApplication
		}
	}
	return AutonomousPrincipalUnknown
}

// RetainAutonomousGrant selects rows involving an application or unresolved
// participant. A named grant is classified by recorded grantor and grantee.
// A PUBLIC grant is classified by owner and recorded grantor.
func RetainAutonomousGrant(owner, grantor, grantee AutonomousPrincipalClass) bool {
	if grantee == AutonomousPrincipalPublic {
		return owner != AutonomousPrincipalPlatform || grantor != AutonomousPrincipalPlatform
	}
	return grantor != AutonomousPrincipalPlatform || grantee != AutonomousPrincipalPlatform
}

// AutonomousGrantOptions explicitly selects candidates from an independently
// admitted Autonomous Database PDB. Supply the observed five-part
// release. The two legacy PUBLIC-only switches are incompatible with this
// selection. Names and Owners retain their exact matching semantics.
type AutonomousGrantOptions struct {
	ClassifiedOptions
}

// AutonomousGrantRequest supplies scope, caller reference, and result limits.
type AutonomousGrantRequest struct {
	Options   AutonomousGrantOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// AutonomousGrantPrincipals retains source flags alongside the derived
// classifications. A NULL flag is not substituted with a provider override.
type AutonomousGrantPrincipals struct {
	OwnerOracleMaintained   session.Value
	GrantorOracleMaintained session.Value
	GranteeOracleMaintained session.Value
	OwnerClass              AutonomousPrincipalClass
	GrantorClass            AutonomousPrincipalClass
	GranteeClass            AutonomousPrincipalClass
}

// ErrAutonomousGrantScopeUnavailable rejects unsupported Autonomous release
// choices before any dictionary access.
var ErrAutonomousGrantScopeUnavailable = errors.New("Autonomous grant selection requires a supported Autonomous Database release")

const autonomousGrantScope = "connected_container_dba_autonomous_grant_candidates"

const autonomousGranteeJoin = `
 LEFT JOIN (
    SELECT USERNAME AS PRINCIPAL_NAME, 'USER' AS GRANTEE_KIND, ORACLE_MAINTAINED
    FROM SYS.DBA_USERS
    UNION ALL
    SELECT ROLE AS PRINCIPAL_NAME, 'ROLE' AS GRANTEE_KIND, ORACLE_MAINTAINED
    FROM SYS.DBA_ROLES
 ) p ON NLSSORT(p.PRINCIPAL_NAME, 'NLS_SORT=BINARY') = NLSSORT(t.GRANTEE, 'NLS_SORT=BINARY')
       AND ` + notPublicGrantee + `
 LEFT JOIN SYS.DBA_USERS o ON NLSSORT(o.USERNAME, 'NLS_SORT=BINARY') = NLSSORT(t.OWNER, 'NLS_SORT=BINARY')
 LEFT JOIN SYS.DBA_USERS g ON NLSSORT(g.USERNAME, 'NLS_SORT=BINARY') = NLSSORT(t.GRANTOR, 'NLS_SORT=BINARY')`

func autonomousGrantRelease(options AutonomousGrantOptions) (grantRelease, error) {
	if options.ApplicationPublicOnly || options.ApplicationPublicOwnerOrGrantor || options.OracleRelease == "" {
		return grantRelease{}, ErrInvalidRequest
	}
	if options.OracleMajor != 19 && options.OracleMajor != 23 {
		return grantRelease{}, ErrAutonomousGrantScopeUnavailable
	}
	return classifiedRelease(options.ClassifiedOptions)
}

func grantBinaryText(expression string) string {
	return "NLSSORT(" + expression + ", 'NLS_SORT=BINARY')"
}

// CASE maps otherwise unknown SQL predicates to 0 so a missing catalog row
// stays eligible. The exact provider kind/name rules are shared with Go replay.
func autonomousPlatformSQL(name, kind, flag string) string {
	terms := []string{grantBinaryText(flag) + " = " + grantBinaryText("'Y'")}
	for _, principal := range autonomousPlatformPrincipals {
		terms = append(terms, "("+kind+" = '"+principal.kind+"' AND "+
			grantBinaryText(name)+" = "+grantBinaryText("'"+principal.name+"'")+")")
	}
	return "CASE WHEN " + grantBinaryText(name) + " <> " + grantBinaryText("'PUBLIC'") + " AND " + kind + " IN ('USER', 'ROLE') AND (" +
		strings.Join(terms, " OR ") + ") THEN 1 ELSE 0 END"
}

func selectAutonomousGrantCandidates(options AutonomousGrantOptions, source, table, order string, fields []grantColumn) selection {
	public := grantBinaryText("t.GRANTEE") + " = " + grantBinaryText("'PUBLIC'")
	for i := range fields {
		if fields[i].alias == "GRANTEE_KIND" {
			fields[i].expression = "CASE WHEN " + public + " THEN 'PUBLIC' ELSE NVL(p.GRANTEE_KIND, 'UNKNOWN') END"
		}
	}
	fields = append(fields,
		grantColumn{"o.ORACLE_MAINTAINED", "OWNER_ORACLE_MAINTAINED"},
		grantColumn{"g.ORACLE_MAINTAINED", "GRANTOR_ORACLE_MAINTAINED"},
		grantColumn{"p.ORACLE_MAINTAINED", "GRANTEE_ORACLE_MAINTAINED"},
	)
	expressions := make([]string, len(fields))
	schema := make([]rowset.Column, len(fields))
	for i, field := range fields {
		expressions[i] = field.expression + " AS " + field.alias
		schema[i] = rowset.Column{Name: field.alias, Kind: rowset.Text}
	}
	grantor := autonomousPlatformSQL("t.GRANTOR", "'USER'", "g.ORACLE_MAINTAINED")
	grantee := autonomousPlatformSQL("t.GRANTEE", "p.GRANTEE_KIND", "p.ORACLE_MAINTAINED")
	includePublic := slices.Contains(options.Names, "PUBLIC")
	otherParticipant := grantee
	predicate := notPublicGrantee + " AND "
	if includePublic {
		owner := autonomousPlatformSQL("t.OWNER", "'USER'", "o.ORACLE_MAINTAINED")
		otherParticipant = "CASE WHEN " + public + " THEN " + owner + " ELSE " + grantee + " END"
		predicate = ""
	}
	statement := "SELECT " + strings.Join(expressions, ", ") + " FROM SYS." + table + " t" + autonomousGranteeJoin +
		" WHERE " + predicate + "(" + grantor + " = 0 OR " + otherParticipant + " = 0)"
	statement, args := scopeFilter(statement, nil, "t.OWNER", options.Owners)
	statement, args = scopeFilter(statement, args, "t.GRANTEE", options.Names)
	return selection{
		ownerColumn:       "OWNER",
		nameColumn:        "GRANTEE",
		classifiedGrantee: true,
		publicGrantee:     includePublic,
		autonomousGrants:  true,
		sql:               statement + " ORDER BY " + order,
		args:              args,
		schema:            schema,
		provenance: Provenance{
			Source:      source,
			OracleMajor: options.OracleMajor,
			Scope:       autonomousGrantScope,
			Names:       append([]string(nil), options.Names...),
			Owners:      append([]string(nil), options.Owners...),
		},
	}
}

func autonomousGrantPrincipals(row []session.Value, index map[string]int) AutonomousGrantPrincipals {
	owner := row[index["OWNER_ORACLE_MAINTAINED"]]
	grantor := row[index["GRANTOR_ORACLE_MAINTAINED"]]
	grantee := row[index["GRANTEE_ORACLE_MAINTAINED"]]
	return AutonomousGrantPrincipals{
		OwnerOracleMaintained:   owner,
		GrantorOracleMaintained: grantor,
		GranteeOracleMaintained: grantee,
		OwnerClass:              ClassifyAutonomousPrincipal("USER", row[index["OWNER"]], owner),
		GrantorClass:            ClassifyAutonomousPrincipal("USER", row[index["GRANTOR"]], grantor),
		GranteeClass:            ClassifyAutonomousPrincipal(row[index["GRANTEE_KIND"]].Text, row[index["GRANTEE"]], grantee),
	}
}

func validAutonomousGrantCandidate(row []session.Value, index map[string]int) bool {
	kind := row[index["GRANTEE_KIND"]].Text
	p := autonomousGrantPrincipals(row, index)
	if (kind == "PUBLIC" || kind == "UNKNOWN") && !p.GranteeOracleMaintained.Null {
		return false
	}
	return RetainAutonomousGrant(p.OwnerClass, p.GrantorClass, p.GranteeClass)
}

// AutonomousObjectPrivilegeGrant retains a direct grant and its participant evidence.
type AutonomousObjectPrivilegeGrant struct {
	ObjectPrivilegeGrant
	Principals AutonomousGrantPrincipals
}

// AutonomousObjectPrivilegeGrantsResult holds the candidate rows in source order.
type AutonomousObjectPrivilegeGrantsResult struct {
	Provenance Provenance
	Records    []AutonomousObjectPrivilegeGrant
}

func autonomousObjectPrivilegeGrantsPlan(options AutonomousGrantOptions) (selection, error) {
	release, err := autonomousGrantRelease(options)
	if err != nil {
		return selection{}, err
	}
	return selectAutonomousGrantCandidates(options, objectGrantSource, "DBA_TAB_PRIVS",
		objectGrantOrder, objectGrantColumns(options.OracleMajor, release)), nil
}

// AutonomousObjectPrivilegeGrantsStatement selects bound, connected-PDB grant candidates.
func AutonomousObjectPrivilegeGrantsStatement(options AutonomousGrantOptions) (string, []any, error) {
	plan, err := autonomousObjectPrivilegeGrantsPlan(options)
	return plan.sql, plan.args, err
}

// DecodeAutonomousObjectPrivilegeGrants validates the full selection before returning candidate rows.
func DecodeAutonomousObjectPrivilegeGrants(result session.Result, options AutonomousGrantOptions) (AutonomousObjectPrivilegeGrantsResult, error) {
	plan, err := autonomousObjectPrivilegeGrantsPlan(options)
	if err != nil {
		return AutonomousObjectPrivilegeGrantsResult{}, err
	}
	return decodeAutonomousObjectPrivilegeGrants(result, plan)
}

func decodeAutonomousObjectPrivilegeGrants(result session.Result, plan selection) (AutonomousObjectPrivilegeGrantsResult, error) {
	index, err := columns(result, plan)
	if err != nil {
		return AutonomousObjectPrivilegeGrantsResult{}, &Error{Operation: "decode", cause: err}
	}
	records := make([]AutonomousObjectPrivilegeGrant, len(result.Rows))
	for i, row := range result.Rows {
		records[i] = AutonomousObjectPrivilegeGrant{
			ObjectPrivilegeGrant: decodeObjectPrivilegeGrant(row, index),
			Principals:           autonomousGrantPrincipals(row, index),
		}
	}
	return AutonomousObjectPrivilegeGrantsResult{Provenance: plan.provenance, Records: records}, nil
}

// ReadAutonomousObjectPrivilegeGrants uses the caller's admitted reader and returns a complete bounded result.
func ReadAutonomousObjectPrivilegeGrants(ctx context.Context, reader Reader, request AutonomousGrantRequest) (AutonomousObjectPrivilegeGrantsResult, error) {
	return readClassifiedGrants(ctx, reader, ClassifiedRequest{
		Options: request.Options.ClassifiedOptions, Reference: request.Reference, Limits: request.Limits,
	}, func(ClassifiedOptions) (selection, error) {
		return autonomousObjectPrivilegeGrantsPlan(request.Options)
	}, decodeAutonomousObjectPrivilegeGrants)
}

// AutonomousObjectPrivilegeGrantsRows returns the actual caller-owned native cursor.
func AutonomousObjectPrivilegeGrantsRows(ctx context.Context, q rowset.Queryer, options AutonomousGrantOptions) (*sql.Rows, error) {
	plan, err := autonomousObjectPrivilegeGrantsPlan(options)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, plan.sql, plan.args...)
}

// AutonomousObjectPrivilegeGrantsJSON returns a bounded candidate dataset with raw nullable flags.
func AutonomousObjectPrivilegeGrantsJSON(ctx context.Context, q rowset.Queryer, options AutonomousGrantOptions, limits rowset.Limits) (json.RawMessage, error) {
	plan, err := autonomousObjectPrivilegeGrantsPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, plan, limits)
}

// AutonomousColumnPrivilegeGrant retains a direct grant and its participant evidence.
type AutonomousColumnPrivilegeGrant struct {
	ColumnPrivilegeGrant
	Principals AutonomousGrantPrincipals
}

// AutonomousColumnPrivilegeGrantsResult holds the candidate rows in source order.
type AutonomousColumnPrivilegeGrantsResult struct {
	Provenance Provenance
	Records    []AutonomousColumnPrivilegeGrant
}

func autonomousColumnPrivilegeGrantsPlan(options AutonomousGrantOptions) (selection, error) {
	release, err := autonomousGrantRelease(options)
	if err != nil {
		return selection{}, err
	}
	return selectAutonomousGrantCandidates(options, columnGrantSource, "DBA_COL_PRIVS",
		columnGrantOrder, columnGrantColumns("SYS.DBA_OBJECTS", release)), nil
}

// AutonomousColumnPrivilegeGrantsStatement selects bound, connected-PDB grant candidates.
func AutonomousColumnPrivilegeGrantsStatement(options AutonomousGrantOptions) (string, []any, error) {
	plan, err := autonomousColumnPrivilegeGrantsPlan(options)
	return plan.sql, plan.args, err
}

// DecodeAutonomousColumnPrivilegeGrants validates the full selection before returning candidate rows.
func DecodeAutonomousColumnPrivilegeGrants(result session.Result, options AutonomousGrantOptions) (AutonomousColumnPrivilegeGrantsResult, error) {
	plan, err := autonomousColumnPrivilegeGrantsPlan(options)
	if err != nil {
		return AutonomousColumnPrivilegeGrantsResult{}, err
	}
	return decodeAutonomousColumnPrivilegeGrants(result, plan)
}

func decodeAutonomousColumnPrivilegeGrants(result session.Result, plan selection) (AutonomousColumnPrivilegeGrantsResult, error) {
	index, err := columns(result, plan)
	if err != nil {
		return AutonomousColumnPrivilegeGrantsResult{}, &Error{Operation: "decode", cause: err}
	}
	records := make([]AutonomousColumnPrivilegeGrant, len(result.Rows))
	for i, row := range result.Rows {
		records[i] = AutonomousColumnPrivilegeGrant{
			ColumnPrivilegeGrant: decodeColumnPrivilegeGrant(row, index),
			Principals:           autonomousGrantPrincipals(row, index),
		}
	}
	return AutonomousColumnPrivilegeGrantsResult{Provenance: plan.provenance, Records: records}, nil
}

// ReadAutonomousColumnPrivilegeGrants uses the caller's admitted reader and returns a complete bounded result.
func ReadAutonomousColumnPrivilegeGrants(ctx context.Context, reader Reader, request AutonomousGrantRequest) (AutonomousColumnPrivilegeGrantsResult, error) {
	return readClassifiedGrants(ctx, reader, ClassifiedRequest{
		Options: request.Options.ClassifiedOptions, Reference: request.Reference, Limits: request.Limits,
	}, func(ClassifiedOptions) (selection, error) {
		return autonomousColumnPrivilegeGrantsPlan(request.Options)
	}, decodeAutonomousColumnPrivilegeGrants)
}

// AutonomousColumnPrivilegeGrantsRows returns the actual caller-owned native cursor.
func AutonomousColumnPrivilegeGrantsRows(ctx context.Context, q rowset.Queryer, options AutonomousGrantOptions) (*sql.Rows, error) {
	plan, err := autonomousColumnPrivilegeGrantsPlan(options)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, plan.sql, plan.args...)
}

// AutonomousColumnPrivilegeGrantsJSON returns a bounded candidate dataset with raw nullable flags.
func AutonomousColumnPrivilegeGrantsJSON(ctx context.Context, q rowset.Queryer, options AutonomousGrantOptions, limits rowset.Limits) (json.RawMessage, error) {
	plan, err := autonomousColumnPrivilegeGrantsPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, plan, limits)
}
