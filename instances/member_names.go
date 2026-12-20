package instances

import (
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/parameters"
	"github.com/marcuoli/go-oracle-session/session"
)

// MemberNameState describes the evidence for one reporting instance.
type MemberNameState string

const (
	MemberNameUnknown   MemberNameState = "unknown"
	MemberNameConflict  MemberNameState = "conflict"
	MemberNameAmbiguous MemberNameState = "ambiguous"
	MemberNameMatched   MemberNameState = "matched"
)

// MemberName preserves the observed name and the single applicable parameter
// value. A nil Effective means no unique applicable row. SQL NULL is nonnil.
// Hint is raw evidence, never a connection descriptor or registration claim.
type MemberName struct {
	InstanceID int64
	Observed   session.Value
	Effective  *session.Value
	State      MemberNameState
	Hint       string
}

// ResolveMemberNames compares two completed reads on the same caller-admitted
// anchor. Use an exact instance_name filter across all visible instances.
// Supply the connected CON_ID (zero before 12c or for a non-CDB), or -1 if
// unknown. Each visibility row retains its position, even on failed correlation.
func ResolveMemberNames(visible VisibilityResult, effective parameters.ScalarSystemResult, currentContainerID int64) []MemberName {
	valid := effective.State == parameters.ScalarSystemAvailable && effective.Provenance.Complete &&
		memberSources(visible, effective, currentContainerID)
	rows := make([]memberParameter, len(effective.Rows))
	for i, p := range effective.Rows {
		rows[i] = memberParameter{p.InstanceID, p.ContainerID, p.Name, p.Value, true}
	}
	return resolveNames(visible, rows, currentContainerID, valid)
}

// ResolveEffectiveMemberNames compares a separately admitted ReadEffective
// result only after ReadScalarSystem reports an isolated access denial.
// The caller supplies a successful complete read on the same anchor and
// retains the original error and both source records for diagnostics.
func ResolveEffectiveMemberNames(visible VisibilityResult, denied parameters.ScalarSystemResult, effective parameters.EffectiveResult, currentContainerID int64) []MemberName {
	p := effective.Provenance
	valid := denied.State == parameters.ScalarSystemInaccessible && !denied.Provenance.Complete && len(denied.Rows) == 0 &&
		memberSources(visible, denied, currentContainerID) && p.OracleMajor >= 11 && p.OracleMajor == visible.Provenance.OracleMajor &&
		p.Source == "GV$SYSTEM_PARAMETER2" && p.Scope == denied.Provenance.Scope && instanceNameFilter(p)
	rows := make([]memberParameter, len(effective.Rows))
	for i, v := range effective.Rows {
		// ORDINAL describes list elements, not instance identity. Never drop
		// a second row or choose the first element of an unexpected list.
		rows[i] = memberParameter{v.InstanceID, v.ContainerID, v.Name, v.Value, memberNumber(v.Ordinal) == 1}
	}
	return resolveNames(visible, rows, currentContainerID, valid)
}

type memberParameter struct {
	InstanceID  session.Value
	ContainerID *session.Value
	Name, Value session.Value
	scalar      bool
}

func resolveNames(visible VisibilityResult, effective []memberParameter, currentContainerID int64, valid bool) []MemberName {
	out := make([]MemberName, len(visible.Rows))
	major := visible.Provenance.OracleMajor
	counts := make(map[int64]int)
	values := make(map[int64][]memberParameter)

	// Count both sources before resolving any member. Even a parameter-only
	// peer can make a name ambiguous. Case folding can veto, never prove, a match.
	owners := make(map[string]int64)
	claim := func(name session.Value, id int64) {
		if name.Null || name.Text == "" {
			return
		}
		key := strings.ToUpper(name.Text)
		if old, ok := owners[key]; ok && old != id {
			owners[key] = 0
		} else {
			owners[key] = id
		}
	}
	for i, row := range visible.Rows {
		id := memberNumber(row.InstanceID)
		out[i] = MemberName{InstanceID: id, Observed: row.Name, State: MemberNameUnknown}
		// Ignore other containers before counting or claiming names. A row
		// outside the admitted scope cannot contradict an in-scope member.
		if !memberScope(row.ContainerID, major, currentContainerID) {
			continue
		}
		if id <= 0 {
			valid = false
		}
		counts[id]++
		claim(row.Name, id)
	}
	if !valid {
		return out
	}
	for _, row := range effective {
		if !memberScope(row.ContainerID, major, currentContainerID) {
			continue
		}
		id := memberNumber(row.InstanceID)
		if id <= 0 || row.Name.Null || row.Name.Text != "instance_name" {
			return out
		}
		values[id] = append(values[id], row)
		claim(row.Value, id)
	}
	for i, row := range visible.Rows {
		m := &out[i]
		id := m.InstanceID
		rows := values[id]
		if !memberScope(row.ContainerID, major, currentContainerID) {
			continue
		}
		if len(rows) == 1 && rows[0].scalar {
			value := rows[0].Value
			m.Effective = &value
		}
		switch {
		case counts[id] > 1 || len(rows) > 1:
			m.State = MemberNameAmbiguous
		case m.Effective == nil || !usableName(m.Observed) || !usableName(*m.Effective):
			continue
		case owners[strings.ToUpper(m.Observed.Text)] != id || owners[strings.ToUpper(m.Effective.Text)] != id:
			m.State = MemberNameAmbiguous
		case memberNumber(row.InstanceNumber) <= 0:
			continue
		case memberNumber(row.InstanceNumber) != id || m.Observed.Text != m.Effective.Text:
			m.State = MemberNameConflict
		default:
			m.State = MemberNameMatched
			m.Hint = m.Observed.Text
		}
	}
	return out
}

func memberSources(v VisibilityResult, p parameters.ScalarSystemResult, current int64) bool {
	a, b := v.Provenance, p.Provenance
	if current < 0 || !a.Complete || v.State != Available ||
		a.OracleVersion != b.OracleVersion || a.OracleMajor != b.OracleMajor || current != 0 && a.OracleMajor < 12 {
		return false
	}
	plan, err := visibilityPlan(VisibilityOptions{OracleVersion: a.OracleVersion})
	if err != nil || a.Provenance != plan.provenance {
		return false
	}
	scope := "non_cdb_visible_instance_rows"
	if a.OracleMajor >= 12 {
		scope = "current_container_and_whole_database_rows"
	}
	return b.Source == "GV$SYSTEM_PARAMETER" && b.Scope == scope && instanceNameFilter(b.Provenance)
}
func instanceNameFilter(b parameters.Provenance) bool {
	return len(b.Names) == 1 && b.Names[0] == "instance_name" &&
		len(b.Instances) == 0 && len(b.SIDs) == 0 && b.SIDPolicy == "" && b.NameClass == "" && b.NameContains == ""
}

func memberNumber(value session.Value) int64 {
	n, err := strconv.ParseInt(value.Text, 10, 64)
	if value.Null || err != nil || n < 0 {
		return -1
	}
	return n
}

func memberScope(value *session.Value, major int, current int64) bool {
	if major < 12 {
		return value == nil
	}
	if value == nil {
		return false
	}
	n := memberNumber(*value)
	return n == 0 || n == current
}

func usableName(name session.Value) bool {
	return !name.Null && name.Text != "" && utf8.ValidString(name.Text) &&
		strings.TrimSpace(name.Text) == name.Text && strings.IndexFunc(name.Text, unicode.IsControl) < 0
}
