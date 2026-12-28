package sqlplan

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

const performanceTestSQLID = "gwp663cqh5qbf"

func TestSQLPerformanceReleaseSelectors(t *testing.T) {
	child, container := uint32(0), uint32(42)
	for _, tc := range []struct {
		version              string
		cache, baseline, con bool
		history              bool
		awrDisplay           string
	}{
		{version: "9.2.0.8.0"},
		{version: "10.1.0.5.0"},
		{"10.2.0.5.0", true, false, false, true, "DISPLAY_AWR("},
		{"11.1.0.7.0", true, true, false, true, "DISPLAY_AWR("},
		{"11.2.0.4.0", true, true, false, true, "DISPLAY_AWR("},
		{"12.1.0.2.0", true, true, true, true, ""},
		{"12.2.0.1.0", true, true, true, true, ""},
		{"18.4.0.0.0", true, true, true, true, ""},
		{"19.3.0.0.0", true, true, true, true, "DISPLAY_WORKLOAD_REPOSITORY("},
		{"21.3.0.0.0", true, true, true, true, "DISPLAY_WORKLOAD_REPOSITORY("},
		{"23.9.0.25.07", true, true, true, true, "DISPLAY_WORKLOAD_REPOSITORY("},
		{"23.26.1.0.0", true, true, true, true, "DISPLAY_WORKLOAD_REPOSITORY("},
		{version: "26ai"},
	} {
		t.Run(tc.version, func(t *testing.T) {
			cache, args, err := SQLCacheStatement(SQLCacheOptions{OracleVersion: tc.version, SQLID: performanceTestSQLID})
			if (err == nil) != tc.cache || (err != nil && !errors.Is(err, ErrUnsupportedSQLPerformanceVersion)) {
				t.Fatal(cache, args, err)
			}
			if tc.cache && (!strings.Contains(cache, "FROM GV$SQL q WHERE q.SQL_ID = :1") ||
				strings.Contains(cache, "SQL_PLAN_BASELINE") != tc.baseline ||
				strings.Contains(cache, " AS CON_ID") != tc.con || !reflect.DeepEqual(args, []any{performanceTestSQLID})) {
				t.Fatal(cache, args)
			}

			target := PlanTarget{Source: PlanCursor, SQLID: performanceTestSQLID, ChildNumber: &child, Format: PlanAllStatsLast}
			sql, args, err := PlanLinesStatement(PlanLinesOptions{OracleVersion: tc.version, Target: target})
			if (err == nil) != tc.cache || tc.cache && (!strings.Contains(sql, "DISPLAY_CURSOR(:1, :2, :3)") ||
				!reflect.DeepEqual(args, []any{performanceTestSQLID, uint32(0), "ALLSTATS LAST -PEEKED_BINDS"})) {
				t.Fatal(sql, args, err)
			}
			target = PlanTarget{Source: PlanBaseline, SQLHandle: "SQL_test", PlanName: "SQL_PLAN_test"}
			sql, args, err = PlanLinesStatement(PlanLinesOptions{OracleVersion: tc.version, Target: target})
			if (err == nil) != tc.baseline || tc.baseline && (!strings.Contains(sql, "DISPLAY_SQL_PLAN_BASELINE(:1, :2, :3)") ||
				!reflect.DeepEqual(args, []any{"SQL_test", "SQL_PLAN_test", "TYPICAL -PEEKED_BINDS"})) {
				t.Fatal(sql, args, err)
			}

			scope := HistoryScope{DBID: 17, InstanceNumber: 2, AfterSnapshot: 40, ThroughSnapshot: 50}
			target = PlanTarget{Source: PlanAWR, SQLID: performanceTestSQLID, DBID: 17, PlanHashValue: 123}
			if tc.con {
				scope.ContainerDBID = &container
			}
			sql, args, err = SQLHistoryStatement(SQLHistoryOptions{OracleVersion: tc.version, SQLID: performanceTestSQLID, Scope: scope, DiagnosticsPackAuthorized: true})
			if (err == nil) != tc.history || tc.history && (!strings.Contains(sql, "h.EXECUTIONS_DELTA") ||
				!strings.Contains(sql, "h.SNAP_ID > TO_NUMBER(:4) AND h.SNAP_ID <= TO_NUMBER(:5)") ||
				strings.Contains(sql, "AND h.CON_DBID = :6") != tc.con || !reflect.DeepEqual(args[:5], []any{performanceTestSQLID, uint32(17), uint32(2), "40", "50"})) {
				t.Fatal(sql, args, err)
			}
			if tc.con {
				target.ContainerDBID = &container
			}
			sql, args, err = PlanLinesStatement(PlanLinesOptions{OracleVersion: tc.version, Target: target, DiagnosticsPackAuthorized: true})
			if (err == nil) != (tc.awrDisplay != "") || tc.awrDisplay != "" && !strings.Contains(sql, tc.awrDisplay) {
				t.Fatal(sql, args, err)
			}
		})
	}
}

