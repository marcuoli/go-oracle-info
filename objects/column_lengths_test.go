package objects

import (
	"context"
	"database/sql/driver"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func TestColumnLengthsStatement(t *testing.T) {
	for _, version := range []string{"9.2.0.8.0", "10.1.0.5.0", "10.2.0.5.0", "11.1.0.7.0", "11.2.0.4.0", "12.1.0.1.0", "12.1.0.2.0", "12.2.0.1.0", "18.1.0.0.0", "19.3.0.0.0", "21.3.0.0.0", "23.9.0.0.0", "23.26.4.1.0"} {
		t.Run(version, func(t *testing.T) {
			opts := ColumnLengthsOptions{OracleVersion: version, Owner: "App Owner", Table: "Exact Table", AboveStandardOnly: true}
			text, args, err := ColumnLengthsStatement(opts)
			if err != nil || !reflect.DeepEqual(args, []any{"App Owner", "Exact Table"}) ||
				strings.Contains(text, opts.Owner) || strings.Contains(text, opts.Table) {
				t.Fatalf("invalid scoped statement: %q %v %v", text, args, err)
			}
			for _, fragment := range []string{"SYS.DBA_TAB_COLUMNS", "SYS.DBA_TABLES", "NLSSORT(:1", "NLSSORT(:2", "c.DATA_TYPE_OWNER IS NULL", "c.DATA_TYPE IN ('VARCHAR2', 'NVARCHAR2') AND c.DATA_LENGTH > 4000", "c.DATA_TYPE = 'RAW' AND c.DATA_LENGTH > 2000"} {
				if !strings.Contains(text, fragment) {
					t.Errorf("missing %s", fragment)
				}
			}
			legacy := strings.HasPrefix(version, "9.") || strings.HasPrefix(version, "10.") || strings.HasPrefix(version, "11.")
			if strings.Contains(text, " AS SOURCE_CON_ID") == legacy {
				t.Errorf("wrong container projection: %q", text)
			}
			opts.Table = ""
			opts.AboveStandardOnly = false
			text, args, err = ColumnLengthsStatement(opts)
			if err != nil || !reflect.DeepEqual(args, []any{"App Owner"}) || strings.Contains(text, ":2") || strings.Contains(text, "DATA_LENGTH >") {
				t.Fatalf("invalid owner-only statement: %q %v %v", text, args, err)
			}
		})
	}
	for _, version := range []string{"", "9.1.0.0.0", "26ai", "26.1.0.0.0"} {
		text, args, err := ColumnLengthsStatement(ColumnLengthsOptions{OracleVersion: version, Owner: "APP"})
		if text != "" || args != nil || !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("unsupported %q returned %q %v %v", version, text, args, err)
		}
	}
	if text, args, err := ColumnLengthsStatement(ColumnLengthsOptions{OracleVersion: "19.3"}); text != "" || args != nil || !errors.Is(err, ErrInvalidRequest) {
		t.Fatalf("empty owner returned %q %v %v", text, args, err)
	}
}

var columnLengthColumns = []string{"OWNER", "TABLE_NAME", "COLUMN_NAME", "DATA_TYPE", "DATA_TYPE_OWNER", "DATA_LENGTH", "CHAR_LENGTH", "CHAR_USED", "SOURCE_CON_ID"}

func TestDecodeColumnLengths(t *testing.T) {
	opts := ColumnLengthsOptions{OracleVersion: "23.26.4.1.0", Owner: "App", Table: "T", AboveStandardOnly: true}
	row := []session.Value{{Text: "App"}, {Text: "T"}, {Text: "Real Name"}, {Text: "VARCHAR2"}, {Null: true}, {Text: "4001"}, {Text: "1001"}, {Text: "C"}, {Text: "77"}}
	input := session.Result{Columns: columnLengthColumns, Rows: [][]session.Value{row}}
	result, err := DecodeColumnLengths(input, opts)
	if err != nil || len(result.Rows) != 1 || result.Provenance.Complete {
		t.Fatalf("decode: %+v %v", result, err)
	}
	got := result.Rows[0]
	if got.ColumnName.Text != "Real Name" || !got.DataTypeOwner.Null || got.DataLength.Text != "4001" ||
		got.CharLength.Text != "1001" || got.CharUsed.Text != "C" ||
		got.SourceContainerID == nil || got.SourceContainerID.Text != "77" {
		t.Fatalf("lost declaration data: %+v", got)
	}
	for _, tc := range []struct {
		name string
		pos  int
		text string
	}{
		{"foreign owner", 0, "APP"}, {"foreign table", 1, "t"}, {"foreign type", 3, "CLOB"},
		{"user type", 4, "APP"}, {"threshold", 5, "4000"}, {"negative", 5, "-1"}, {"invalid container", 8, "-1"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			bad := append([]session.Value(nil), row...)
			bad[tc.pos] = session.Value{Text: tc.text}
			input.Rows = [][]session.Value{row, bad}
			if got, err := DecodeColumnLengths(input, opts); got.Rows != nil || !errors.Is(err, ErrInvalidEvidence) {
				t.Fatalf("late row accepted: %+v, %v", got, err)
			}
		})
	}
	row[3], row[5], row[6], row[7] = session.Value{Text: "RAW"}, session.Value{Text: "2001"}, session.Value{Null: true}, session.Value{Null: true}
	input.Rows = [][]session.Value{row}
	gotRaw, err := DecodeColumnLengths(input, opts)
	if err != nil || len(gotRaw.Rows) != 1 || !gotRaw.Rows[0].CharLength.Null || !gotRaw.Rows[0].CharUsed.Null {
		t.Fatalf("RAW metadata changed: %+v %v", gotRaw, err)
	}
	row[5] = session.Value{Text: "2000"}
	if got, err := DecodeColumnLengths(input, opts); got.Rows != nil || !errors.Is(err, ErrInvalidEvidence) {
		t.Fatalf("exact RAW maximum accepted: %+v %v", got, err)
	}
	opts.OracleVersion, opts.AboveStandardOnly = "9.2.0.8.0", false
	input.Columns, input.Rows = columnLengthColumns[:8], [][]session.Value{row[:8]}
	if got, err := DecodeColumnLengths(input, opts); err != nil || len(got.Rows) != 1 || got.Rows[0].SourceContainerID != nil {
		t.Fatalf("wrong legacy shape: %+v %v", got, err)
	}
}

