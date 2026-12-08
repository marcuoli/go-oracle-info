package containers

import (
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func TestResourceCagingReleaseBoundary(t *testing.T) {
	cases := []struct {
		version      string
		scope        Scope
		admitted     bool
		hasContainer bool
	}{
		{"9.2.0.8.0", NonCDB, false, false}, {"10.1.0.5.0", NonCDB, false, false},
		{"10.2.0.5.0", NonCDB, false, false}, {"11.1.0.7.0", NonCDB, false, false},
		{"11.2", NonCDB, false, false}, {"11.2.0.1.0", NonCDB, false, false},
		{"11.2.0.2.0", NonCDB, true, false}, {"11.2.0.4.0", NonCDB, true, false},
		{"11.2.0.4.0", Root, false, false}, {"12.1.0.1.0", Root, true, true},
		{"12.1.0.2.0", CurrentContainer, true, true}, {"12.2.0.1.0", NonCDB, true, true},
		{"18.20.0.0.0", Root, true, true}, {"19.32.0.0.0", NonCDB, true, true},
		{"21.21.0.0.0", Root, true, true}, {"21.21.0.0.0", NonCDB, false, false},
		{"23.4.0.0.0", Root, true, true}, {"23.9.0.0.0", Root, true, true},
		{"23.26.1.0.0", CurrentContainer, true, true}, {"23.26.4.0.0", NonCDB, false, false},
		{"26ai", Root, false, false},
	}
	for _, tc := range cases {
		t.Run(tc.version+"/"+string(tc.scope), func(t *testing.T) {
			sql, err := ResourcePlanCagingHistoryStatement(ResourceOptions{tc.version, tc.scope})
			if tc.admitted != (err == nil) || !tc.admitted && sql != "" {
				t.Fatalf("selection %q, error %v", sql, err)
			}
			if tc.admitted && (!strings.Contains(sql, "v.INSTANCE_CAGING AS INSTANCE_CAGING") ||
				!strings.Contains(sql, "v.SEQUENCE#") || !strings.Contains(sql, "AS PLAN_SEQUENCE") ||
				strings.Contains(sql, "AS SOURCE_CON_ID") != tc.hasContainer) {
				t.Fatal(sql)
			}
		})
	}
	if _, err := ResourcePlanCagingHistoryStatement(ResourceOptions{"23.26.1.0.0", NonCDB}); !errors.Is(err, ErrUnsupportedScope) {
		t.Fatal(err)
	}
}

func TestResourceCPUSampleSelectionAndJSON(t *testing.T) {
	for _, v := range []string{"9.2.0.8.0", "10.1.0.5.0", "10.2.0.5.0", "11.1.0.7.0", "11.2.0.4.0", "12.1.0.1.0", "12.1.0.2.0"} {
		if sql, err := ResourceCPUSamplesStatement(ResourceOptions{v, Root}); sql != "" || !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatal(v, sql, err)
		}
	}
	for _, v := range []string{"12.2.0.1.0", "18.20.0.0.0", "19.32.0.0.0", "21.21.0.0.0", "23.4.0.0.0", "23.9.0.0.0", "23.26.4.0.0"} {
		opts := ResourceOptions{v, Root}
		add, err := ResourceCPUSamplesStatement(opts)
		original, origErr := ResourceSamplesStatement(opts)
		if err != nil || origErr != nil || !strings.Contains(add, "AS NUM_CPUS") || !strings.Contains(add, "AS PLAN_SEQUENCE") ||
			strings.Contains(original, "NUM_CPUS") || strings.Contains(original, "SEQUENCE#") {
			t.Fatal(v, add, original, err, origErr)
		}
	}
	options := ResourceOptions{"23.26.1.0.0", CurrentContainer}
	p, err := resourceCPUPlan(options)
	if err != nil {
		t.Fatal(err)
	}
	sample := []driver.Value{int64(2), int64(3), int64(3), "2026-12-08T12:00:00", "2026-12-08T12:01:00", "6000",
		"0", nil, "9007199254740993"}
	step := testsql.Step{SQL: p.sql, Columns: scopeFixture(p).Columns, Values: [][]driver.Value{sample}}
	db, state := testsql.New(t, step)
	payload, err := ResourceCPUSamplesJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || !strings.Contains(string(payload), `[2,3,3,"2026-12-08T12:00:00","2026-12-08T12:01:00","6000","0",null,"9007199254740993"]`) || state.Closed() != 1 {
		t.Fatalf("%s %v closed=%d", payload, err, state.Closed())
	}
	sample[2] = int64(4)
	db, state = testsql.New(t, step)
	payload, err = ResourceCPUSamplesJSON(t.Context(), db, options, rowset.Limits{})
	if payload != nil || !errors.Is(err, ErrInvalidEvidence) || state.Closed() != 1 {
		t.Fatalf("%s %v closed=%d", payload, err, state.Closed())
	}
}

