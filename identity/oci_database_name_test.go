package identity

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func TestOCIDatabaseNameSelection(t *testing.T) {
	options := OCIDatabaseNameOptions{OracleVersion: "19.33.0.1.0"}
	statement, args, err := OCIDatabaseNameStatement(options)
	want := "SELECT JSON_VALUE(p.CLOUD_IDENTITY, '$.DATABASE_NAME') AS DATABASE_NAME\nFROM SYS.V_$PDBS p\nWHERE p.CON_ID = TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID')) AND p.CON_ID > 2\n  AND p.OPEN_MODE IN ('READ WRITE', 'READ ONLY', 'READ ONLY WITH APPLY')\n  AND SYS_CONTEXT('USERENV','CLOUD_SERVICE') IN ('DWCS', 'OLTP', 'JDCS')"
	if err != nil || statement != want || len(args) != 0 {
		t.Fatalf("wrong property source: %q, %v, %v", statement, args, err)
	}
	full, _, err := CloudIdentityStatement(CloudIdentityOptions(options))
	if err != nil || !strings.Contains(full, strings.TrimPrefix(strings.SplitN(want, "\n", 2)[0], "SELECT ")) ||
		!strings.HasSuffix(full, strings.SplitN(want, "\n", 2)[1]) {
		t.Fatalf("cloud identity/name source drift: %v", err)
	}
	reader := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
		t.Fatal("unsupported release issued SQL")
		return session.Result{}, nil
	})
	for _, tc := range []struct {
		release string
		major   int
	}{
		{"19.33.0.0.0", 19}, {"19.34.0.1.0", 19}, {"23.26.1.0.0", 23}, {"23.26.4.1.0", 23},
	} {
		p, err := ociDatabaseNamePlan(OCIDatabaseNameOptions{OracleVersion: tc.release})
		if err != nil || p.sql != want || len(p.args) != 0 || p.provenance.OracleMajor != tc.major {
			t.Fatalf("%s: unexpected selector or provenance: %v", tc.release, err)
		}
	}
	for _, version := range []string{"", "9.2.0.8.0", "10.1.0.5.0", "10.2.0.5.0", "11.1.0.7.0", "11.2.0.4.0", "12.1.0.1.0", "12.1.0.2.0", "12.2.0.1.0", "18.4.0.0.0", "21.3.0.0.0", "23.9.0.0.0", "26.1.0.0.0", "26ai"} {
		opts := OCIDatabaseNameOptions{OracleVersion: version}
		if sql, args, err := OCIDatabaseNameStatement(opts); sql != "" || args != nil || !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("unqualified %s selected %q: %v", version, sql, err)
		}
		if _, err := ReadOCIDatabaseName(t.Context(), reader, OCIDatabaseNameRequest{Options: opts}); !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatal(version, err)
		}
		if _, err := OCIDatabaseNameRows(t.Context(), nil, opts); !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatal(version, err)
		}
		if payload, err := OCIDatabaseNameJSON(t.Context(), nil, opts, rowset.Limits{}); payload != nil || !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatal(version, string(payload), err)
		}
	}
}