func TestReadColumnLengthsCompletion(t *testing.T) {
	opts := ColumnLengthsOptions{OracleVersion: "19.3", Owner: "APP"}
	req := ColumnLengthsRequest{Options: opts, Reference: coreReference(t), Limits: rowset.Limits{MaxRows: 1, MaxBytes: 1024}}
	row := []session.Value{{Text: "APP"}, {Text: "T"}, {Text: "C"}, {Text: "CHAR"}, {Null: true}, {Text: "1"}, {Text: "1"}, {Text: "B"}, {Text: "3"}}
	cause := errors.New("private dictionary denial")
	for _, tc := range []struct {
		name string
		rows [][]session.Value
		err  error
		want error
	}{
		{name: "empty"}, {name: "success", rows: [][]session.Value{row}},
		{name: "denial", rows: [][]session.Value{row}, err: cause, want: cause},
		{name: "budget", rows: [][]session.Value{row, row}, want: rowset.ErrCapacity},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
				if !reflect.DeepEqual(stmt.Args, []any{"APP"}) || stmt.Reference != req.Reference {
					t.Fatalf("wrong caller scope: %+v", stmt)
				}
				return session.Result{Columns: columnLengthColumns, Rows: tc.rows}, tc.err
			})
			got, err := ReadColumnLengths(t.Context(), reader, req)
			if !errors.Is(err, tc.want) || (err != nil && (got.Rows != nil || got.Provenance.Complete)) ||
				(err == nil && (!got.Provenance.Complete || got.Rows == nil || len(got.Rows) != len(tc.rows))) {
				t.Fatalf("wrong completion: %+v %v", got, err)
			}
		})
	}
}

func TestReadColumnLengthsRejectsNilReaders(t *testing.T) {
	req := ColumnLengthsRequest{
		Options:   ColumnLengthsOptions{OracleVersion: "19.3", Owner: "APP"},
		Reference: coreReference(t),
	}
	var nilFunc datasetTestReader
	var nilPointer *datasetTestReader
	for _, reader := range []Reader{nil, nilFunc, nilPointer} {
		got, err := ReadColumnLengths(t.Context(), reader, req)
		if !errors.Is(err, ErrInvalidRequest) || got.Rows != nil || got.Provenance.Complete {
			t.Fatalf("%T returned %+v, %v", reader, got, err)
		}
	}
}

func TestColumnLengthsJSON(t *testing.T) {
	opts := ColumnLengthsOptions{OracleVersion: "23.26", Owner: "APP", Table: "T"}
	statement, _, err := ColumnLengthsStatement(opts)
	if err != nil {
		t.Fatal(err)
	}
	step := testsql.Step{
		SQL: statement, Columns: columnLengthColumns,
		Values: [][]driver.Value{{"APP", "T", "RAW_COLUMN", "RAW", nil, int64(2001), nil, nil, int64(77)}},
	}
	db, state := testsql.New(t, step)
	payload, err := ColumnLengthsJSON(t.Context(), db, opts, rowset.Limits{})
	var envelope struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Rows [][]jsontext.Value `json:"rows"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(payload, &envelope) != nil || !envelope.Provenance.Complete ||
		envelope.Provenance.Table != "T" || len(envelope.Data.Rows) != 1 || len(envelope.Data.Rows[0]) != 9 ||
		string(envelope.Data.Rows[0][5]) != "2001" || string(envelope.Data.Rows[0][6]) != "null" ||
		string(envelope.Data.Rows[0][7]) != "null" || state.Closed() != 1 {
		t.Fatalf("incorrect JSON: %s %v", payload, err)
	}
	step.Values = append(step.Values, []driver.Value{"APP", "Foreign", "C", "RAW", nil, int64(1), nil, nil, int64(77)})
	db, state = testsql.New(t, step)
	if payload, err := ColumnLengthsJSON(t.Context(), db, opts, rowset.Limits{}); payload != nil ||
		!errors.Is(err, ErrInvalidEvidence) || state.Closed() != 1 {
		t.Fatalf("JSON returned partial data: %s %v", payload, err)
	}
}
