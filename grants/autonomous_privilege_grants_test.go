package grants

import (
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func adbGrantOptions(names ...string) AutonomousGrantOptions {
	return AutonomousGrantOptions{ClassifiedOptions{
		Options: Options{OracleMajor: 19, Names: names}, OracleRelease: "19.33.0.1.0",
	}}
}

func TestAutonomousPrincipalClassification(t *testing.T) {
	for _, tc := range []struct {
		kind, name, flag string
		want             AutonomousPrincipalClass
	}{
		{"USER", "ADB_APP_STORE", "N", AutonomousPrincipalPlatform},
		{"USER", "ADBSNMP", "N", AutonomousPrincipalPlatform},
		{"USER", "ADMIN", "N", AutonomousPrincipalPlatform},
		{"USER", "DATA_ACCESS_COMMON", "", AutonomousPrincipalPlatform},
		{"USER", "DCAT_ADMIN", "N", AutonomousPrincipalPlatform},
		{"USER", "DS$ADMIN", "N", AutonomousPrincipalPlatform},
		{"USER", "RMAN$CATALOG", "N", AutonomousPrincipalPlatform},
		{"USER", "ADB_APP_STORE_LOCAL", "N", AutonomousPrincipalApplication},
		{"USER", "UnverifiedOracleUser", "", AutonomousPrincipalUnknown},
		{"USER", "GGADMIN", "", AutonomousPrincipalPlatform},
		{"ROLE", "DS$ASSESSMENT_ROLE", "N", AutonomousPrincipalPlatform},
		{"USER", "DS$ASSESSMENT_ROLE", "N", AutonomousPrincipalApplication},
		{"ROLE", "GGADMIN", "N", AutonomousPrincipalApplication},
		{"USER", "Admin", "N", AutonomousPrincipalApplication},
		{"ROLE", "DS$ASSESSMENT_ROLE_LOCAL", "N", AutonomousPrincipalApplication},
		{"USER", "SYS", "Y", AutonomousPrincipalPlatform},
		{"USER", "APP", "", AutonomousPrincipalUnknown},
		{"USER", "APP", "n", AutonomousPrincipalUnknown},
		{"USER", "", "Y", AutonomousPrincipalUnknown},
		{"UNKNOWN", "ADMIN", "N", AutonomousPrincipalUnknown},
		{"PUBLIC", "PUBLIC", "Y", AutonomousPrincipalPublic},
		{"ROLE", "PUBLIC", "Y", AutonomousPrincipalUnknown},
	} {
		input := session.Value{Text: tc.name, Null: tc.name == ""}
		flag := session.Value{Text: tc.flag, Null: tc.flag == ""}
		if got := ClassifyAutonomousPrincipal(tc.kind, input, flag); got != tc.want {
			t.Errorf("%s %q %q classified as %q, want %q", tc.kind, tc.name, tc.flag, got, tc.want)
		}
	}
}

func TestAutonomousGrantStatementScopes(t *testing.T) {
	for _, version := range []struct {
		major int
		full  string
	}{
		{9, "9.2.0.8.0"}, {10, "10.1.0.5.0"}, {10, "10.2.0.5.0"}, {11, "11.1.0.7.0"}, {11, "11.2.0.4.0"},
		{12, "12.1.0.2.0"}, {12, "12.2.0.1.0"}, {18, "18.4.0.0.0"}, {19, "19.33.0.1.0"},
		{21, "21.3.0.0.0"}, {23, "23.9.0.0.0"}, {23, "23.26.1.0.0"},
	} {
		for _, stmt := range []func(AutonomousGrantOptions) (string, []any, error){
			AutonomousObjectPrivilegeGrantsStatement, AutonomousColumnPrivilegeGrantsStatement,
		} {
			opts := adbGrantOptions("MixedApp", "PUBLIC")
			opts.OracleMajor, opts.OracleRelease = version.major, version.full
			opts.Owners = []string{"MixedOwner"}
			query, args, err := stmt(opts)
			if version.major != 19 && version.major != 23 {
				if !errors.Is(err, ErrAutonomousGrantScopeUnavailable) || query != "" || args != nil {
					t.Fatalf("%s unsupported output: %q, %v, %v", version.full, query, args, err)
				}
				continue
			}
			if err != nil || !reflect.DeepEqual(args, []any{"MixedOwner", "MixedApp", "PUBLIC"}) ||
				strings.Contains(query, "MixedOwner") || strings.Contains(query, "MixedApp") ||
				!strings.Contains(query, "AS GRANTEE_ORACLE_MAINTAINED") ||
				!strings.Contains(query, "LEFT JOIN SYS.DBA_USERS g") ||
				!strings.Contains(query, "NLSSORT('ADBSNMP', 'NLS_SORT=BINARY')") ||
				!strings.Contains(query, "NLSSORT('DATA_ACCESS_COMMON', 'NLS_SORT=BINARY')") ||
				!strings.Contains(query, "THEN CASE WHEN NLSSORT(t.OWNER") ||
				!strings.Contains(query, "NVL(p.GRANTEE_KIND, 'UNKNOWN')") {
				t.Fatalf("%s unexpected bound selector %q %v %v", version.full, query, args, err)
			}
		}
	}
	opts := adbGrantOptions()
	named, _, err := AutonomousObjectPrivilegeGrantsStatement(opts)
	legacy, _, legacyErr := ObjectPrivilegeGrantsStatement(opts.ClassifiedOptions)
	where, _, _ := strings.Cut(named, " WHERE ")
	if err != nil || legacyErr != nil || strings.Contains(strings.TrimPrefix(named, where), "o.ORACLE_MAINTAINED") ||
		strings.Contains(legacy, "GRANTEE_ORACLE_MAINTAINED") || strings.Contains(legacy, "LEFT JOIN") {
		t.Fatal("named filtering uses owner or legacy statement changed")
	}
	opts.ApplicationPublicOnly = true
	if text, args, err := AutonomousObjectPrivilegeGrantsStatement(opts); !errors.Is(err, ErrInvalidRequest) || text != "" || args != nil {
		t.Fatal("legacy PUBLIC-only semantics accepted in Autonomous scope")
	}
}

func TestAutonomousGrantDecodesUnknownAndDoesNotAdmitNamedOwner(t *testing.T) {
	options := adbGrantOptions("ADMIN", "MixedApp", "Invisible", "PUBLIC")
	plan, err := autonomousObjectPrivilegeGrantsPlan(options)
	if err != nil {
		t.Fatal(err)
	}
	rows := []map[string]string{
		{"OWNER": "SYS", "GRANTOR": "ADMIN", "GRANTEE": "MixedApp", "GRANTEE_KIND": "USER", "OWNER_ORACLE_MAINTAINED": "Y", "GRANTOR_ORACLE_MAINTAINED": "N", "GRANTEE_ORACLE_MAINTAINED": "N"},
		{"OWNER": "SYS", "GRANTOR": "MixedApp", "GRANTEE": "ADMIN", "GRANTEE_KIND": "USER", "OWNER_ORACLE_MAINTAINED": "Y", "GRANTOR_ORACLE_MAINTAINED": "N", "GRANTEE_ORACLE_MAINTAINED": "N"},
		{"OWNER": "SYS", "GRANTEE": "ADMIN", "GRANTEE_KIND": "USER", "OWNER_ORACLE_MAINTAINED": "Y", "GRANTEE_ORACLE_MAINTAINED": "N"},
		{"OWNER": "SYS", "GRANTOR": "ADMIN", "GRANTEE": "Invisible", "GRANTEE_KIND": "UNKNOWN", "OWNER_ORACLE_MAINTAINED": "Y", "GRANTOR_ORACLE_MAINTAINED": "N"},
		{"OWNER": "MixedApp", "GRANTOR": "ADMIN", "GRANTEE": "PUBLIC", "GRANTEE_KIND": "PUBLIC", "OWNER_ORACLE_MAINTAINED": "N", "GRANTOR_ORACLE_MAINTAINED": "N"},
	}
	got, err := DecodeAutonomousObjectPrivilegeGrants(classifiedFixture(plan, rows...), options)
	if err != nil || len(got.Records) != len(rows) || got.Provenance.Scope != autonomousGrantScope {
		t.Fatalf("candidate records: %v, %v", got, err)
	}
	if got.Records[0].Principals.GrantorClass != AutonomousPrincipalPlatform ||
		got.Records[0].Principals.GrantorOracleMaintained.Text != "N" ||
		got.Records[1].Principals.GrantorClass != AutonomousPrincipalApplication ||
		!got.Records[2].Grantor.Null || got.Records[2].Principals.GrantorClass != AutonomousPrincipalUnknown ||
		got.Records[3].Principals.GranteeClass != AutonomousPrincipalUnknown || !got.Records[3].Principals.GranteeOracleMaintained.Null ||
		got.Records[4].Principals.GranteeClass != AutonomousPrincipalPublic {
		t.Fatalf("classification or raw flags drifted: %+v", got.Records)
	}
	platformParticipants := map[string]string{
		"OWNER": "MixedApp", "GRANTOR": "ADMIN", "GRANTEE": "ADMIN", "GRANTEE_KIND": "USER",
		"OWNER_ORACLE_MAINTAINED": "N", "GRANTOR_ORACLE_MAINTAINED": "N", "GRANTEE_ORACLE_MAINTAINED": "N",
	}
	facts, err := DecodeAutonomousObjectPrivilegeGrants(classifiedFixture(plan, rows[0], platformParticipants), options)
	if !errors.Is(err, ErrInvalidEvidence) || facts.Records != nil {
		t.Fatalf("named owner alone admitted invalid source rows: %+v, %v", facts, err)
	}

	columnOptions := adbGrantOptions()
	columnPlan, err := autonomousColumnPrivilegeGrantsPlan(columnOptions)
	if err != nil {
		t.Fatal(err)
	}
	column := classifiedFixture(columnPlan, rows[2])
	values := make([]driver.Value, len(column.Columns))
	for i, value := range column.Rows[0] {
		if !value.Null {
			values[i] = value.Text
		}
	}
	db, state := testsql.New(t, testsql.Step{SQL: columnPlan.sql, Columns: column.Columns, Values: [][]driver.Value{values}})
	payload, err := AutonomousColumnPrivilegeGrantsJSON(t.Context(), db, columnOptions, rowset.Limits{})
	if err != nil || state.Closed() != 1 || !strings.Contains(string(payload), "GRANTOR_ORACLE_MAINTAINED") ||
		!strings.Contains(string(payload), autonomousGrantScope) {
		t.Fatalf("column JSON lost scope, finalization or raw flags: %q, %v", payload, err)
	}
}
