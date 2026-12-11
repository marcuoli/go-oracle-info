package performance

import (
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/session"
)

func TestSessionCountsReleaseAndScope(t *testing.T) {
	for _, tc := range []struct {
		version            string
		service, container bool
	}{
		{"9.2.0.8", false, false}, {"10.1.0.5", true, false}, {"10.2.0.5", true, false},
		{"11.1.0.7", true, false}, {"11.2.0.4", true, false},
		{"12.1.0.2", true, true}, {"12.2.0.1", true, true}, {"18.4", true, true},
		{"19.32", true, true}, {"21.3", true, true}, {"23.9", true, true}, {"23.26.4", true, true},
	} {
		stmt, err := SessionCountsStatement(SessionCountsOptions{OracleVersion: tc.version})
		if err != nil || strings.Contains(stmt, "s.SERVICE_NAME") != tc.service ||
			strings.Contains(stmt, "AS SOURCE_CON_ID") != tc.container ||
			!strings.Contains(stmt, " FROM V$SESSION s") || !strings.Contains(stmt, "COUNT(*)") {
			t.Fatal(tc.version, stmt, err)
		}
		for _, fragment := range []string{"GV$SESSION", "SQL_TEXT", "SERIAL#", "SQL_ID", "SID AS", "USERENV', 'SERVICE_NAME"} {
			if strings.Contains(stmt, fragment) {
				t.Fatal(tc.version, fragment)
			}
		}
	}
	if stmt, err := SessionCountsStatement(SessionCountsOptions{OracleVersion: "26.0"}); stmt != "" || !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatal(stmt, err)
	}
}

func TestDecodeSessionCountsExactQualifiedGroups(t *testing.T) {
	options := SessionCountsOptions{OracleVersion: "23.26.4.1.0"}
	keys := []string{"INST_ID", "USERNAME", "STATUS", "TYPE", "SERVICE_NAME", "CON_ID", "SOURCE_CON_ID", "SESSION_COUNT"}
	row := []session.Value{{Text: "2"}, {Null: true}, {Text: "ACTIVE"}, {Text: "BACKGROUND"}, {Null: true},
		{Text: "3"}, {Text: "3"}, {Text: "9007199254740993"}}
	result, err := DecodeSessionCounts(session.Result{Columns: keys, Rows: [][]session.Value{row}}, options)
	if err != nil || result.Provenance.Complete || len(result.Rows) != 1 ||
		result.Rows[0].Count.Text != "9007199254740993" || !result.Rows[0].Username.Null ||
		result.Rows[0].ServiceName == nil || !result.Rows[0].ServiceName.Null {
		t.Fatal(result, err)
	}
	for _, tc := range []struct {
		column int
		value  string
	}{{0, "1"}, {5, "4"}, {6, "1"}, {7, "0"}, {7, "1.1"}} {
		bad := append([]session.Value(nil), row...)
		bad[tc.column] = session.Value{Text: tc.value}
		result, err = DecodeSessionCounts(session.Result{Columns: keys, Rows: [][]session.Value{row, bad}}, options)
		if !errors.Is(err, ErrInvalidEvidence) || result.Rows != nil {
			t.Fatal(tc, result, err)
		}
	}
	legacyKeys := append(append([]string(nil), keys[:4]...), keys[7])
	legacyRow := append(append([]session.Value(nil), row[:4]...), row[7])
	result, err = DecodeSessionCounts(session.Result{Columns: legacyKeys, Rows: [][]session.Value{legacyRow}}, SessionCountsOptions{OracleVersion: "9.2"})
	if err != nil || len(result.Rows) != 1 || result.Rows[0].ServiceName != nil ||
		result.Rows[0].ContainerID != nil || result.Rows[0].SourceContainerID != nil {
		t.Fatal(result, err)
	}
}
