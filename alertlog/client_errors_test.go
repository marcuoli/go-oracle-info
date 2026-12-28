package alertlog

import (
	"context"
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

var clientErrorColumns = []string{"ERROR_NUM", "ERROR_TIME_UTC", "CON_ID"}

func reviewedClientErrors() ClientErrorsOptions {
	return ClientErrorsOptions{
		OracleVersion: "19.33.0.1.0", Profile: ClientErrorsServerlessOLTPAdmin,
		ContainerID: 62, WindowSeconds: 604800, Limit: 20,
	}
}

func TestClientErrorsValidatesBoundsAndAdmittedScope(t *testing.T) {
	options := reviewedClientErrors()
	query, args, err := ClientErrorsStatement(options)
	if err != nil || !reflect.DeepEqual(args, []any{int64(62), int64(604800), 20}) ||
		!strings.Contains(query, "CON_ID = :1 AND CON_ID = TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))") ||
		!strings.Contains(query, "WHERE ROWNUM <= :3 ORDER BY sample.ERROR_TIME DESC NULLS LAST") ||
		!strings.Contains(query, "CASE WHEN sample.ERROR_TIME IS NULL THEN NULL ELSE") ||
		!strings.Contains(query, "EXTRACT(YEAR FROM CAST(sample.ERROR_TIME AS TIMESTAMP(9)))") ||
		!strings.Contains(query, "FM00D000000000") ||
		!strings.Contains(query, " || 'Z' END AS ERROR_TIME_UTC") ||
		strings.Contains(query, "SYS_EXTRACT_UTC(sample.ERROR_TIME)") {
		t.Fatal(query, args, err)
	}
	for _, privateField := range []string{"ERROR_MESSAGE", "USERNAME", "SQLID", "SERIAL#", "SID", "ACTION", "MODULE"} {
		if strings.Contains(query, privateField) {
			t.Fatal("unexpected projection field", privateField)
		}
	}
	ref, _ := reference.NewReference("unit", "alertlog", "ClientErrors", 1)
	reader := apiReader(func(context.Context, session.Statement) (session.Result, error) {
		t.Fatal("unqualified input dispatched SQL")
		return session.Result{}, nil
	})
	for _, version := range []string{"", "9.2.0.8.0", "10.1.0.5.0", "10.2.0.5.0", "11.1.0.7.0",
		"11.2.0.4.0", "12.1.0.2.0", "12.2.0.1.0", "18.4.0.0.0",
		"21.3.0.0.0", "23.9.0.25.07", "26ai"} {
		invalid := options
		invalid.OracleVersion = version
		if sql, args, err := ClientErrorsStatement(invalid); sql != "" || args != nil || !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatal(version, sql, args, err)
		}
		if _, err := ReadClientErrors(t.Context(), reader, ClientErrorsRequest{Options: invalid, Reference: ref}); !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatal(version, err)
		}
	}
	options.Profile = ""
	if _, err := ReadClientErrors(t.Context(), reader, ClientErrorsRequest{Options: options, Reference: ref}); !errors.Is(err, ErrUnsupportedClientErrorsProfile) {
		t.Fatal(err)
	}
	options = reviewedClientErrors()
	for _, invalid := range []ClientErrorsOptions{
		{options.OracleVersion, options.Profile, 2, 60, 1},
		{options.OracleVersion, options.Profile, 62, 604801, 1},
		{options.OracleVersion, options.Profile, 62, 60, 1001},
		{options.OracleVersion, options.Profile, 62, 0, 0},
	} {
		if _, err := ReadClientErrors(t.Context(), reader, ClientErrorsRequest{Options: invalid, Reference: ref}); !errors.Is(err, ErrInvalidRequest) {
			t.Fatal(invalid, err)
		}
	}
}

func TestClientErrorsServiceFamiliesDispatchBoundedRead(t *testing.T) {
	ref, err := reference.NewReference("unit", "alertlog", "ClientErrors", 1)
	if err != nil {
		t.Fatal(err)
	}
	denied := errors.New("ORA-01031: insufficient privileges")
	for _, tc := range []struct {
		version string
		major   int
	}{
		{"19.32.0.0.0", 19}, {"19.33.0.1.0", 19}, {"23.26.4.1.0", 23}, {"23.26.99.0.0", 23},
	} {
		t.Run(tc.version, func(t *testing.T) {
			o := reviewedClientErrors()
			o.OracleVersion = tc.version
			req := ClientErrorsRequest{Options: o, Reference: ref}
			calls := 0
			reader := apiReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
				calls++
				if stmt.Text != clientErrorsSQL || stmt.Reference != ref ||
					!reflect.DeepEqual(stmt.Args, []any{int64(62), int64(604800), 20}) {
					t.Fatal("unexpected statement", stmt)
				}
				if calls == 1 {
					return session.Result{}, denied
				}
				return session.Result{Columns: clientErrorColumns}, nil
			})
			got, err := ReadClientErrors(t.Context(), reader, req)
			if calls != 1 || !errors.Is(err, denied) || got.Rows != nil {
				t.Fatalf("calls=%d, result=%+v, error=%v", calls, got, err)
			}
			got, err = ReadClientErrors(t.Context(), reader, req)
			if calls != 2 || err != nil || !got.Provenance.Complete || got.Provenance.OracleMajor != tc.major ||
				got.Provenance.OracleVersion != tc.version || got.Rows == nil || len(got.Rows) != 0 {
				t.Fatalf("calls=%d, result=%+v, error=%v", calls, got, err)
			}
		})
	}
}

