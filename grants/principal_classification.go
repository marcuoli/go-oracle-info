package grants

import (
	"slices"

	"github.com/marcuoli/go-oracle-info/users"
	"github.com/marcuoli/go-oracle-session/session"
)

// AutonomousPrincipalClass identifies a platform, application, public, or unresolved principal.
type AutonomousPrincipalClass string

const (
	AutonomousPrincipalUnknown     AutonomousPrincipalClass = "unknown"
	AutonomousPrincipalApplication AutonomousPrincipalClass = "application"
	AutonomousPrincipalPlatform    AutonomousPrincipalClass = "platform"
	AutonomousPrincipalPublic      AutonomousPrincipalClass = "public"
)

// PrincipalClassificationOptions carries the caller's admitted database facts.
// A schema belongs to the USER namespace. Only an identified Autonomous
// deployment should enable Autonomous.
type PrincipalClassificationOptions struct {
	OracleVersion string
	Autonomous    bool
}

var autonomousPlatformPrincipals = [...]struct {
	kind         string
	name         string
	addedAfterV1 bool
}{
	{"USER", "ADB_APP_STORE", false},
	{"USER", "ADBSNMP", false},
	{"USER", "ADMIN", false},
	{"USER", "DATA_ACCESS_COMMON", false},
	{"USER", "DCAT_ADMIN", false},
	{"USER", "DS$ADMIN", false},
	{"USER", "GGADMIN", false},
	{"USER", "RMAN$CATALOG", false},
	{"ROLE", "DS$ASSESSMENT_ROLE", false},
	{"USER", "WMSYS", true},
	{"USER", "OLAPSYS", true},
	{"USER", "OADC_CATALOG_USER", true},
	{"USER", "OML$METADATA", true},
	{"USER", "OML$MODELS", true},
	{"USER", "RMAN$VPC", true},
}

// ClassifyPrincipal uses exact kind, case and the caller's dictionary flag.
// SCHEMA uses the USER namespace. When a conventional legacy release lacks a
// recognized flag, its documented predefined catalog can establish a platform
// principal. Unlisted legacy names remain unresolved.
func ClassifyPrincipal(kind string, name, oracleMaintained session.Value, options PrincipalClassificationOptions) AutonomousPrincipalClass {
	if kind == "SCHEMA" {
		kind = "USER"
	}
	return classifyPrincipal(kind, name, oracleMaintained, options, false)
}

// ClassifyAutonomousPrincipal classifies an exact name and kind using the
// current catalog for caller-admitted Autonomous Database dictionary evidence.
func ClassifyAutonomousPrincipal(kind string, name, oracleMaintained session.Value) AutonomousPrincipalClass {
	return classifyPrincipal(kind, name, oracleMaintained, PrincipalClassificationOptions{Autonomous: true}, false)
}

// ClassifyAutonomousPrincipalV1 uses the original Autonomous exception catalog
// to replay previously captured evidence with the same classification rules.
func ClassifyAutonomousPrincipalV1(kind string, name, oracleMaintained session.Value) AutonomousPrincipalClass {
	return classifyPrincipal(kind, name, oracleMaintained, PrincipalClassificationOptions{Autonomous: true}, true)
}

func classifyPrincipal(kind string, name, oracleMaintained session.Value, options PrincipalClassificationOptions, originalAutonomousCatalog bool) AutonomousPrincipalClass {
	if name.Null || name.Text == "" {
		return AutonomousPrincipalUnknown
	}
	if kind == "PUBLIC" && name.Text == "PUBLIC" {
		return AutonomousPrincipalPublic
	}
	if (kind != "USER" && kind != "ROLE") || name.Text == "PUBLIC" {
		return AutonomousPrincipalUnknown
	}
	if options.Autonomous {
		for _, principal := range autonomousPlatformPrincipals {
			if kind == principal.kind && name.Text == principal.name &&
				(!originalAutonomousCatalog || !principal.addedAfterV1) {
				return AutonomousPrincipalPlatform
			}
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
	if !options.Autonomous && legacyPlatformPrincipal(options.OracleVersion, kind, name.Text) {
		return AutonomousPrincipalPlatform
	}
	return AutonomousPrincipalUnknown
}

func legacyPlatformPrincipal(version, kind, name string) bool {
	if kind == "USER" {
		catalog, ok := users.LookupLegacyPredefinedAccounts(version)
		return ok && slices.Contains(catalog.Usernames, name)
	}
	catalog, ok := LookupLegacyPredefinedRoles(version)
	return ok && slices.Contains(catalog.RoleNames, name)
}
