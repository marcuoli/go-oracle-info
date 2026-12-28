package instances_test

import (
	"strconv"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/instances"
	"github.com/marcuoli/go-oracle-info/parameters"
	"github.com/marcuoli/go-oracle-session/session"
)

func nameValue(s string) session.Value { return session.Value{Text: s} }
func namePtr(s string) *session.Value  { v := nameValue(s); return &v }

func memberEvidence(major int, version string) (instances.VisibilityResult, parameters.ScalarSystemResult) {
	v := instances.VisibilityResult{State: instances.Available, Provenance: instances.VisibilityProvenance{
		Provenance: instances.Provenance{Source: "GV$INSTANCE", OracleMajor: major, Scope: "visible_qualified_instances"}, OracleVersion: version, Complete: true}}
	p := parameters.ScalarSystemResult{State: parameters.ScalarSystemAvailable, Provenance: parameters.ScalarSystemProvenance{
		Provenance: parameters.Provenance{Source: "GV$SYSTEM_PARAMETER", OracleMajor: major, Scope: "non_cdb_visible_instance_rows", Names: []string{"instance_name"}}, OracleVersion: version, Complete: true}}
	for _, id := range []string{"2", "1"} {
		r := instances.VisibilityRow{InstanceID: nameValue(id), InstanceNumber: nameValue(id), Name: nameValue("db" + id)}
		s := parameters.ScalarSystemParameter{InstanceID: nameValue(id), Name: nameValue("instance_name"), Value: r.Name}
		if major >= 12 {
			v.Provenance.Scope = "current_container_and_whole_database_qualified_instances"
			p.Provenance.Scope = "current_container_and_whole_database_rows"
			r.ContainerID = namePtr("0")
			s.ContainerID = namePtr("3")
		}
		v.Rows = append(v.Rows, r)
		p.Rows = append(p.Rows, s)
	}
	return v, p
}

func TestMemberNameFamilies(t *testing.T) {
	for _, version := range []string{"9.2.0.8.0", "10.1.0.5.0", "10.2.0.5.0", "11.1.0.7.0", "11.2.0.4.0", "12.1.0.1.0", "12.1.0.2.0", "12.2.0.1.0", "18.4.0.0.0", "19.33.0.0.0", "21.3.0.0.0", "23.9.0.0.0", "23.26.4.1.0"} {
		t.Run(version, func(t *testing.T) {
			family, _, _ := strings.Cut(version, ".")
			major, _ := strconv.Atoi(family)
			v, p := memberEvidence(major, version)
			var current int64
			if major >= 12 {
				current = 3
			}
			p.Rows[0], p.Rows[1] = p.Rows[1], p.Rows[0]
			_, args, err := parameters.ScalarSystemStatement(parameters.ScalarSystemOptions{OracleVersion: version, Filter: parameters.Filter{Names: p.Provenance.Names}})
			if err != nil || len(args) != 1 || args[0] != "instance_name" {
				t.Fatal(args, err)
			}
			got := instances.ResolveMemberNames(v, p, current)
			if len(got) != 2 {
				t.Fatal(got)
			}
			for i, want := range []string{"db2", "db1"} {
				m := got[i]
				if m.InstanceID != int64(2-i) || m.State != instances.MemberNameMatched || m.Hint != want || m.Observed.Text != want || m.Effective == nil || m.Effective.Text != want {
					t.Fatal(m)
				}
			}
		})
	}
}

func TestMemberNameEvidence(t *testing.T) {
	type V = instances.VisibilityResult
	type P = parameters.ScalarSystemResult
	const (
		unknown   = instances.MemberNameUnknown
		ambiguous = instances.MemberNameAmbiguous
		conflict  = instances.MemberNameConflict
		matched   = instances.MemberNameMatched
	)
	for _, tc := range []struct {
		name          string
		change        func(*V, *P)
		first, second instances.MemberNameState
	}{
		{"case mismatch", func(v *V, p *P) { p.Rows[0].Value = nameValue("DB2") }, conflict, matched},
		{"duplicate effective name", func(v *V, p *P) { p.Rows[0].Value = nameValue("DB1") }, ambiguous, ambiguous},
		{"duplicate observed name", func(v *V, p *P) { v.Rows[0].Name = v.Rows[1].Name }, ambiguous, ambiguous},
		{"duplicate parameter row", func(v *V, p *P) { p.Rows = append(p.Rows, p.Rows[0]) }, ambiguous, matched},
		{"duplicate member", func(v *V, p *P) { v.Rows = append(v.Rows, v.Rows[0]) }, ambiguous, matched},
		{"extra parameter peer", func(v *V, p *P) { r := p.Rows[0]; r.InstanceID = nameValue("3"); p.Rows = append(p.Rows, r) }, ambiguous, matched},
		{"unknown parameter", func(v *V, p *P) { p.Rows[0].Value = session.Value{Null: true} }, unknown, matched},
		{"missing row", func(v *V, p *P) { p.Rows = p.Rows[1:] }, unknown, matched},
		{"wrong number", func(v *V, p *P) { v.Rows[0].InstanceNumber = nameValue("4") }, conflict, matched},
		{"missing container", func(v *V, p *P) { v.Rows[0].ContainerID = nil }, unknown, matched},
		{"other container", func(v *V, p *P) { p.Rows[0].ContainerID = namePtr("9") }, unknown, matched},
		{"unavailable", func(v *V, p *P) { p.State = parameters.ScalarSystemInaccessible }, unknown, unknown},
		{"partial visibility", func(v *V, p *P) { v.Provenance.Complete = false }, unknown, unknown},
		{"partial parameters", func(v *V, p *P) { p.Provenance.Complete = false }, unknown, unknown},
		{"other scope", func(v *V, p *P) { p.Provenance.Scope = "whole_database_rows" }, unknown, unknown},
		{"different RU", func(v *V, p *P) { p.Provenance.OracleVersion = "19.31.0.0.0" }, unknown, unknown},
		{"restricted IDs", func(v *V, p *P) { p.Provenance.Instances = []int64{1} }, unknown, unknown},
		{"other parameter", func(v *V, p *P) { p.Rows[1].Name = nameValue("service_names") }, unknown, unknown},
		{"empty", func(v *V, p *P) {
			p.Rows = []parameters.ScalarSystemParameter{}
			p.State = parameters.ScalarSystemNoRows
		}, unknown, unknown},
	} {
		t.Run(tc.name, func(t *testing.T) {
			v, p := memberEvidence(19, "19.33.0.0.0")
			tc.change(&v, &p)
			got := instances.ResolveMemberNames(v, p, 3)
			if len(got) != len(v.Rows) || got[0].State != tc.first || got[1].State != tc.second {
				t.Fatal(got)
			}
			for _, m := range got {
				if m.State != matched && m.Hint != "" {
					t.Fatal(m)
				}
			}
			if tc.name == "unknown parameter" && (got[0].Effective == nil || !got[0].Effective.Null) {
				t.Fatal(got)
			}
			if tc.name == "missing row" && got[0].Effective != nil {
				t.Fatal(got)
			}
		})
	}
}

