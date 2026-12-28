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

func TestTracedSessionsVersionSelection(t *testing.T) {
	for _, tc := range []struct {
		version string
		support bool
		pdb     bool
	}{
		{"9.2.0.8.0", false, false}, {"10.1.0.5.0", false, false},
		{"10.2.0.5.0", true, false}, {"11.1.0.7.0", true, false}, {"11.2.0.4.0", true, false},
		{"12.1.0.2.0", true, true}, {"12.2.0.1.0", true, true}, {"18.4.0.0.0", true, true},
		{"19.32.0.0.0", true, true}, {"21.3.0.0.0", true, true}, {"23.9.0.0.0", true, true},
		{"23.26.1.0.0", true, true}, {"26.0.0.0.0", false, false},
		{"19c", false, false}, {"12.9", false, false},
	} {
		t.Run(tc.version, func(t *testing.T) {
			options := TracedSessionsOptions{OracleVersion: tc.version}
			query, err := TracedSessionsStatement(options)
			if !tc.support {
				if query != "" || !errors.Is(err, ErrUnsupportedVersion) {
					t.Fatalf("unsupported release selected %q (%v)", query, err)
				}
				return
			}
			if err != nil || !strings.Contains(query, "FROM V$SESSION s WHERE s.SQL_TRACE = 'ENABLED'") ||
				strings.Contains(query, "AS SOURCE_CON_ID") != tc.pdb ||
				strings.Contains(query, "s.CON_ID = TO_NUMBER(SYS_CONTEXT('USERENV', 'CON_ID'))") != tc.pdb {
				t.Fatalf("wrong statement %q (%v)", query, err)
			}
		})
	}
}

func TestTracedSessionsObservation(t *testing.T) {
	options := TracedSessionsOptions{OracleVersion: "19.32.0.0.0"}
	ref, _ := reference.NewReference("unit", "performance", "TracedSessions", 1)
	request := TracedSessionsRequest{Options: options, Reference: ref}
	columns := []string{"INST_ID", "SID", "SERIAL_NUMBER", "USERNAME", "SQL_TRACE", "SQL_TRACE_WAITS", "SQL_TRACE_BINDS", "CON_ID", "SOURCE_CON_ID"}
	row := []session.Value{{Text: "2"}, {Text: "4"}, {Text: "123"}, {Null: true}, {Text: "ENABLED"}, {Text: "TRUE"}, {Null: true}, {Text: "3"}, {Text: "3"}}
	input := session.Result{Columns: columns, Rows: [][]session.Value{row}}
	query, _ := TracedSessionsStatement(options)
	reader := apiReader(func(_ context.Context, s session.Statement) (session.Result, error) {
		if s.Reference != ref || s.Text != query || len(s.Args) != 0 {
			t.Fatalf("wrong statement: %+v", s)
		}
		return input, nil
	})
	got, err := ReadTracedSessions(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || got.Provenance.Source != "V$SESSION" || len(got.Rows) != 1 {
		t.Fatalf("unexpected result %+v (%v)", got, err)
	}
	if r := got.Rows[0]; r.InstanceID.Text != "2" || !r.Username.Null || !r.SQLTraceBinds.Null ||
		r.SQLTraceWaits.Text != "TRUE" || r.ContainerID.Text != "3" || r.SourceContainerID.Text != "3" {
		t.Fatalf("lost original values: %+v", r)
	}
	for _, tc := range []struct {
		name  string
		index int
		value session.Value
	}{
		{"another instance", 0, session.Value{Text: "1"}},
		{"invalid instance", 0, session.Value{Text: "00"}},
		{"negative SID", 1, session.Value{Text: "-1"}},
		{"NULL serial", 2, session.Value{Null: true}},
		{"disabled row", 4, session.Value{Text: "DISABLED"}},
		{"wrong PDB", 7, session.Value{Text: "4"}},
		{"mixed observer", 8, session.Value{Text: "1"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := append([]session.Value(nil), row...)
			bad[tc.index] = tc.value
			decoded, err := DecodeTracedSessions(session.Result{Columns: columns, Rows: [][]session.Value{row, bad}}, options)
			if !errors.Is(err, ErrInvalidEvidence) || decoded.Rows != nil {
				t.Fatalf("partial or invalid result %+v (%v)", decoded, err)
			}
		})
	}
	root := append([]session.Value(nil), row...)
	root[8].Text = "1"
	control, err := DecodeTracedSessions(session.Result{Columns: columns, Rows: [][]session.Value{root}}, options)
	if err != nil || control.Provenance.Complete || len(control.Rows) != 1 || control.Rows[0].SourceContainerID.Text != "1" {
		t.Fatalf("root controls %+v (%v)", control, err)
	}
	legacy, err := DecodeTracedSessions(session.Result{Columns: columns[:7], Rows: [][]session.Value{row[:7]}},
		TracedSessionsOptions{OracleVersion: "10.2.0.5.0"})
	if err != nil || len(legacy.Rows) != 1 || legacy.Rows[0].ContainerID != nil || legacy.Rows[0].SourceContainerID != nil {
		t.Fatalf("legacy projection %+v (%v)", legacy, err)
	}
	empty := apiReader(func(context.Context, session.Statement) (session.Result, error) {
		return session.Result{Columns: columns}, nil
	})
	got, err = ReadTracedSessions(t.Context(), empty, request)
	if err != nil || !got.Provenance.Complete || got.Rows == nil || len(got.Rows) != 0 {
		t.Fatalf("empty result %+v (%v)", got, err)
	}
	cause := errors.New("denied")
	failed := apiReader(func(context.Context, session.Statement) (session.Result, error) { return input, cause })
	got, err = ReadTracedSessions(t.Context(), failed, request)
	if !errors.Is(err, cause) || got.Rows != nil || got.Provenance.Complete {
		t.Fatalf("failed acquisition %+v (%v)", got, err)
	}
	request.Options.OracleVersion = "10.1.0.5.0"
	_, err = ReadTracedSessions(t.Context(), apiReader(func(context.Context, session.Statement) (session.Result, error) {
		t.Fatal("unsupported source executed a query")
		return session.Result{}, nil
	}), request)
	if !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("unexpected unsupported error: %v", err)
	}
}

