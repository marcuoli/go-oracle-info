package performance

import (
	"context"
	"database/sql/driver"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestGlobalTracedSessionsVersionSelection(t *testing.T) {
	for _, tc := range []struct {
		version   string
		supported bool
		container bool
	}{
		{"9.2.0.8.0", false, false}, {"10.1.0.5.0", false, false},
		{"10.2.0.5.0", true, false}, {"11.1.0.7.0", true, false}, {"11.2.0.4.0", true, false},
		{"12.1.0.2.0", true, true}, {"12.2.0.1.0", true, true}, {"18.4.0.0.0", true, true},
		{"19.3.0.0.0", true, true}, {"21.3.0.0.0", true, true}, {"23.9.0.0.0", true, true},
		{"23.26.1.0.0", true, true}, {"26.0.0.0.0", false, false},
	} {
		t.Run(tc.version, func(t *testing.T) {
			sql, err := GlobalTracedSessionsStatement(GlobalTracedSessionsOptions{OracleVersion: tc.version})
			if !tc.supported {
				if sql != "" || !errors.Is(err, ErrUnsupportedVersion) {
					t.Fatalf("unsupported versions should select no source: %s %v", sql, err)
				}
				return
			}
			if err != nil || strings.Count(sql, "GV$SESSION") != 1 ||
				!strings.Contains(sql, "ROW_NUMBER() OVER (PARTITION BY v.INST_ID") ||
				!strings.Contains(sql, "WHERE s.SQL_TRACE = 'ENABLED' OR s.MEMBER_RANK = 1") ||
				strings.Contains(sql, "AS SOURCE_CON_ID") != tc.container ||
				strings.Contains(sql, "OR v.CON_ID = TO_NUMBER(SYS_CONTEXT('USERENV', 'CON_ID'))") != tc.container ||
				strings.Contains(sql, "SQL_TEXT") || strings.Contains(sql, "TRACEFILE") {
				t.Fatalf("unexpected global selection: %s %v", sql, err)
			}
		})
	}
}

func TestGlobalTracedSessionsObservation(t *testing.T) {
	options := GlobalTracedSessionsOptions{OracleVersion: "19.3.0.0.0"}
	ref, err := reference.NewReference("unit", "performance", "GlobalTracedSessions", 1)
	if err != nil {
		t.Fatal(err)
	}
	request := GlobalTracedSessionsRequest{Options: options, Reference: ref}
	columns := []string{"INST_ID", "SOURCE_INST_ID", "ROW_KIND", "SID", "SERIAL_NUMBER", "USERNAME", "SQL_TRACE", "SQL_TRACE_WAITS", "SQL_TRACE_BINDS", "CON_ID", "SOURCE_CON_ID"}
	nilValue := session.Value{Null: true}
	member := []session.Value{{Text: "1"}, {Text: "1"}, {Text: "MEMBER"}, nilValue, nilValue, nilValue, nilValue, nilValue, nilValue, nilValue, {Text: "3"}}
	traced := []session.Value{{Text: "2"}, {Text: "1"}, {Text: "TRACED"}, {Text: "42"}, {Text: "190817292"}, nilValue, {Text: "ENABLED"}, {Text: "TRUE"}, nilValue, {Text: "3"}, {Text: "3"}}
	query, _ := GlobalTracedSessionsStatement(options)
	facts, err := ReadGlobalTracedSessions(t.Context(), apiReader(func(_ context.Context, s session.Statement) (session.Result, error) {
		if s.Text != query || s.Reference != ref || len(s.Args) != 0 {
			t.Fatalf("unexpected read: %+v", s)
		}
		return session.Result{Columns: columns, Rows: [][]session.Value{member, traced}}, nil
	}), request)
	if err != nil || !facts.Provenance.Complete || facts.Provenance.Source != "GV$SESSION" ||
		len(facts.Rows) != 1 || len(facts.ObservedInstanceIDs) != 2 {
		t.Fatalf("unexpected global observation: %+v %v", facts, err)
	}
	if facts.SourceInstanceID.Text != "1" || facts.SourceContainerID.Text != "3" ||
		facts.ObservedInstanceIDs[0].Text != "1" || facts.ObservedInstanceIDs[1].Text != "2" ||
		facts.Rows[0].SerialNumber.Text != "190817292" || !facts.Rows[0].Username.Null || !facts.Rows[0].SQLTraceBinds.Null {
		t.Fatalf("lost observer, member, or exact trace values: %+v", facts)
	}
	secondWitness := append([]session.Value(nil), member...)
	secondWitness[0].Text = "2"
	empty, err := DecodeGlobalTracedSessions(session.Result{Columns: columns, Rows: [][]session.Value{member, secondWitness}}, options)
	if err != nil || empty.Provenance.Complete || len(empty.ObservedInstanceIDs) != 2 || len(empty.Rows) != 0 {
		t.Fatalf("zero enabled rows lost member coverage: %+v %v", empty, err)
	}
	invisible, err := DecodeGlobalTracedSessions(session.Result{Columns: columns}, options)
	if err != nil || invisible.SourceInstanceID != nil || invisible.SourceContainerID != nil || len(invisible.ObservedInstanceIDs) != 0 {
		t.Fatalf("no visible rows fabricated scope: %+v %v", invisible, err)
	}
	for _, tc := range []struct {
		name  string
		row   []session.Value
		index int
		value session.Value
	}{
		{"witness private identity", member, 3, session.Value{Text: "42"}},
		{"witness trace flag", member, 6, session.Value{Text: "DISABLED"}},
		{"witness PDB row identity", member, 9, session.Value{Text: "3"}},
		{"zero member", traced, 0, session.Value{Text: "0"}},
		{"wrong PDB", traced, 9, session.Value{Text: "5"}},
		{"different observer member", traced, 1, session.Value{Text: "2"}},
		{"different observer container", traced, 10, session.Value{Text: "5"}},
		{"same member as witness", traced, 0, session.Value{Text: "1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := append([]session.Value(nil), tc.row...)
			bad[tc.index] = tc.value
			value, err := DecodeGlobalTracedSessions(session.Result{Columns: columns, Rows: [][]session.Value{member, bad}}, options)
			if !errors.Is(err, ErrInvalidEvidence) || value.Rows != nil || value.ObservedInstanceIDs != nil {
				t.Fatalf("invalid late evidence escaped: %+v %v", value, err)
			}
		})
	}
	ctx, cancel := context.WithCancel(t.Context())
	result, err := ReadGlobalTracedSessions(ctx, apiReader(func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return session.Result{Columns: columns, Rows: [][]session.Value{member}}, nil
	}), request)
	defer cancel()
	if !errors.Is(err, context.Canceled) || result.ObservedInstanceIDs != nil {
		t.Fatalf("cancellation published evidence: %+v %v", result, err)
	}
}

