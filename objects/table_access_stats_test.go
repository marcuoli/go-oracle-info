package objects

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestTableAccessStatsScopeAndCapacity(t *testing.T) {
	opts := TableAccessStatsOptions{OracleVersion: "19.33.0.1.0"}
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