func TestClientErrorsPreserveUTCNullAndSourceOrder(t *testing.T) {
	o := reviewedClientErrors()
	newest := session.Value{Text: "2026-11-29T03:00:01.000000009Z"}
	older := session.Value{Text: "2026-11-29T03:00:01.000000001Z"}
	null := session.Value{Null: true}
	id := session.Value{Text: "62"}
	valid := session.Result{Columns: clientErrorColumns, Rows: [][]session.Value{
		{null, newest, id}, {{Text: "-942"}, older, id}, {null, null, id},
	}}
	r, err := DecodeClientErrors(valid, o)
	want := []ClientError{
		{ErrorNumber: null, ErrorTimeUTC: newest, ContainerID: id},
		{ErrorNumber: session.Value{Text: "-942"}, ErrorTimeUTC: older, ContainerID: id},
		{ErrorNumber: null, ErrorTimeUTC: null, ContainerID: id},
	}
	if err != nil || !reflect.DeepEqual(r.Rows, want) || r.Provenance.OracleVersion != o.OracleVersion ||
		r.Provenance.ContainerID != 62 || r.Provenance.Complete {
		t.Fatal(r, err)
	}
	for _, rows := range [][][]session.Value{
		{{null, older, id}, {null, newest, id}},
		{{null, null, id}, {null, newest, id}},
		{{null, {Text: "2026-11-29T03:00:01.1Z"}, id}},
		{{null, {Text: "2026-11-29T3:00:01.000000009Z"}, id}},
		{{null, {Text: "2026-11-29T03:00:01,000000009Z"}, id}},
		{{null, newest, {Text: "63"}}},
		{{null, newest, null}},
		{{{Text: "9.42"}, newest, id}},
	} {
		r, err := DecodeClientErrors(session.Result{Columns: clientErrorColumns, Rows: rows}, o)
		if r.Rows != nil || !errors.Is(err, ErrInvalidEvidence) {
			t.Fatal(r, err)
		}
	}
	ref, _ := reference.NewReference("unit", "alertlog", "ClientErrors", 1)
	reader := apiReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		if stmt.Text != clientErrorsSQL || stmt.Reference != ref {
			t.Fatal(stmt)
		}
		return session.Result{Columns: clientErrorColumns}, nil
	})
	empty, err := ReadClientErrors(t.Context(), reader, ClientErrorsRequest{Options: o, Reference: ref})
	if err != nil || !empty.Provenance.Complete || empty.Rows == nil || len(empty.Rows) != 0 {
		t.Fatal(empty, err)
	}
}

func TestClientErrorsBorrowedCursorAndAtomicJSON(t *testing.T) {
	o := reviewedClientErrors()
	step := testsql.Step{SQL: clientErrorsSQL, Columns: clientErrorColumns,
		Values: [][]driver.Value{{nil, "2026-11-29T03:00:01.000000009Z", "62"}}}
	db, state := testsql.New(t, step)
	spy := &apiSpy{db: db}
	rows, err := ClientErrorsRows(t.Context(), spy, o)
	if err != nil || rows != spy.last || state.Closed() != 0 || !rows.Next() {
		t.Fatal(rows, err, state.Closed())
	}
	if err := rows.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}

	db, state = testsql.New(t, step)
	data, err := ClientErrorsJSON(t.Context(), db, o, rowset.Limits{})
	var payload struct {
		Provenance ClientErrorsProvenance `json:"provenance"`
		Data       rowset.Table           `json:"data"`
	}
	if err != nil || json.Unmarshal(data, &payload) != nil || !payload.Provenance.Complete ||
		payload.Provenance.OracleVersion != "19.33.0.1.0" || payload.Provenance.ContainerID != 62 ||
		!reflect.DeepEqual(payload.Data.Rows, [][]any{{nil, "2026-11-29T03:00:01.000000009Z", "62"}}) || state.Closed() != 1 {
		t.Fatal(string(data), err)
	}

	denied := errors.New("fixture denied source access")
	for _, failure := range []struct {
		step testsql.Step
		want error
	}{
		{testsql.Step{SQL: clientErrorsSQL, QueryErr: denied}, denied},
		{testsql.Step{SQL: clientErrorsSQL, Columns: step.Columns, Values: step.Values, NextErr: context.DeadlineExceeded}, context.DeadlineExceeded},
		{testsql.Step{SQL: clientErrorsSQL, Columns: step.Columns, Values: step.Values, CloseErr: context.Canceled}, context.Canceled},
	} {
		db, _ := testsql.New(t, failure.step)
		data, err := ClientErrorsJSON(t.Context(), db, o, rowset.Limits{})
		if data != nil || !errors.Is(err, failure.want) {
			t.Fatal(string(data), err)
		}
	}
}
