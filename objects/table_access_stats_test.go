package objects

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

func TestTableAccessStatsScopeAndCapacity(t *testing.T) {
	opts := TableAccessStatsOptions{"19.33.0.1.0"}
	sql, _, err := TableAccessStatsStatement(opts)
	if err != nil || !strings.Contains(sql, "FROM SYS.DBA_TABLE_ACCESS_STATS") ||
		!strings.Contains(sql, "TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID')) > 2 AND ROWNUM <= 1001") {
		t.Fatal("bounded scope changed")
	}
	row := []session.Value{{Text: "APP"}, {Text: "ORDERS"}, {Null: true}, {Text: "1"}, {Text: "9007199254740993"}, {Text: "62"}}
	result := session.Result{
		Columns: strings.Fields("TABLE_OWNER TABLE_NAME PARTITION_NAME INSTANCE_ID READ_COUNT CON_ID"),
		Rows:    [][]session.Value{row},
	}
	got, err := DecodeTableAccessStats(result, opts)
	if err != nil || len(got.Rows) != 1 || got.Rows[0].ReadCount.Text != "9007199254740993" || !got.Rows[0].PartitionName.Null {
		t.Fatalf("scan count precision or SQL NULL not preserved: %v", err)
	}
	result.Rows = make([][]session.Value, 1001)
	for i := range result.Rows {
		result.Rows[i] = row
	}
	if got, err = DecodeTableAccessStats(result, opts); !errors.Is(err, rowset.ErrCapacity) || len(got.Rows) != 0 {
		t.Fatal("capacity overflow published a prefix")
	}

	unlimited, args, err := TableAccessStatsStatementWithLimit(opts, rowset.UnlimitedRows)
	if err != nil || len(args) != 0 || unlimited != strings.Replace(sql, " AND ROWNUM <= 1001", "", 1) {
		t.Fatalf("unexpected scan selection %q %v", unlimited, err)
	}
	got, err = DecodeTableAccessStatsWithLimit(result, opts, rowset.UnlimitedRows)
	if err != nil || len(got.Rows) != 1001 || got.Provenance.Complete {
		t.Fatal("unlimited decode", len(got.Rows), err)
	}
	ref, _ := reference.NewReference("unit", "objects", "TableAccessStats", 1)
	reader := datasetTestReader(func(_ context.Context, s session.Statement) (session.Result, error) {
		if s.Text != unlimited || len(s.Args) != 0 || s.Reference != ref {
			t.Fatal("reader selection changed")
		}
		return result, nil
	})
	req := TableAccessStatsRequest{Options: opts, Reference: ref}
	got, err = ReadTableAccessStatsWithLimit(t.Context(), reader, req, rowset.UnlimitedRows)
	if err != nil || len(got.Rows) != 1001 || !got.Provenance.Complete {
		t.Fatal("unlimited read", len(got.Rows), err)
	}
	result.Rows[1000] = append([]session.Value(nil), row...)
	result.Rows[1000][5].Text = "63"
	got, err = ReadTableAccessStatsWithLimit(t.Context(), reader, req, rowset.UnlimitedRows)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil || got.Provenance.Complete {
		t.Fatal("accepted a late container mismatch", err)
	}
	for _, n := range []int{-1, 0, rowset.MaxRows + 1} {
		if q, _, err := TableAccessStatsStatementWithLimit(opts, n); !errors.Is(err, ErrInvalidRequest) || q != "" {
			t.Fatal("invalid limit admitted", n, err)
		}
	}
	if q, _, err := TableAccessStatsStatementWithLimit(opts, 2); err != nil || !strings.Contains(q, " AND ROWNUM <= 3\n") {
		t.Fatal("finite guard not selected", err)
	}
	if got, err = DecodeTableAccessStatsWithLimit(session.Result{Columns: result.Columns, Rows: result.Rows[:3]}, opts, 2); !errors.Is(err, rowset.ErrCapacity) || got.Rows != nil {
		t.Fatal("finite cap bypass", err)
	}
}

