package database

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestNLSSessionReleaseSelection(t *testing.T) {
	for _, version := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1", "12.2", "18.0", "19.33", "21.0", "23.9", "23.26.4.1.0"} {
		sql, args, err := NLSSessionStatement(NLSSessionOptions{OracleVersion: version})
		if err != nil || len(args) != 0 || !strings.Contains(sql, "p.PARAMETER AS NAME, p.VALUE AS VALUE") || !strings.Contains(sql, "FROM NLS_SESSION_PARAMETERS p") {
			t.Fatalf("%s: %q, %v, %v", version, sql, args, err)
		}
	}
	for _, version := range []string{"", "9.1", "10.3", "12.3", "20.1", "26.0", "Oracle 26ai"} {
		r := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
			t.Fatal("unsupported release reached reader")
			return session.Result{}, nil
		})
		got, err := ReadNLSSession(t.Context(), r, NLSSessionRequest{Options: NLSSessionOptions{OracleVersion: version}})
		if !errors.Is(err, ErrUnsupportedVersion) || got.Rows != nil {
			t.Fatalf("%s: %+v, %v", version, got, err)
		}
	}
}

func TestNLSSessionTypedEvidence(t *testing.T) {
	options := NLSSessionOptions{OracleVersion: "19.33.0.0.0"}
	ref, _ := reference.NewReference("unit", "database", "NLSSession", 1)
	request := NLSSessionRequest{Options: options, Reference: ref}
	sql, _, _ := NLSSessionStatement(options)
	input := session.Result{Columns: []string{"NAME", "VALUE"}, Rows: [][]session.Value{
		{{Text: "NLS_DATE_FORMAT"}, {Text: "DD-MON-RR"}},
		{{Text: "NLS_SORT"}, {Null: true}},
	}}
	facts, err := DecodeNLSSession(input, options)
	if err != nil || facts.Provenance.Complete || facts.Provenance.Scope != "executing_session_effective_nls_values" ||
		len(facts.Rows) != 2 || facts.Rows[0].Value.Text != "DD-MON-RR" || !facts.Rows[1].Value.Null {
		t.Fatalf("decoded session values %+v, %v", facts, err)
	}
	reader := datasetTestReader(func(_ context.Context, s session.Statement) (session.Result, error) {
		if s.Text != sql || s.Reference != ref || len(s.Args) != 0 {
			t.Fatal("statement changed")
		}
		return input, nil
	})
	facts, err = ReadNLSSession(t.Context(), reader, request)
	if err != nil || !facts.Provenance.Complete || len(facts.Rows) != 2 {
		t.Fatalf("complete read %+v, %v", facts, err)
	}
	input.Rows = nil
	facts, err = ReadNLSSession(t.Context(), reader, request)
	if err != nil || !facts.Provenance.Complete || facts.Rows == nil || len(facts.Rows) != 0 {
		t.Fatalf("complete empty %+v, %v", facts, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = datasetTestReader(func(_ context.Context, _ session.Statement) (session.Result, error) {
		cancel()
		return input, nil
	})
	facts, err = ReadNLSSession(ctx, reader, request)
	if !errors.Is(err, context.Canceled) || facts.Rows != nil || facts.Provenance.Complete {
		t.Fatalf("canceled read leaked evidence %+v, %v", facts, err)
	}
}

func TestNLSSessionCursorAndJSON(t *testing.T) {
	opts := NLSSessionOptions{OracleVersion: "23.26.4.1"}
	sql, _, _ := NLSSessionStatement(opts)
	step := testsql.Step{SQL: sql, Columns: []string{"NAME", "VALUE"},
		Values: [][]driver.Value{{"NLS_NUMERIC_CHARACTERS", ",."}, {"NLS_SORT", nil}}}
	db, st := testsql.New(t, step)
	spy := &datasetSpy{db: db}
	cursor, err := NLSSessionRows(t.Context(), spy, opts)
	if err != nil || cursor != spy.last || st.Closed() != 0 || !cursor.Next() {
		t.Fatalf("cursor not transferred: %v", err)
	}
	if err = cursor.Close(); err != nil || st.Closed() != 1 {
		t.Fatalf("close: %v", err)
	}
	db, st = testsql.New(t, step)
	b, err := NLSSessionJSON(t.Context(), db, opts, rowset.Limits{})
	if err != nil || st.Closed() != 1 || !strings.Contains(string(b), `["NLS_NUMERIC_CHARACTERS",",."],["NLS_SORT",null]`) ||
		!strings.Contains(string(b), `"complete":true`) {
		t.Fatalf("JSON %s, %v", b, err)
	}
	bad := step
	bad.Values = [][]driver.Value{step.Values[0], {nil, "BINARY"}}
	db, st = testsql.New(t, bad)
	b, err = NLSSessionJSON(t.Context(), db, opts, rowset.Limits{})
	if b != nil || !errors.Is(err, ErrInvalidEvidence) || st.Closed() != 1 {
		t.Fatalf("late invalid row leaked evidence: %s, %v", b, err)
	}
	bad = step
	bad.CloseErr = context.Canceled
	db, st = testsql.New(t, bad)
	b, err = NLSSessionJSON(t.Context(), db, opts, rowset.Limits{})
	if b != nil || !errors.Is(err, context.Canceled) || st.Closed() != 1 {
		t.Fatalf("close failure leaked evidence: %s, %v", b, err)
	}
}