func TestOCIDatabaseNameDecodeAndRead(t *testing.T) {
	options := OCIDatabaseNameOptions{OracleVersion: "19.33.0.1.0"}
	request := OCIDatabaseNameRequest{Options: options, Reference: coreReference(t)}
	for _, value := range []session.Value{{Text: " AdbMixedCase "}, {Null: true}, {Text: ""}} {
		input := session.Result{Columns: []string{"DATABASE_NAME"}, Rows: [][]session.Value{{value}}}
		decoded, err := DecodeOCIDatabaseName(input, options)
		if err != nil || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows, []OCIDatabaseNameRow{{Name: value}}) {
			t.Fatal(decoded, err)
		}
		calls := 0
		reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
			calls++
			if stmt.Reference != request.Reference || len(stmt.Args) != 0 || !strings.Contains(stmt.Text, "'$.DATABASE_NAME'") {
				t.Fatal(stmt)
			}
			return input, nil
		})
		got, err := ReadOCIDatabaseName(t.Context(), reader, request)
		if err != nil || calls != 1 || !got.Provenance.Complete || got.Provenance.Source != "V$PDBS.CLOUD_IDENTITY.DATABASE_NAME" ||
			got.Provenance.Scope != "open_current_pdb" || !reflect.DeepEqual(got.Rows, []OCIDatabaseNameRow{{Name: value}}) {
			t.Fatal(got, calls, err)
		}
	}
	empty, err := DecodeOCIDatabaseName(session.Result{Columns: []string{"DATABASE_NAME"}}, options)
	if err != nil || empty.Rows == nil || len(empty.Rows) != 0 {
		t.Fatal(empty, err)
	}
	for _, bad := range []session.Result{
		{Columns: []string{"WRONG"}},
		{Columns: []string{"DATABASE_NAME", "DATABASE_NAME"}},
		{Columns: []string{"DATABASE_NAME"}, Rows: [][]session.Value{{{Text: "one"}}, {{Text: "two"}}}},
		{Columns: []string{"DATABASE_NAME"}, Rows: [][]session.Value{{}}},
	} {
		if got, err := DecodeOCIDatabaseName(bad, options); got.Rows != nil || !errors.Is(err, ErrInvalidEvidence) {
			t.Fatal(got, err)
		}
	}
	sentinel := errors.New("private driver detail")
	reader := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) { return session.Result{}, sentinel })
	if got, err := ReadOCIDatabaseName(t.Context(), reader, request); got.Rows != nil || !errors.Is(err, sentinel) || strings.Contains(err.Error(), sentinel.Error()) {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return session.Result{Columns: []string{"DATABASE_NAME"}, Rows: [][]session.Value{{{Text: "ADB01"}}}}, nil
	})
	if got, err := ReadOCIDatabaseName(ctx, reader, request); got.Rows != nil || !errors.Is(err, context.Canceled) {
		t.Fatal(got, err)
	}
	if _, err := ReadOCIDatabaseName(t.Context(), nil, request); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(err)
	}
}

func TestOCIDatabaseNameNativeAndJSON(t *testing.T) {
	options := OCIDatabaseNameOptions{OracleVersion: "19.33.0.1.0"}
	statement, _, _ := OCIDatabaseNameStatement(options)
	step := testsql.Step{SQL: statement, Columns: []string{"DATABASE_NAME"}, Values: [][]driver.Value{{"ADB01"}}}
	db, state := testsql.New(t, step)
	spy := &datasetSpy{db: db}
	rows, err := OCIDatabaseNameRows(t.Context(), spy, options)
	if err != nil || rows != spy.last || state.Closed() != 0 || !rows.Next() {
		t.Fatal(rows, err)
	}
	var name sql.NullString
	if err := rows.Scan(&name); err != nil || !name.Valid || name.String != "ADB01" {
		t.Fatal(name, err)
	}
	if err := rows.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	for _, value := range []driver.Value{" AdbMixedCase ", nil} {
		step.Values = [][]driver.Value{{value}}
		db, state := testsql.New(t, step)
		payload, err := OCIDatabaseNameJSON(t.Context(), db, options, rowset.Limits{})
		var envelope struct {
			Provenance DatasetProvenance `json:"provenance"`
			Data       rowset.Table      `json:"data"`
		}
		if err != nil || json.Unmarshal(payload, &envelope) != nil || !envelope.Provenance.Complete ||
			len(envelope.Data.Columns) != 1 || envelope.Data.Columns[0].Name != "DATABASE_NAME" ||
			!reflect.DeepEqual(envelope.Data.Rows, [][]any{{value}}) || state.Closed() != 1 {
			t.Fatal(string(payload), err, state.Closed())
		}
	}
	sentinel := errors.New("cursor failed")
	for _, mode := range []string{"query", "terminal", "close", "cancel", "rows", "bytes", "domain"} {
		t.Run(mode, func(t *testing.T) {
			step := step
			step.Values = [][]driver.Value{{"ADB01"}}
			limits := rowset.Limits{MaxRows: 1, MaxBytes: 10000}
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			want := sentinel
			switch mode {
			case "query":
				step.QueryErr = sentinel
			case "terminal":
				step.NextErr = sentinel
			case "close":
				step.CloseErr = sentinel
			case "cancel":
				step.OnNext = func(int) { cancel() }
				want = context.Canceled
			case "rows":
				step.Values = append(step.Values, []driver.Value{"another"})
				want = rowset.ErrCapacity
			case "bytes":
				limits.MaxBytes = 1
				want = rowset.ErrCapacity
			case "domain":
				step.Values = append(step.Values, []driver.Value{"another"})
				limits.MaxRows = 5
				want = ErrInvalidEvidence
			}
			db, _ := testsql.New(t, step)
			if payload, err := OCIDatabaseNameJSON(ctx, db, options, limits); payload != nil || !errors.Is(err, want) {
				t.Fatal(string(payload), err, want)
			}
		})
	}
}
