package objects

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestViewCollationsSelection(t *testing.T) {
	for _, version := range []string{"9.2.0.8.0", "10.1", "10.2", "11.1", "11.2", "12.1.0.2.0", "19c", "26.0", "24.1"} {
		sql, args, err := ViewCollationStatement(ViewCollationOptions{OracleVersion: version, Owners: []string{"HR"}})
		if !errors.Is(err, ErrUnsupportedVersion) || sql != "" || len(args) != 0 {
			t.Fatalf("%s: selected unsupported statement, %v", version, err)
		}
	}
	for _, version := range []string{"12.2.0.1.0", "18.0", "19.3", "21.0", "23.0", "23.26.4.1.0"} {
		sql, args, err := ViewCollationStatement(ViewCollationOptions{OracleVersion: version, Owners: []string{"Schema X", "HR"}})
		if err != nil || !strings.Contains(sql, "FROM SYS.DBA_VIEWS") || strings.Contains(sql, "Schema X") ||
			!strings.Contains(sql, "NLSSORT(:2, 'NLS_SORT=BINARY')") || !reflect.DeepEqual(args, []any{"Schema X", "HR"}) {
			t.Fatalf("%s: unexpected statement or binds: %q %v %v", version, sql, args, err)
		}
	}
}

func TestDecodeViewCollation(t *testing.T) {
	options := ViewCollationOptions{OracleVersion: "19.3", Owners: []string{"HR"}}
	row := []session.Value{{Text: "HR"}, {Text: "Quoted Caf\u00e9"}, {Null: true}}
	input := session.Result{Columns: []string{"OWNER", "VIEW_NAME", "DEFAULT_COLLATION"}, Rows: [][]session.Value{row}}
	result, err := DecodeViewCollation(input, options)
	if err != nil || len(result.Rows) != 1 || result.Rows[0].Name != row[1] || !result.Rows[0].DefaultCollation.Null || result.Provenance.Complete {
		t.Fatalf("invalid decoded NULL capture: %+v %v", result, err)
	}
	input.Rows = append(input.Rows, row)
	if result, err := DecodeViewCollation(input, options); !errors.Is(err, ErrInvalidEvidence) || len(result.Rows) != 0 {
		t.Fatalf("duplicate was accepted: %+v %v", result, err)
	}
	input.Rows = nil
	if result, err := DecodeViewCollation(input, options); err != nil || len(result.Rows) != 0 {
		t.Fatalf("empty capture rejected: %+v %v", result, err)
	}
}

func TestReadViewCollationCompletion(t *testing.T) {
	options := ViewCollationOptions{OracleVersion: "19.3", Owners: []string{"HR"}}
	ref, err := reference.NewReference("unit", "objects", "view-collations", 1)
	if err != nil {
		t.Fatal(err)
	}
	request := ViewCollationRequest{Options: options, Reference: ref}
	input := session.Result{
		Columns: []string{"OWNER", "VIEW_NAME", "DEFAULT_COLLATION"},
		Rows: [][]session.Value{
			{{Text: "HR"}, {Text: "V1"}, {Text: "USING_NLS_COMP"}},
			{{Text: "HR"}, {Text: "V2"}, {Null: true}},
		},
	}
	reader := datasetTestReader(func(_ context.Context, query session.Statement) (session.Result, error) {
		if query.Reference != ref || !reflect.DeepEqual(query.Args, []any{"HR"}) {
			t.Fatal(query)
		}
		return input, nil
	})
	got, err := ReadViewCollation(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || len(got.Rows) != 2 ||
		got.Rows[0].DefaultCollation.Text != "USING_NLS_COMP" || !got.Rows[1].DefaultCollation.Null {
		t.Fatal(got, err)
	}
	request.Limits.MaxRows = 1
	got, err = ReadViewCollation(t.Context(), reader, request)
	if !errors.Is(err, rowset.ErrCapacity) || got.Rows != nil || got.Provenance.Complete {
		t.Fatal(got, err)
	}
	request.Limits = rowset.Limits{}
	input.Rows[1][0].Text = "hr"
	got, err = ReadViewCollation(t.Context(), reader, request)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil || got.Provenance.Complete {
		t.Fatal(got, err)
	}
	input.Rows = nil
	got, err = ReadViewCollation(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || got.Rows == nil || len(got.Rows) != 0 {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	canceled := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return input, nil
	})
	got, err = ReadViewCollation(ctx, canceled, request)
	if !errors.Is(err, context.Canceled) || got.Rows != nil || got.Provenance.Complete {
		t.Fatal(got, err)
	}
}

func TestViewCollationsRejectNULBeforePublication(t *testing.T) {
	options := ViewCollationOptions{OracleVersion: "19.3", Owners: []string{"HR"}}
	columns := []string{"OWNER", "VIEW_NAME", "DEFAULT_COLLATION"}
	raw := session.Result{Columns: columns, Rows: [][]session.Value{
		{{Text: "HR"}, {Text: "Quoted Caf\u00e9"}, {Null: true}},
		{{Text: "HR"}, {Text: "Bad\x00Name"}, {Null: true}},
	}}
	result, err := DecodeViewCollation(raw, options)
	if !errors.Is(err, ErrInvalidEvidence) || result.Rows != nil || result.Provenance.Complete {
		t.Fatalf("decode leaked incomplete data: %+v, %v", result, err)
	}
	ref, err := reference.NewReference("unit", "objects", "view_collations", 1)
	if err != nil {
		t.Fatal(err)
	}
	reader := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) { return raw, nil })
	result, err = ReadViewCollation(t.Context(), reader, ViewCollationRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrInvalidEvidence) || result.Rows != nil || result.Provenance.Complete {
		t.Fatalf("read leaked incomplete data: %+v, %v", result, err)
	}
	db, state := testsql.New(t, testsql.Step{Columns: columns, Values: [][]driver.Value{
		{"HR", "Quoted Caf\u00e9", nil}, {"HR", "Bad\x00Name", nil},
	}})
	data, err := ViewCollationJSON(t.Context(), db, options, rowset.Limits{})
	if !errors.Is(err, ErrInvalidEvidence) || data != nil || state.Closed() != 1 {
		t.Fatalf("JSON leaked incomplete data: %s, %v, closed=%d", data, err, state.Closed())
	}
}

func TestViewCollationRowsAndJSON(t *testing.T) {
	opts := ViewCollationOptions{OracleVersion: "23.26.4.1.0", Owners: []string{"HR"}}
	columns := []string{"OWNER", "VIEW_NAME", "DEFAULT_COLLATION"}
	values := [][]driver.Value{{"HR", "V1", nil}}
	db, state := testsql.New(t, testsql.Step{Columns: columns, Values: values})
	rows, err := ViewCollationRows(t.Context(), db, opts)
	if err != nil || state.Closed() != 0 || !rows.Next() {
		t.Fatal(rows, err)
	}
	var owner, view string
	var collation any
	if err := rows.Scan(&owner, &view, &collation); err != nil || owner != "HR" || view != "V1" || collation != nil {
		t.Fatal(owner, view, collation, err)
	}
	if err := rows.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: columns, Values: values})
	data, err := ViewCollationJSON(t.Context(), db, opts, rowset.Limits{})
	if err != nil || !strings.Contains(string(data), "null") || state.Closed() != 1 {
		t.Fatal(string(data), err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: columns, Values: values, NextErr: context.DeadlineExceeded})
	data, err = ViewCollationJSON(t.Context(), db, opts, rowset.Limits{})
	if !errors.Is(err, context.DeadlineExceeded) || data != nil || state.Closed() != 1 {
		t.Fatal(string(data), err, state.Closed())
	}
}