func TestAWRAuthorizationPrecedesRead(t *testing.T) {
	reader := fixtureReader(func(context.Context, session.Statement) (session.Result, error) {
		t.Fatal("used reader before AWR authorization")
		return session.Result{}, nil
	})
	if _, err := ReadSQLHistory(t.Context(), reader, SQLHistoryRequest{}); !errors.Is(err, ErrDiagnosticsPackRequired) {
		t.Fatal(err)
	}
	if data, err := SQLHistoryJSON(t.Context(), nil, SQLHistoryOptions{}, rowset.Limits{}); data != nil || !errors.Is(err, ErrDiagnosticsPackRequired) {
		t.Fatal(string(data), err)
	}
	opt := PlanLinesOptions{Target: PlanTarget{Source: PlanAWR}}
	if _, err := ReadPlanLines(t.Context(), reader, PlanLinesRequest{Options: opt}); !errors.Is(err, ErrDiagnosticsPackRequired) {
		t.Fatal(err)
	}
	if rows, err := PlanLinesRows(t.Context(), nil, opt); rows != nil || !errors.Is(err, ErrDiagnosticsPackRequired) {
		t.Fatal(rows, err)
	}
}

func TestSQLCacheJSONExactCountersAndLateScopeFailure(t *testing.T) {
	opt := SQLCacheOptions{OracleVersion: "19.3.0.0.0", SQLID: performanceTestSQLID}
	p, err := sqlCachePlan(opt)
	if err != nil {
		t.Fatal(err)
	}
	const large = "123456789012345678901"
	columns := make([]string, 0, len(p.schema))
	values := make([]driver.Value, 0, len(p.schema))
	cells := map[string]driver.Value{
		"INSTANCE_NUMBER": "2", "SQL_ID": performanceTestSQLID, "CHILD_NUMBER": "0",
		"CHILD_ADDRESS": "ABCD", "EXECUTIONS": large, "CON_ID": "3", "PLAN_HASH_VALUE": "4294967295",
	}
	var idIndex int
	for i, column := range p.schema {
		columns = append(columns, column.Name)
		values = append(values, cells[column.Name])
		if column.Name == "SQL_ID" {
			idIndex = i
		}
	}
	step := testsql.Step{SQL: p.sql, Columns: columns, Values: [][]driver.Value{values}}
	db, state := testsql.New(t, step)
	data, err := SQLCacheJSON(t.Context(), db, opt, rowset.Limits{})
	var envelope struct {
		Provenance SQLProvenance `json:"provenance"`
		Data       rowset.Table  `json:"data"`
	}
	if err != nil || json.Unmarshal(data, &envelope) != nil ||
		!envelope.Provenance.Complete || envelope.Provenance.Source != "GV$SQL" || envelope.Provenance.SQLID != performanceTestSQLID ||
		!strings.Contains(string(data), "\""+large+"\"") || !reflect.DeepEqual(envelope.Data.Rows[0][5:7], []any{nil, nil}) ||
		state.Closed() != 1 {
		t.Fatal(string(data), err)
	}

	second := append([]driver.Value(nil), values...)
	second[idIndex] = "0000000000000"
	step.Values = append(step.Values, second)
	db, state = testsql.New(t, step)
	data, err = SQLCacheJSON(t.Context(), db, opt, rowset.Limits{})
	if data != nil || !errors.Is(err, ErrInvalidEvidence) || state.Closed() != 1 {
		t.Fatal(string(data), err, state.Closed())
	}
}

func TestSQLHistoryDecodeKeepsSignedDeltasAndRequiresCompleteRead(t *testing.T) {
	container := uint32(42)
	options := SQLHistoryOptions{OracleVersion: "19.3.0.0.0", SQLID: performanceTestSQLID, DiagnosticsPackAuthorized: true,
		Scope: HistoryScope{DBID: 17, InstanceNumber: 2, ContainerDBID: &container, AfterSnapshot: 40, ThroughSnapshot: 50}}
	p, err := sqlHistoryPlan(options)
	if err != nil {
		t.Fatal(err)
	}
	values := map[string]session.Value{
		"SNAP_ID": {Text: "41"}, "SQL_ID": {Text: performanceTestSQLID}, "PLAN_HASH_VALUE": {Text: "123"},
		"CON_ID": {Text: "3"}, "EXECUTIONS_DELTA": {Text: "-2"}, "ELAPSED_TIME_DELTA": {Text: "123456789012345678901"},
	}
	var result session.Result
	var row []session.Value
	for _, column := range p.schema {
		result.Columns = append(result.Columns, column.Name)
		value, ok := values[column.Name]
		if !ok {
			value = session.Value{Null: true}
		}
		row = append(row, value)
	}
	result.Rows = [][]session.Value{row}
	decoded, err := DecodeSQLHistory(result, options)
	if err != nil || decoded.Provenance.Complete || decoded.Rows[0].Deltas.Executions.Text != "-2" ||
		decoded.Rows[0].Deltas.ElapsedMicros.Text != "123456789012345678901" || !decoded.Rows[0].IntervalEnd.Null {
		t.Fatal(decoded, err)
	}
	ref, err := reference.NewReference("unit", "facts", "history", 1)
	if err != nil {
		t.Fatal(err)
	}
	reader := fixtureReader(func(_ context.Context, got session.Statement) (session.Result, error) {
		if got.Reference != ref || got.Text != p.sql || !reflect.DeepEqual(got.Args, p.args) {
			t.Fatal(got)
		}
		return result, nil
	})
	facts, err := ReadSQLHistory(t.Context(), reader, SQLHistoryRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err)
	}
}