func TestMemberNameScopeBeforeClaims(t *testing.T) {
	v, p := memberEvidence(19, "19.33.0.0.0")
	other := v.Rows[0]
	other.ContainerID = namePtr("9")
	other.Name = nameValue("DB1")
	v.Rows = append(v.Rows, other)
	wrong := p.Rows[0]
	wrong.ContainerID = namePtr("9")
	wrong.Value = nameValue("DB1")
	p.Rows = append(p.Rows, wrong)
	got := instances.ResolveMemberNames(v, p, 3)
	if len(got) != 3 || got[0].Hint != "db2" || got[0].Effective == nil || got[0].Effective.Text != "db2" || got[1].Hint != "db1" || got[2].State != instances.MemberNameUnknown || got[2].Hint != "" || got[2].Effective != nil {
		t.Fatal(got)
	}
	p.Rows[2].ContainerID = namePtr("0")
	got = instances.ResolveMemberNames(v, p, 3)
	if got[0].State != instances.MemberNameAmbiguous || got[1].State != instances.MemberNameAmbiguous || got[2].State != instances.MemberNameUnknown {
		t.Fatal(got)
	}
}

func TestEffectiveMemberNames(t *testing.T) {
	for _, version := range []string{"9.2.0.8.0", "10.1.0.5.0", "10.2.0.5.0", "11.1.0.7.0", "11.2.0.4.0", "12.1.0.1.0", "12.1.0.2.0", "12.2.0.1.0", "18.4.0.0.0", "19.3.0.0.0", "21.3.0.0.0", "23.9.0.0.0", "23.26.4.1.0"} {
		t.Run(version, func(t *testing.T) {
			family, _, _ := strings.Cut(version, ".")
			major, _ := strconv.Atoi(family)
			v, s := memberEvidence(major, version)
			var current int64
			if major >= 12 {
				current = 3
			}
			e := parameters.EffectiveResult{Provenance: s.Provenance.Provenance}
			e.Provenance.Source = "GV$SYSTEM_PARAMETER2"
			for _, r := range s.Rows {
				e.Rows = append(e.Rows, parameters.Parameter{InstanceID: r.InstanceID, ContainerID: r.ContainerID, Name: r.Name, Ordinal: nameValue("1"), Value: r.Value})
			}
			s.State = parameters.ScalarSystemInaccessible
			s.Provenance.Complete = false
			s.Rows = nil
			check := func(want instances.MemberNameState) {
				t.Helper()
				got := instances.ResolveEffectiveMemberNames(v, s, e, current)
				if len(got) != 2 || got[0].State != want || (want == instances.MemberNameMatched && got[0].Hint != "db2") || (want != instances.MemberNameMatched && got[0].Hint != "") {
					t.Fatal(got)
				}
			}
			_, args, err := parameters.EffectiveStatement(parameters.SourceOptions{OracleMajor: major, Filter: parameters.Filter{Names: []string{"instance_name"}}})
			if major < 11 {
				if err == nil {
					t.Fatal("admitted pre-11")
				}
				check(instances.MemberNameUnknown)
				return
			}
			if err != nil || len(args) != 1 || args[0] != "instance_name" {
				t.Fatal(args, err)
			}
			check(instances.MemberNameMatched)
			for _, state := range []parameters.ScalarSystemState{parameters.ScalarSystemUnavailable, parameters.ScalarSystemFailed, parameters.ScalarSystemNoRows, parameters.ScalarSystemAvailable, parameters.ScalarSystemUnsupported} {
				s.State = state
				check(instances.MemberNameUnknown)
			}
			s.State = parameters.ScalarSystemInaccessible
			s.Provenance.Complete = true
			check(instances.MemberNameUnknown)
			s.Provenance.Complete = false
			e.Provenance.Source = "GV$SYSTEM_PARAMETER"
			check(instances.MemberNameUnknown)
			e.Provenance.Source = "GV$SYSTEM_PARAMETER2"
			e.Provenance.Instances = []int64{2}
			check(instances.MemberNameUnknown)
			e.Provenance.Instances = nil
			for _, ord := range []session.Value{{Null: true}, nameValue("0"), nameValue("2")} {
				e.Rows[0].Ordinal = ord
				check(instances.MemberNameUnknown)
			}
			e.Rows = append(e.Rows, e.Rows[0])
			e.Rows[0].Ordinal = nameValue("1")
			check(instances.MemberNameAmbiguous)
		})
	}
}
