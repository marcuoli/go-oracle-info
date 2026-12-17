package grants

import (
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/session"
)

func TestExpandedAutonomousPrincipalCatalogKeepsReplay(t *testing.T) {
	for _, name := range []string{"WMSYS", "OLAPSYS", "OADC_CATALOG_USER", "OML$METADATA", "OML$MODELS", "RMAN$VPC"} {
		principal := session.Value{Text: name}
		flag := session.Value{Text: "N"}
		if current := ClassifyAutonomousPrincipal("USER", principal, flag); current != AutonomousPrincipalPlatform {
			t.Errorf("current user %q: %s", name, current)
		}
		if replay := ClassifyAutonomousPrincipalV1("USER", principal, flag); replay != AutonomousPrincipalApplication {
			t.Errorf("original replay user %q: %s", name, replay)
		}
		if role := ClassifyAutonomousPrincipal("ROLE", principal, flag); role != AutonomousPrincipalApplication {
			t.Errorf("current role %q: %s", name, role)
		}
		if candidate := ClassifyAutonomousPrincipal("USER", session.Value{Text: strings.ToLower(name)}, flag); candidate != AutonomousPrincipalApplication {
			t.Errorf("case-sensitive user %q: %s", name, candidate)
		}
		conventional := PrincipalClassificationOptions{OracleVersion: "19.3.0.0.0"}
		if schema := ClassifyPrincipal("SCHEMA", principal, flag, conventional); schema != AutonomousPrincipalApplication {
			t.Errorf("conventional schema %q: %s", name, schema)
		}
		if schema := ClassifyPrincipal("SCHEMA", principal, session.Value{Null: true}, PrincipalClassificationOptions{Autonomous: true}); schema != AutonomousPrincipalPlatform {
			t.Errorf("Autonomous schema %q with NULL flag: %s", name, schema)
		}
	}
	for _, account := range []string{"ADB_APP_STORE", "ADBSNMP", "ADMIN", "DATA_ACCESS_COMMON", "DCAT_ADMIN", "DS$ADMIN", "GGADMIN", "RMAN$CATALOG"} {
		if got := ClassifyAutonomousPrincipalV1("USER", session.Value{Text: account}, session.Value{Text: "N"}); got != AutonomousPrincipalPlatform {
			t.Errorf("prior predefined Autonomous user %q: %s", account, got)
		}
	}
	if got := ClassifyAutonomousPrincipalV1("ROLE", session.Value{Text: "DS$ASSESSMENT_ROLE"}, session.Value{Text: "N"}); got != AutonomousPrincipalPlatform {
		t.Fatal("prior predefined Autonomous role lost", got)
	}
}

func TestSharedPrincipalConventionalLegacyEvidence(t *testing.T) {
	for _, tc := range []struct {
		version, kind, name, flag string
		want                      AutonomousPrincipalClass
	}{
		{"9.2", "USER", "WMSYS", "", AutonomousPrincipalPlatform},
		{"11.2", "SCHEMA", "SYS", "", AutonomousPrincipalPlatform},
		{"12.1.0.1", "ROLE", "DBA", "", AutonomousPrincipalPlatform},
		{"12.1.0.1", "ROLE", "dba", "", AutonomousPrincipalUnknown},
		{"11.2", "USER", "UnlistedApp", "", AutonomousPrincipalUnknown},
		{"11.2", "USER", "SYS", "N", AutonomousPrincipalApplication},
		{"11.2", "USER", "UnlistedApp", "Y", AutonomousPrincipalPlatform},
		{"12.1.0.2", "ROLE", "DBA", "", AutonomousPrincipalUnknown},
		{"19.9", "SCHEMA", "OLAPSYS", "", AutonomousPrincipalUnknown},
		{"19.9", "ROLE", "PUBLIC", "Y", AutonomousPrincipalUnknown},
		{"23.26.4.1.0", "PUBLIC", "PUBLIC", "", AutonomousPrincipalPublic},
	} {
		got := ClassifyPrincipal(tc.kind, session.Value{Text: tc.name}, session.Value{Text: tc.flag, Null: tc.flag == ""}, PrincipalClassificationOptions{OracleVersion: tc.version})
		if got != tc.want {
			t.Errorf("%s %s %s = %s, want %s", tc.version, tc.kind, tc.name, got, tc.want)
		}
	}
}

func TestAutonomousSelectorsUseTheSameExpandedUserCatalog(t *testing.T) {
	opts := adbGrantOptions()
	for _, ver := range []struct {
		major   int
		release string
	}{{19, "19.33.0.1.0"}, {23, "23.26.4.1.0"}} {
		opts.OracleMajor, opts.OracleRelease = ver.major, ver.release
		for _, selector := range []func(AutonomousGrantOptions) (string, []any, error){AutonomousObjectPrivilegeGrantsStatement, AutonomousColumnPrivilegeGrantsStatement} {
			sql, _, err := selector(opts)
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"WMSYS", "OLAPSYS", "OADC_CATALOG_USER", "OML$METADATA", "OML$MODELS", "RMAN$VPC"} {
				exact := "p.GRANTEE_KIND = 'USER' AND NLSSORT(t.GRANTEE, 'NLS_SORT=BINARY') = NLSSORT('" + name + "', 'NLS_SORT=BINARY')"
				if !strings.Contains(sql, exact) {
					t.Fatalf("%s: SQL does not classify exact user %s", ver.release, name)
				}
			}
		}
	}
}
