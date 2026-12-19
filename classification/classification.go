// Package classification evaluates Oracle-maintained principals and objects
// from caller-admitted dictionary and component evidence for a single scope.
package classification

import (
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/grants"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/principals"
	"github.com/marcuoli/go-oracle-info/users"
	"github.com/marcuoli/go-oracle-session/session"
)

// Context applies to one verified release, service and container. Autonomous
// requires independent service confirmation. Never transfer it between peers.
type Context struct {
	OracleVersion string
	Autonomous    bool
	Components    []Component
}

// Component records a verified installation or upgrade account. Reference
// identifies the caller's evidence in this same scope, never a name pattern.
type Component struct {
	Username  string
	Reference string
}

type Class string

const (
	Internal    Class = "internal"
	Application Class = "application"
	Public      Class = "public"
	Unverified  Class = "unverified"

	CatalogVersion = 1
)

// Finding is derived evidence. Retain raw inputs independently for replay.
type Finding struct {
	Class          Class
	Reason         string
	Reference      string
	CatalogVersion int
}

func finding(class Class, reason, reference string) Finding {
	return Finding{Class: class, Reason: reason, Reference: reference, CatalogVersion: CatalogVersion}
}

// Release reports the admitted major and separate user/role and object flag
// capabilities. Oracle documents a 12.1.0.2 footnote on DBA_USERS only.
func (c Context) Release() (major int, userFlag, objectFlag bool, err error) {
	major, ok := oracleversion.LegacyFactMajor(c.OracleVersion)
	if !ok {
		return 0, false, false, ErrUnsupportedVersion
	}
	v, _ := oracleversion.Parse(c.OracleVersion)
	if major == 12 && v[1] == 1 && (v[2] != 0 || (v[3] != 1 && v[3] != 2)) {
		return 0, false, false, ErrUnsupportedVersion
	}
	if c.Autonomous {
		if _, ok := oracleversion.AutonomousServiceMajor(c.OracleVersion); !ok {
			return 0, false, false, ErrUnsupportedVersion
		}
	}
	for _, component := range c.Components {
		if !validName(component.Username) || component.Username == "PUBLIC" || strings.TrimSpace(component.Reference) == "" {
			return 0, false, false, ErrInvalidRequest
		}
	}
	return major, major > 12 || major == 12 && (v[1] == 2 || v[3] == 2), major >= 12, nil
}

func validName(name string) bool {
	return name != "" && utf8.ValidString(name) && len(name) <= 128 && !strings.ContainsRune(name, 0)
}

var administrativeAccounts = []string{"SYS", "SYSTEM"}

// InternalUserNames returns exact non-flag exclusions for pre-sampling SQL.
// Dictionary Y rows are evaluated independently at the source.
func InternalUserNames(c Context) ([]string, error) {
	if _, _, _, err := c.Release(); err != nil {
		return nil, err
	}
	names := slices.Clone(administrativeAccounts)
	if legacy, ok := users.LookupLegacyPredefinedAccounts(c.OracleVersion); ok {
		names = legacy.Usernames
	}
	if c.Autonomous {
		for entry := range principals.Autonomous() {
			if entry.Kind == "USER" {
				names = append(names, entry.Name)
			}
		}
	}
	for _, component := range c.Components {
		names = append(names, component.Username)
	}
	slices.Sort(names)
	return slices.Compact(names), nil
}

// ClassifyUser also applies to schemas. A catalog hit is positive evidence
// even when the dictionary records N. A legacy catalog miss proves nothing.
func ClassifyUser(c Context, name, flag session.Value) Finding {
	return classify(c, "USER", name, flag)
}

// ClassifyRole keeps the role namespace separate from account exceptions.
func ClassifyRole(c Context, name, flag session.Value) Finding {
	return classify(c, "ROLE", name, flag)
}

func classify(c Context, kind string, name, flag session.Value) Finding {
	if name.Null || !validName(name.Text) {
		return finding(Unverified, "missing_name", "")
	}
	if name.Text == "PUBLIC" {
		return finding(Public, "public", "PUBLIC")
	}
	_, modern, _, err := c.Release()
	if err != nil {
		return finding(Unverified, "unqualified_context", "")
	}
	source := "DBA_USERS.ORACLE_MAINTAINED"
	if kind == "ROLE" {
		source = "DBA_ROLES.ORACLE_MAINTAINED"
	}
	if !flag.Null && flag.Text == "Y" {
		return finding(Internal, "dictionary_y", source)
	}
	if c.Autonomous {
		for entry := range principals.Autonomous() {
			if entry.Kind == kind && entry.Name == name.Text {
				return finding(Internal, "autonomous_platform", "autonomous")
			}
		}
	}
	if kind == "USER" {
		if modern && slices.Contains(administrativeAccounts, name.Text) {
			return finding(Internal, "predefined_user", "administrative_accounts")
		}
		if !modern {
			if list, ok := users.LookupLegacyPredefinedAccounts(c.OracleVersion); ok && slices.Contains(list.Usernames, name.Text) {
				return finding(Internal, "predefined_user", list.Release)
			}
		}
		for _, component := range c.Components {
			if component.Username == name.Text {
				return finding(Internal, "verified_component", component.Reference)
			}
		}
	} else if !modern {
		if list, ok := grants.LookupLegacyPredefinedRoles(c.OracleVersion); ok && slices.Contains(list.RoleNames, name.Text) {
			return finding(Internal, "predefined_role", list.Release)
		}
	}
	if !flag.Null && flag.Text == "N" && modern {
		return finding(Application, "dictionary_n", source)
	}
	return finding(Unverified, "insufficient_evidence", source)
}

// ClassifyObject uses the object's own maintenance flag independently of its
// owner. A missing owner or unknown flag cannot establish an application object.
func ClassifyObject(c Context, owner, ownerFlag, objectFlag session.Value) Finding {
	_, _, hasObjectFlag, err := c.Release()
	if err != nil {
		return finding(Unverified, "unqualified_context", "")
	}
	const source = "DBA_OBJECTS.ORACLE_MAINTAINED"
	if !objectFlag.Null && objectFlag.Text == "Y" {
		return finding(Internal, "object_y", source)
	}
	principal := ClassifyUser(c, owner, ownerFlag)
	switch principal.Class {
	case Internal:
		return finding(Internal, "internal_owner", principal.Reference)
	case Public:
		return principal
	case Application:
		if !hasObjectFlag || !objectFlag.Null && objectFlag.Text == "N" {
			return finding(Application, "application_owner", principal.Reference)
		}
	}
	return finding(Unverified, "insufficient_evidence", source)
}
