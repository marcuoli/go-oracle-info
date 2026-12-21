package scheduler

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
			o := JobsOptions{OracleMajor: c.major, Owner: "App"}
			want := c.family >= 1001 && c.ok
			sql, args, err := JobsStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("Jobs %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := JobsStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("Jobs statement drift: %s", c.version)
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
func TestJobsLegacyCompletion(t *testing.T) {
	const version = "10.2.0.5"
	o := JobsOptions{OracleMajor: 10, Owner: "App"}
	p, err := jobsPlanForRelease(o, version)
	if err != nil {
		t.Fatal(err)
	}
	cols := make([]string, len(p.schema))
	for i, c := range p.schema {
		cols[i] = c.Name
	}
	ref, _ := reference.NewReference("unit", "scheduler", "legacy", 1)
	facts, err := ReadJobsForRelease(t.Context(), versionedFixture{cols}, JobsRequest{Options: o, Reference: ref}, version)
	if err != nil || !facts.Provenance.Complete || facts.Provenance.OracleMajor != 10 || len(facts.Rows) != 0 {
		t.Fatal(facts, err)
	}
	db, state := testsql.New(t, testsql.Step{SQL: p.sql, Columns: cols})
	payload, err := JobsJSONForRelease(t.Context(), db, o, rowset.Limits{}, version)
	if err != nil || !strings.Contains(string(payload), `"complete":true`) || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
}