func TestTracedSessionsNativeCursorAndJSON(t *testing.T) {
	options := TracedSessionsOptions{OracleVersion: "23.26.1.0.0"}
	columns := []string{"INST_ID", "SID", "SERIAL_NUMBER", "USERNAME", "SQL_TRACE", "SQL_TRACE_WAITS", "SQL_TRACE_BINDS", "CON_ID", "SOURCE_CON_ID"}
	values := []driver.Value{"1", "4", "123", nil, "ENABLED", "TRUE", nil, "3", "3"}
	db, state := testsql.New(t, testsql.Step{Columns: columns, Values: [][]driver.Value{values}})
	spy := &apiSpy{db: db}
	rows, err := TracedSessionsRows(t.Context(), spy, options)
	if err != nil || rows != spy.last || !rows.Next() || state.Closed() != 0 {
		t.Fatal(rows, err)
	}
	if err = rows.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}

	db, state = testsql.New(t, testsql.Step{Columns: columns, Values: [][]driver.Value{values}})
	data, err := TracedSessionsJSON(t.Context(), db, options, rowset.Limits{})
	var envelope struct {
		Provenance Provenance `json:"provenance"`
		Data       struct {
			Rows [][]jsontext.Value `json:"rows"`
		} `json:"data"`
	}
	decodeErr := json.Unmarshal(data, &envelope)
	if err != nil || decodeErr != nil || state.Closed() != 1 || !envelope.Provenance.Complete ||
		len(envelope.Data.Rows) != 1 || len(envelope.Data.Rows[0]) != len(columns) ||
		string(envelope.Data.Rows[0][3]) != "null" || string(envelope.Data.Rows[0][6]) != "null" {
		t.Fatalf("invalid JSON %s (%v), closed %d", data, err, state.Closed())
	}
	other := append([]driver.Value(nil), values...)
	other[7] = "4"
	db, state = testsql.New(t, testsql.Step{Columns: columns, Values: [][]driver.Value{values, other}})
	data, err = TracedSessionsJSON(t.Context(), db, options, rowset.Limits{})
	if err == nil || data != nil || state.Closed() != 1 {
		t.Fatalf("late mismatch escaped: %s (%v), closed %d", data, err, state.Closed())
	}
}