func TestAllTableAccessStatsTransports(t *testing.T) {
	opts := TableAccessStatsOptions{OracleVersion: "23.26.4.1.0"}
	query, _, err := TableAccessStatsStatementWithLimit(opts, rowset.UnlimitedRows)
	if err != nil || strings.Contains(query, "ROWNUM") {
		t.Fatal(err)
	}
	step := testsql.Step{SQL: query, Columns: strings.Fields("TABLE_OWNER TABLE_NAME PARTITION_NAME INSTANCE_ID READ_COUNT CON_ID"), Values: make([][]driver.Value, 1001)}
	for i := range step.Values {
		step.Values[i] = []driver.Value{"APP", "T", nil, "1", "123", "62"}
	}
	db, state := testsql.New(t, step)
	rows, err := TableAccessStatsRowsWithLimit(t.Context(), db, opts, rowset.UnlimitedRows)
	if err != nil || state.Closed() != 0 || !rows.Next() {
		t.Fatal("cursor handoff", err)
	}
	if err = rows.Close(); err != nil || state.Closed() != 1 {
		t.Fatal("cursor close", err)
	}
	db, state = testsql.New(t)
	data, err := TableAccessStatsJSONWithLimit(t.Context(), db, opts, rowset.UnlimitedRows, rowset.Limits{MaxRows: rowset.UnlimitedRows, MaxBytes: 1})
	if !errors.Is(err, rowset.ErrCapacity) || data != nil || len(state.Calls()) != 0 || state.Closed() != 0 {
		t.Fatal("budget below header size must fail before opening a cursor", err)
	}
	for _, bounds := range []rowset.Limits{{MaxRows: rowset.UnlimitedRows}, {MaxRows: 1000}, {MaxRows: rowset.UnlimitedRows, MaxBytes: 1024}} {
		db, state = testsql.New(t, step)
		payload, err := TableAccessStatsJSONWithLimit(t.Context(), db, opts, rowset.UnlimitedRows, bounds)
		if state.Closed() != 1 {
			t.Fatal("cursor leaked")
		}
		if bounds.MaxRows == 1000 || bounds.MaxBytes > 0 {
			if !errors.Is(err, rowset.ErrCapacity) || payload != nil {
				t.Fatal("capacity and atomicity", err)
			}
			continue
		}
		var doc struct {
			Data struct {
				Rows [][]any `json:"rows"`
			} `json:"data"`
		}
		if err != nil || json.Unmarshal(payload, &doc) != nil || len(doc.Data.Rows) != 1001 {
			t.Fatal("unlimited JSON", err)
		}
	}
}

func TestTableAccessStatsServiceFamiliesDispatchBoundedRead(t *testing.T) {
	ref, err := reference.NewReference("unit", "objects", "TableAccessStats", 1)
	if err != nil {
		t.Fatal(err)
	}
	query, _, err := TableAccessStatsStatement(TableAccessStatsOptions{OracleVersion: "19.33.0.1.0"})
	if err != nil {
		t.Fatal(err)
	}
	missingView := errors.New("ORA-00942: table or view does not exist")
	for _, tc := range []struct {
		version string
		major   int
	}{
		{"19.32.0.0.0", 19}, {"19.33.0.1.0", 19}, {"23.26.4.1.0", 23}, {"23.26.99.0.0", 23},
		{"", 0}, {"9.2.0.8.0", 0}, {"10.1.0.5.0", 0}, {"10.2.0.5.0", 0}, {"11.1.0.7.0", 0},
		{"11.2.0.4.0", 0}, {"12.1.0.2.0", 0}, {"12.2.0.1.0", 0}, {"18.4.0.0.0", 0},
		{"21.3.0.0.0", 0}, {"23.9.0.25.07", 0}, {"26ai", 0},
	} {
		t.Run(tc.version, func(t *testing.T) {
			options := TableAccessStatsOptions{OracleVersion: tc.version}
			sql, _, selectErr := TableAccessStatsStatementWithLimit(options, rowset.UnlimitedRows)
			if tc.major == 0 {
				if !errors.Is(selectErr, ErrUnsupportedVersion) || sql != "" {
					t.Fatal("unsupported release admitted", selectErr)
				}
			} else if selectErr != nil || sql != strings.Replace(query, " AND ROWNUM <= 1001", "", 1) {
				t.Fatal("unlimited release selection", selectErr)
			}
			req := TableAccessStatsRequest{Options: options, Reference: ref}
			calls := 0
			reader := datasetTestReader(func(_ context.Context, s session.Statement) (session.Result, error) {
				calls++
				if s.Text != query || s.Reference != ref || len(s.Args) != 0 {
					t.Fatal("unexpected statement", s)
				}
				return session.Result{}, missingView
			})
			got, err := ReadTableAccessStats(t.Context(), reader, req)
			if tc.major == 0 {
				if calls != 0 || !errors.Is(err, ErrUnsupportedVersion) || got.Rows != nil {
					t.Fatalf("calls=%d, result=%+v, error=%v", calls, got, err)
				}
				return
			}
			if calls != 1 || !errors.Is(err, missingView) || got.Rows != nil {
				t.Fatalf("calls=%d, result=%+v, error=%v", calls, got, err)
			}
			empty, err := DecodeTableAccessStats(session.Result{
				Columns: strings.Fields("TABLE_OWNER TABLE_NAME PARTITION_NAME INSTANCE_ID READ_COUNT CON_ID"),
			}, options)
			if err != nil || empty.Provenance.OracleMajor != tc.major || empty.Rows == nil || len(empty.Rows) != 0 {
				t.Fatalf("result=%+v, error=%v", empty, err)
			}
		})
	}
}