func TestResourcePlanHistoryPreservesNullableFlagAndScope(t *testing.T) {
	options := ResourceOptions{"19.32.0.0.0", CurrentContainer}
	p, err := resourcePlanCagingPlan(options)
	if err != nil {
		t.Fatal(err)
	}
	null := session.Value{Null: true}
	zero := sessionValue("0")
	three := sessionValue("3")
	row := scopeFixture(p, sessionValue("2"), zero, null, null, sessionValue("2026-12-08T12:00:00"), null, sessionValue("OFF"), zero, three)
	for _, flag := range []session.Value{sessionValue("ON"), sessionValue("OFF"), null, sessionValue("UNRECOGNIZED")} {
		row.Rows[0][6] = flag
		got, err := DecodeResourcePlanCagingHistory(row, options)
		if err != nil || got.Provenance.Complete || len(got.Rows) != 1 ||
			got.Rows[0].InstanceCaging != flag || !got.Rows[0].PlanID.Null || !got.Rows[0].EndTime.Null ||
			*got.Rows[0].ContainerID != zero || *got.Rows[0].SourceContainerID != three {
			t.Fatalf("%+v %v", got, err)
		}
	}
	row.Rows[0][7] = sessionValue("4")
	if got, err := DecodeResourcePlanCagingHistory(row, options); !errors.Is(err, ErrInvalidEvidence) || len(got.Rows) != 0 {
		t.Fatalf("admitted sibling evidence %+v %v", got, err)
	}

	old := ResourceOptions{"11.2.0.2.0", NonCDB}
	plan, err := resourcePlanCagingPlan(old)
	if err != nil {
		t.Fatal(err)
	}
	legacy := scopeFixture(plan, sessionValue("2"), zero, null, null, null, null, null)
	got, err := DecodeResourcePlanCagingHistory(legacy, old)
	if err != nil || got.Rows[0].ContainerID != nil || got.Rows[0].SourceContainerID != nil || !got.Rows[0].InstanceCaging.Null {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestResourceManagerRejectsAChangeOfObserverMidResult(t *testing.T) {
	options := ResourceOptions{"19.32.0.0.0", CurrentContainer}
	first, second, zero := sessionValue("3"), sessionValue("4"), sessionValue("0")
	null := session.Value{Null: true}
	id := sessionValue("2")
	cpu, err := resourceCPUPlan(options)
	if err != nil {
		t.Fatal(err)
	}
	samples := scopeFixture(cpu, id, first, first, null, null, null, zero, null, null)
	samples.Rows = append(samples.Rows, []session.Value{id, second, second, null, null, null, zero, null, null})
	if got, err := DecodeResourceCPUSamples(samples, options); !errors.Is(err, ErrInvalidEvidence) || len(got.Rows) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
	history, err := resourcePlanCagingPlan(options)
	if err != nil {
		t.Fatal(err)
	}
	plans := scopeFixture(history, id, zero, null, null, null, null, null, zero, first)
	plans.Rows = append(plans.Rows, []session.Value{id, zero, null, null, null, null, null, zero, second})
	if got, err := DecodeResourcePlanCagingHistory(plans, options); !errors.Is(err, ErrInvalidEvidence) || len(got.Rows) != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestResourcePlanHistoryNativeCursorAndFailure(t *testing.T) {
	options := ResourceOptions{"23.26.1.0.0", Root}
	p, err := resourcePlanCagingPlan(options)
	if err != nil {
		t.Fatal(err)
	}
	for _, sample := range []struct {
		err  error
		want Outcome
	}{
		{errors.New("ORA-01031: insufficient privileges"), Inaccessible},
		{errors.New("ORA-00942: table or view does not exist"), Unavailable},
	} {
		db, _ := testsql.New(t, testsql.Step{SQL: p.sql, QueryErr: sample.err})
		payload, err := ResourcePlanCagingHistoryJSON(t.Context(), db, options, rowset.Limits{})
		var readErr *ReadError
		if payload != nil || !errors.As(err, &readErr) || readErr.Outcome != sample.want {
			t.Fatal(string(payload), err)
		}
	}
	columns := scopeFixture(p).Columns
	db, state := testsql.New(t, testsql.Step{SQL: p.sql, Columns: columns})
	rows, err := ResourcePlanCagingHistoryRows(t.Context(), db, options)
	if err != nil || rows.Next() || rows.Err() != nil || rows.Close() != nil || state.Closed() != 1 {
		t.Fatal(rows, err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{SQL: p.sql, Columns: columns})
	payload, err := ResourcePlanCagingHistoryJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || !strings.Contains(string(payload), `"complete":true`) || !strings.Contains(string(payload), `"rows":[]`) || state.Closed() != 1 {
		t.Fatalf("%s %v closed=%d", payload, err, state.Closed())
	}
}
