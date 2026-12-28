package identity

import (
	"context"
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestSessionAuthenticationShapeAndSelectedSource(t *testing.T) {
	options := SessionAuthenticationOptions{OracleMajor: 19}
	ref, err := reference.NewReference("unit", "identity", "session_authentication", 1)
	if err != nil {
		t.Fatal(err)
	}
	sql, args, err := SessionAuthenticationStatement(options)
	if err != nil || len(args) != 0 {
		t.Fatalf("unexpected selection: %v", err)
	}
	cols := []string{"SESSION_USER", "AUTHENTICATED_IDENTITY", "AUTHENTICATION_METHOD", "CURRENT_SCHEMA", "PROXY_USER", "ISDBA"}
	if !strings.HasSuffix(sql, "FROM SYS.DUAL") {
		t.Fatal("authentication context must read from Oracle-owned DUAL")
	}
	for _, col := range cols {
		if !strings.Contains(sql, "SYS_CONTEXT('USERENV','"+col+"') AS "+col) {
			t.Fatalf("missing exact context alias %s", col)
		}
	}
	row := []session.Value{{Text: "SYS"}, {Text: "ExamplePrincipal"}, {Text: "PASSWORD"}, {Text: "Mixed Case"}, {Null: true}, {Text: "TRUE"}}
	input := session.Result{Columns: cols, Rows: [][]session.Value{row}}
	calls := 0
	reader := datasetTestReader(func(_ context.Context, statement session.Statement) (session.Result, error) {
		calls++
		if statement.Text != sql || statement.Reference != ref || len(statement.Args) != 0 {
			t.Fatal("unexpected admitted statement")
		}
		return input, nil
	})
	facts, err := ReadSessionAuthentication(t.Context(), reader, SessionAuthenticationRequest{Options: options, Reference: ref})
	if err != nil || calls != 1 || !facts.Provenance.Complete || len(facts.Rows) != 1 {
		t.Fatalf("incomplete read: %v", err)
	}
	got := facts.Rows[0]
	if got.SessionUser != row[0] || got.AuthenticatedIdentity != row[1] || got.AuthenticationMethod != row[2] ||
		got.CurrentSchema != row[3] || got.ProxyUser != row[4] || got.IsDBA != row[5] {
		t.Fatal("session context changed")
	}
	for _, major := range []int{11, 12, 18, 21, 23} {
		out, err := ReadSessionAuthentication(t.Context(), reader, SessionAuthenticationRequest{Options: SessionAuthenticationOptions{OracleMajor: major}, Reference: ref})
		if err != nil || !out.Provenance.Complete || out.Provenance.OracleMajor != major || len(out.Rows) != 1 || out.Rows[0] != got {
			t.Fatalf("failed admitted release %d: %+v, %v", major, out, err)
		}
	}
	version := "10.2.0.1.0"
	legacySQL, legacyArgs, err := SessionAuthenticationStatementForRelease(version)
	if err != nil || legacySQL != sql || len(legacyArgs) != 0 {
		t.Fatalf("10.2 projection changed: %v", err)
	}
	legacy, err := ReadSessionAuthenticationForRelease(t.Context(), reader, version, ref)
	if err != nil || !legacy.Provenance.Complete || legacy.Provenance.OracleMajor != 10 || len(legacy.Rows) != 1 || legacy.Rows[0] != got {
		t.Fatalf("10.2 read changed: %+v, %v", legacy, err)
	}
	for _, version := range []string{"9.2.0.8.0", "10.1.0.5.0", "10", "10.2x"} {
		out, err := ReadSessionAuthenticationForRelease(t.Context(), reader, version, ref)
		if !errors.Is(err, ErrUnsupportedVersion) || out.Rows != nil || calls != 7 {
			t.Fatalf("unexpected execution for version %q: %v", version, err)
		}
	}
	if calls != 7 {
		t.Fatalf("expected one statement per admitted release, got %d", calls)
	}
	for _, major := range []int{0, 9, 10, 26, 27} {
		out, err := ReadSessionAuthentication(t.Context(), reader, SessionAuthenticationRequest{Options: SessionAuthenticationOptions{OracleMajor: major}, Reference: ref})
		if !errors.Is(err, ErrUnsupportedVersion) || out.Rows != nil || calls != 7 {
			t.Fatalf("unexpected execution for major %d: %v", major, err)
		}
	}
	empty, err := DecodeSessionAuthentication(session.Result{Columns: cols}, options)
	if err != nil || len(empty.Rows) != 0 || empty.Provenance.Complete {
		t.Fatal("empty result is not a complete transport observation")
	}
	for _, malformed := range []session.Result{
		{Columns: cols[:len(cols)-1], Rows: [][]session.Value{row}},
		{Columns: cols, Rows: [][]session.Value{row[:len(row)-1]}},
		{Columns: cols, Rows: [][]session.Value{row, row}},
	} {
		out, err := DecodeSessionAuthentication(malformed, options)
		if !errors.Is(err, ErrInvalidEvidence) || out.Rows != nil {
			t.Fatal("malformed result escaped validation", err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader = func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return input, nil
	}
	if out, err := ReadSessionAuthentication(ctx, reader, SessionAuthenticationRequest{Options: options, Reference: ref}); !errors.Is(err, context.Canceled) || out.Rows != nil {
		t.Fatal("cancelled source produced data", err)
	}
}

func TestSessionAuthenticationNativeCursorAndBoundedJSON(t *testing.T) {
	ctx := t.Context()
	options := SessionAuthenticationOptions{OracleMajor: 19}
	cols := []string{"SESSION_USER", "AUTHENTICATED_IDENTITY", "AUTHENTICATION_METHOD", "CURRENT_SCHEMA", "PROXY_USER", "ISDBA"}
	values := [][]driver.Value{{"SYS", "ExamplePrincipal", "PASSWORD", "Mixed Case", nil, "TRUE"}}
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: values})
	spy := &datasetSpy{db: db}
	rows, err := SessionAuthenticationRows(ctx, spy, options)
	if err != nil || rows != spy.last || state.Closed() != 0 || !rows.Next() {
		t.Fatalf("borrowed cursor ownership failed: %v", err)
	}
	if err = rows.Close(); err != nil || state.Closed() != 1 {
		t.Fatalf("caller closure failed: %v", err)
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: values})
	payload, err := SessionAuthenticationJSON(ctx, db, options, rowset.Limits{})
	var parsed struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Rows [][]any `json:"rows"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(payload, &parsed) != nil || state.Closed() != 1 || !parsed.Provenance.Complete || len(parsed.Data.Rows) != 1 ||
		len(parsed.Data.Rows[0]) != 6 || parsed.Data.Rows[0][1] != "ExamplePrincipal" || parsed.Data.Rows[0][4] != nil {
		t.Fatalf("bounded JSON changed context or ownership: %v", err)
	}
	for _, tc := range []struct {
		name   string
		input  testsql.Step
		limits rowset.Limits
		want   error
	}{
		{"terminal", testsql.Step{Columns: cols, Values: values, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded},
		{"close", testsql.Step{Columns: cols, Values: values, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded},
		{"budget", testsql.Step{Columns: cols, Values: values}, rowset.Limits{MaxBytes: 12}, rowset.ErrCapacity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, _ := testsql.New(t, tc.input)
			payload, err := SessionAuthenticationJSON(t.Context(), db, options, tc.limits)
			if !errors.Is(err, tc.want) || payload != nil {
				t.Fatal("failed cursor published partial JSON", err)
			}
		})
	}
}
