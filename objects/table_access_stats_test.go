package objects

import (
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func TestTableAccessStatsScopeAndCapacity(t *testing.T) {
	if sql, _, err := TableAccessStatsStatement(TableAccessStatsOptions{OracleVersion: "19.33.0.0.0"}); sql != "" || !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatal("unqualified release admitted")
	}
	opts := TableAccessStatsOptions{OracleVersion: "19.33.0.1.0"}
	sql, _, err := TableAccessStatsStatement(opts)
	if err != nil || !strings.Contains(sql, "FROM SYS.DBA_TABLE_ACCESS_STATS") || !strings.Contains(sql, "ROWNUM <= 1001") {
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
