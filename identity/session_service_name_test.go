package identity

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"reflect"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func TestSessionServiceNameSelectsDocumentedReleases(t *testing.T) {
	const wantSQL = "SELECT SYS_CONTEXT('USERENV','SERVICE_NAME') AS SERVICE_NAME FROM DUAL"
	for _, version := range []string{"10.1.0.5.0", "10.2.0.1.0", "10.2.0.5.0", "11.1.0.7.0", "11.2.0.4.0",
		"12.1.0.1.0", "12.1.0.2.0", "12.2.0.1.0", "18.4.0.0.0", "19.3.0.0.0", "19.33.0.1.0",
		"21.3.0.0.0", "23.2.0.0.0", "23.9.0.25.07", "23.26.4.0.0"} {
		statement, args, err := SessionServiceNameStatement(SessionServiceNameOptions{OracleVersion: version})
		if err != nil || statement != wantSQL || len(args) != 0 {
			t.Errorf("%s: statement=%q args=%v err=%v", version, statement, args, err)
		}
	}
	reader := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
		t.Fatal("unsupported release issued SQL")
		return session.Result{}, nil
	})
	for _, version := range []string{"", "9.2.0.8.0", "10", "10.3.0.0.0", "23ai", "26.1"} {
		options := SessionServiceNameOptions{OracleVersion: version}
		if sql, args, err := SessionServiceNameStatement(options); sql != "" || args != nil || !errors.Is(err, ErrUnsupportedVersion) {
			t.Errorf("%s: statement=%q args=%v err=%v", version, sql, args, err)
		}
		request := SessionServiceNameRequest{Options: options, Reference: coreReference(t)}
		if _, err := ReadSessionServiceName(t.Context(), reader, request); !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("%s: %v", version, err)
		}
	}
}

func TestSessionServiceNameReadPreservesScopeAndNull(t *testing.T) {
	options := SessionServiceNameOptions{OracleVersion: "19.33.0.1.0"}
	request := SessionServiceNameRequest{Options: options, Reference: coreReference(t)}
	columns := []string{"SERVICE_NAME"}
	for _, value := range []session.Value{{Text: " MixedCase.Public.Example "}, {Null: true}} {
		result := session.Result{Columns: columns, Rows: [][]session.Value{{value}}}
		reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
			if stmt.Text != sessionServiceNameSQL || stmt.Reference != request.Reference || len(stmt.Args) != 0 {
				t.Fatal(stmt)
			}
			return result, nil
		})
		got, err := ReadSessionServiceName(t.Context(), reader, request)
		if err != nil || !got.Provenance.Complete || got.Provenance.OracleMajor != 19 ||
			got.Provenance.Source != "SYS_CONTEXT(USERENV.SERVICE_NAME)" || got.Provenance.Scope != "executing_session_service_name" ||
			!reflect.DeepEqual(got.Rows, []SessionServiceNameRow{{ServiceName: value}}) {
			t.Fatal(got, err)
		}
	}
	empty, err := DecodeSessionServiceName(session.Result{Columns: columns}, options)
	if err != nil || empty.Rows == nil || len(empty.Rows) != 0 || empty.Provenance.Complete {
		t.Fatal(empty, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	reader := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return session.Result{Columns: columns, Rows: [][]session.Value{{{Text: "no successful prefix"}}}}, nil
	})
	if got, err := ReadSessionServiceName(ctx, reader, request); got.Rows != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(got, err)
	}
}

func TestSessionServiceNameNativeRowsAndJSON(t *testing.T) {
	options := SessionServiceNameOptions{OracleVersion: "23.26.4.0.0"}
	step := testsql.Step{SQL: sessionServiceNameSQL, Columns: []string{"SERVICE_NAME"}, Values: [][]driver.Value{{nil}}}
	db, state := testsql.New(t, step)
	spy := &datasetSpy{db: db}
	cursor, err := SessionServiceNameRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	var value sql.NullString
	if err := cursor.Scan(&value); err != nil || value.Valid {
		t.Fatal(value, err)
	}
	if err := cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}

	db, state = testsql.New(t, step)
	payload, err := SessionServiceNameJSON(t.Context(), db, options, rowset.Limits{})
	var envelope struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       rowset.Table      `json:"data"`
	}
	if err != nil || json.Unmarshal(payload, &envelope) != nil || !envelope.Provenance.Complete ||
		!reflect.DeepEqual(envelope.Data.Rows, [][]any{{nil}}) || state.Closed() != 1 {
		t.Fatal(string(payload), err, state.Closed())
	}

	step.Values = [][]driver.Value{{"one"}, {"two"}}
	db, state = testsql.New(t, step)
	if payload, err := SessionServiceNameJSON(t.Context(), db, options, rowset.Limits{}); payload != nil ||
		!errors.Is(err, ErrInvalidEvidence) || state.Closed() != 1 {
		t.Fatal(string(payload), err, state.Closed())
	}
}
