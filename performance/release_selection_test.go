package performance

import (
	"context"
	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
	"strings"

	"reflect"
	"testing"
)

func TestObservedReleaseSelection(t *testing.T) {
	for _, c := range []struct {
		version       string
		major, family int
		ok            bool
	}{
		{"9.2", 9, 902, true}, {"10.1", 10, 1001, true}, {"10.2", 10, 1002, true}, {"11.1", 11, 1101, true}, {"11.2", 11, 1102, true}, {"12.1.0.1", 12, 1201, true}, {"12.1.0.2", 12, 1201, true}, {"12.2", 12, 1202, true}, {"18.1", 18, 1801, true}, {"19.3", 19, 1903, true}, {"21.3", 21, 2103, true}, {"23.4", 23, 2304, true}, {"23.26.4.1.0", 23, 2326, true}, {"26.0", 26, 2600, false}, {"12.3", 12, 1203, false}, {"19.3", 23, 1903, false}, {"19c", 19, 1900, false},
	} {
		{
			o := BlockersOptions{OracleMajor: c.major}
			want := c.family >= 1002 && c.ok
			sql, args, err := BlockersStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("Blockers %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := BlockersStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("Blockers statement drift: %s", c.version)
				}
			}
		}
		{
			o := ResourceLimitsOptions{OracleMajor: c.major}
			want := c.family >= 902 && c.ok
			sql, args, err := ResourceLimitsStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("ResourceLimits %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := ResourceLimitsStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("ResourceLimits statement drift: %s", c.version)
				}
			}
		}
	}
}

type versionedFixture struct{ columns []string }

func (r versionedFixture) Query(context.Context, session.Statement) (session.Result, error) {
	return session.Result{Columns: r.columns}, nil
}

// A completed empty result must retain the same admission through decoding.
func TestBlockersLegacyCompletion(t *testing.T) {
	const version = "10.2.0.5"
	o := BlockersOptions{OracleMajor: 10}
	p, err := blockersPlanForRelease(o, version)
	if err != nil {
		t.Fatal(err)
	}
	cols := make([]string, len(p.schema))
	for i, c := range p.schema {
		cols[i] = c.Name
	}
	ref, _ := reference.NewReference("unit", "performance", "legacy", 1)
	facts, err := ReadBlockersForRelease(t.Context(), versionedFixture{cols}, BlockersRequest{Options: o, Reference: ref}, version)
	if err != nil || !facts.Provenance.Complete || facts.Provenance.OracleMajor != 10 || len(facts.Rows) != 0 {
		t.Fatal(facts, err)
	}
	db, state := testsql.New(t, testsql.Step{SQL: p.sql, Columns: cols})
	payload, err := BlockersJSONForRelease(t.Context(), db, o, rowset.Limits{}, version)
	if err != nil || !strings.Contains(string(payload), `"complete":true`) || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
}

// A completed empty result must retain the same admission through decoding.
func TestResourceLimitsLegacyCompletion(t *testing.T) {
	const version = "10.2.0.5"
	o := ResourceLimitsOptions{OracleMajor: 10}
	p, err := resourceLimitsPlanForRelease(o, version)
	if err != nil {
		t.Fatal(err)
	}
	cols := make([]string, len(p.schema))
	for i, c := range p.schema {
		cols[i] = c.Name
	}
	ref, _ := reference.NewReference("unit", "performance", "legacy", 1)
	facts, err := ReadResourceLimitsForRelease(t.Context(), versionedFixture{cols}, ResourceLimitsRequest{Options: o, Reference: ref}, version)
	if err != nil || !facts.Provenance.Complete || facts.Provenance.OracleMajor != 10 || len(facts.Rows) != 0 {
		t.Fatal(facts, err)
	}
	db, state := testsql.New(t, testsql.Step{SQL: p.sql, Columns: cols})
	payload, err := ResourceLimitsJSONForRelease(t.Context(), db, o, rowset.Limits{}, version)
	if err != nil || !strings.Contains(string(payload), `"complete":true`) || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
}