func TestGlobalTracedSessionsNativeCursorAndJSON(t *testing.T) {
	options := GlobalTracedSessionsOptions{OracleVersion: "23.26.1.0.0"}
	columns := []string{"INST_ID", "SOURCE_INST_ID", "ROW_KIND", "SID", "SERIAL_NUMBER", "USERNAME", "SQL_TRACE", "SQL_TRACE_WAITS", "SQL_TRACE_BINDS", "CON_ID", "SOURCE_CON_ID"}
	witness := []driver.Value{"1", "1", "MEMBER", nil, nil, nil, nil, nil, nil, nil, "3"}
	traced := []driver.Value{"2", "1", "TRACED", "5", "123", nil, "ENABLED", nil, nil, "3", "3"}
	db, state := testsql.New(t, testsql.Step{Columns: columns, Values: [][]driver.Value{witness, traced}})
	spy := &apiSpy{db: db}
	rows, err := GlobalTracedSessionsRows(t.Context(), spy, options)
	if err != nil || rows != spy.last || !rows.Next() || state.Closed() != 0 {
		t.Fatal(rows, err)
	}
	if err = rows.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: columns, Values: [][]driver.Value{witness, traced}})
	raw, err := GlobalTracedSessionsJSON(t.Context(), db, options, rowset.Limits{})
	var envelope struct {
		Provenance Provenance `json:"provenance"`
		Data       struct {
			Rows [][]jsontext.Value `json:"rows"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(raw, &envelope) != nil || state.Closed() != 1 ||
		!envelope.Provenance.Complete || len(envelope.Data.Rows) != 2 ||
		string(envelope.Data.Rows[0][2]) != "\"MEMBER\"" || string(envelope.Data.Rows[0][3]) != "null" {
		t.Fatalf("wrong member JSON %s %v", raw, err)
	}

	bad := append([]driver.Value(nil), traced...)
	bad[9] = "4"
	db, state = testsql.New(t, testsql.Step{Columns: columns, Values: [][]driver.Value{witness, bad}})
	raw, err = GlobalTracedSessionsJSON(t.Context(), db, options, rowset.Limits{})
	if err == nil || raw != nil || state.Closed() != 1 {
		t.Fatalf("late scope error emitted JSON %s %v", raw, err)
	}
}
