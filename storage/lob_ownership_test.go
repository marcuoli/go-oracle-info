package storage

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

type lobOwnershipTestReader func(context.Context, session.Statement) (session.Result, error)

func (r lobOwnershipTestReader) Query(ctx context.Context, statement session.Statement) (session.Result, error) {
	return r(ctx, statement)
}

func TestLOBOwnershipSelectsBoundScopeAndDictionaryRelationships(t *testing.T) {
	for _, version := range []string{"9.2.0.8", "10.1.0.5", "10.2.0.5", "11.1.0.7", "11.2.0.4", "12.1.0.2", "12.2.0.1", "18.3", "19.3", "21.3", "23.4", "23.26.4"} {
		options := LOBOwnershipOptions{OracleVersion: version, Owner: "Exact Owner", Table: "Exact Table"}
		statement, args, err := LOBOwnershipStatement(options)
		wantPartitioned := !strings.HasPrefix(version, "9.")
		if err != nil || !strings.Contains(statement, "FROM DBA_LOBS") || !strings.Contains(statement, "JOIN DBA_LOB_PARTITIONS") ||
			!strings.Contains(statement, "JOIN DBA_LOB_SUBPARTITIONS") || !strings.Contains(statement, "LEFT JOIN selected_partitions") ||
			strings.Contains(statement, "Exact ") || !reflect.DeepEqual(args, []any{options.Owner, options.Table}) ||
			strings.Contains(statement, "COLUMN_NAME AS COLUMN_NAME,\n        PARTITIONED AS PARTITIONED") != wantPartitioned ||
			(strings.Contains(statement, "SOURCE_CON_ID") != !(strings.HasPrefix(version, "9.") || strings.HasPrefix(version, "10.") || strings.HasPrefix(version, "11."))) {
			t.Fatalf("%s: %q %v %v", version, statement, args, err)
		}
	}
	if statement, _, err := LOBOwnershipStatement(LOBOwnershipOptions{OracleVersion: "19.3", Owner: "APP"}); statement != "" || !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(statement, err)
	}
}

func TestLOBOwnershipPreservesPotentialMappings(t *testing.T) {
	options := LOBOwnershipOptions{OracleVersion: "19.3", Owner: "APP", Table: "Docs"}
	columns := strings.Fields("MAPPING_LEVEL OWNER TABLE_NAME COLUMN_NAME PARTITIONED TABLE_PARTITION_NAME TABLE_SUBPARTITION_NAME DATA_SEGMENT_NAME INDEX_SEGMENT_NAME DATA_MEMBER_NAME INDEX_MEMBER_NAME SOURCE_CON_ID")
	row := func(level, parent, child, data, index string) []session.Value {
		optionalName := func(name string) session.Value { return session.Value{Text: name, Null: name == ""} }
		return []session.Value{{Text: level}, {Text: "APP"}, {Text: "Docs"}, {Text: "Attachment"}, {Text: "YES"}, optionalName(parent), optionalName(child),
			{Text: "GeneratedData"}, {Text: "GeneratedIndex"}, optionalName(data), optionalName(index), {Text: "4"}}
	}
	source := session.Result{Columns: columns, Rows: [][]session.Value{
		row("COLUMN", "", "", "", ""), row("PARTITION", "P1", "", "DataP1", "IndexP1"),
		row("SUBPARTITION", "P1", "S1", "DataS1", "IndexS1"), row("SUBPARTITION", "P2", "S1", "DataS1", "IndexS1"),
		row("SUBPARTITION", "", "S2", "DataS2", ""),
	}}
	facts, err := DecodeLOBOwnership(source, options)
	if err != nil || facts.Provenance.Complete || len(facts.Rows) != 5 || facts.Rows[1].TablePartition.Text != "P1" ||
		facts.Rows[2].DataMember.Text != "DataS1" || facts.Rows[3].TablePartition.Text != "P2" ||
		!facts.Rows[4].TablePartition.Null || !facts.Rows[4].IndexMember.Null || facts.Rows[4].SourceContainer.Text != "4" {
		t.Fatal(facts, err)
	}
	ref, err := reference.NewReference("unit", "storage", "lob_ownership", 1)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	reader := lobOwnershipTestReader(func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return source, nil
	})
	facts, err = ReadLOBOwnership(ctx, reader, LOBOwnershipRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || facts.Rows != nil {
		t.Fatal(facts, err)
	}
}

func TestLOBOwnershipJSONRejectsForeignTable(t *testing.T) {
	options := LOBOwnershipOptions{OracleVersion: "19.3", Owner: "APP", Table: "Docs"}
	statement, _, err := LOBOwnershipStatement(options)
	if err != nil {
		t.Fatal(err)
	}
	columns := strings.Fields("MAPPING_LEVEL OWNER TABLE_NAME COLUMN_NAME PARTITIONED TABLE_PARTITION_NAME TABLE_SUBPARTITION_NAME DATA_SEGMENT_NAME INDEX_SEGMENT_NAME DATA_MEMBER_NAME INDEX_MEMBER_NAME SOURCE_CON_ID")
	db, state := testsql.New(t, testsql.Step{SQL: statement, Columns: columns, Values: [][]driver.Value{
		{"COLUMN", "APP", "Docs", "Attachment", "NO", nil, nil, "Data", "Index", nil, nil, int64(4)},
		{"COLUMN", "APP", "Other", "Attachment", "NO", nil, nil, "Data", "Index", nil, nil, int64(4)},
	}})
	payload, err := LOBOwnershipJSON(t.Context(), db, options, rowset.Limits{MaxRows: 4, MaxBytes: 32 << 10})
	if !errors.Is(err, ErrInvalidEvidence) || payload != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err, state.Closed())
	}
}

func TestLegacyLOBMemberOmitsPartitionedFlag(t *testing.T) {
	options := LOBOwnershipOptions{OracleVersion: "9.2", Owner: "APP", Table: "Docs"}
	data := session.Result{
		Columns: strings.Fields("MAPPING_LEVEL OWNER TABLE_NAME COLUMN_NAME TABLE_PARTITION_NAME TABLE_SUBPARTITION_NAME DATA_SEGMENT_NAME INDEX_SEGMENT_NAME DATA_MEMBER_NAME INDEX_MEMBER_NAME"),
		Rows: [][]session.Value{{{Text: "PARTITION"}, {Text: "APP"}, {Text: "Docs"}, {Text: "Attachment"}, {Text: "P1"}, {Null: true},
			{Text: "Data"}, {Text: "Index"}, {Text: "PhysicalP1"}, {Text: "PhysicalIP1"}}},
	}
	result, err := DecodeLOBOwnership(data, options)
	if err != nil || len(result.Rows) != 1 || result.Rows[0].Partitioned != nil || result.Rows[0].SourceContainer != nil ||
		result.Rows[0].TablePartition.Text != "P1" || result.Rows[0].DataMember.Text != "PhysicalP1" {
		t.Fatal(result, err)
	}
}

func TestLOBOwnershipBatch(t *testing.T) {
	o := LOBOwnershipBatchOptions{OracleVersion: "19.3", Owner: "A", Tables: []string{"Docs", "docs"}}
	for _, v := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1.0.1", "12.1.0.2", "12.2", "18.1", "19.3", "21.3", "23.3", "23.26"} {
		opt := o
		opt.OracleVersion = v
		sql, args, err := LOBOwnershipBatchStatement(opt)
		if err != nil || !reflect.DeepEqual(args, []any{"A", "Docs", "docs"}) || strings.Count(sql, "SYS.DBA_") != 3 || strings.Contains(sql, "Docs") || !strings.Contains(sql, "NLSSORT(:3,") {
			t.Fatal(v, sql, args, err)
		}
		old, _, _ := LOBOwnershipStatement(LOBOwnershipOptions{v, "A", "Docs"})
		if strings.Contains(sql, " AS SOURCE_CON_ID") != strings.Contains(old, " AS SOURCE_CON_ID") || strings.Contains(sql, "PARTITIONED AS PARTITIONED, TABLE_PARTITION_NAME") != strings.Contains(old, "PARTITIONED AS PARTITIONED, TABLE_PARTITION_NAME") {
			t.Fatal(v)
		}
	}
	for _, names := range [][]string{nil, {""}, {"T", "T"}, {"X\x00"}, make([]string, 1001)} {
		opt := o
		opt.Tables = names
		if sql, _, err := LOBOwnershipBatchStatement(opt); sql != "" || !errors.Is(err, ErrInvalidRequest) {
			t.Fatal(err)
		}
	}
	cols := strings.Fields("MAPPING_LEVEL OWNER TABLE_NAME COLUMN_NAME PARTITIONED TABLE_PARTITION_NAME TABLE_SUBPARTITION_NAME DATA_SEGMENT_NAME INDEX_SEGMENT_NAME DATA_MEMBER_NAME INDEX_MEMBER_NAME SOURCE_CON_ID")
	row := func(table string) []session.Value {
		return []session.Value{{Text: "COLUMN"}, {Text: "A"}, {Text: table}, {Text: "Payload"}, {Text: "NO"}, {Null: true}, {Null: true}, {Text: "Data"}, {Text: "Index"}, {Null: true}, {Null: true}, {Text: "3"}}
	}
	src := session.Result{Columns: cols, Rows: [][]session.Value{row("Docs"), row("docs")}}
	facts, err := DecodeLOBOwnershipBatch(src, o)
	if err != nil || facts.Provenance.Complete || len(facts.Rows) != 2 || facts.Rows[1].Table.Text != "docs" {
		t.Fatal(facts, err)
	}
	ref, _ := reference.NewReference("unit", "storage", "batch", 1)
	req := LOBOwnershipBatchRequest{Options: o, Reference: ref}
	reader := lobOwnershipTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		if !reflect.DeepEqual(stmt.Args, []any{"A", "Docs", "docs"}) || stmt.Reference != ref {
			t.Fatal(stmt)
		}
		return src, nil
	})
	req.Limits.MaxRows = 1
	if f, err := ReadLOBOwnershipBatch(t.Context(), reader, req); !errors.Is(err, rowset.ErrCapacity) || f.Rows != nil {
		t.Fatal(f, err)
	}
	req.Limits = rowset.Limits{}
	for j, bad := range map[int]string{1: "a", 2: "DOCS", 11: "4"} {
		src.Rows[1] = row("docs")
		src.Rows[1][j].Text = bad
		if f, err := ReadLOBOwnershipBatch(t.Context(), reader, req); !errors.Is(err, ErrInvalidEvidence) || f.Rows != nil {
			t.Fatal(f, err)
		}
	}
	src.Rows = nil
	empty, err := ReadLOBOwnershipBatch(t.Context(), reader, req)
	if err != nil || !empty.Provenance.Complete || !reflect.DeepEqual(empty.Provenance.Tables, o.Tables) || len(empty.Rows) != 0 {
		t.Fatal(empty, err)
	}
	sql, _, _ := LOBOwnershipBatchStatement(o)
	step := testsql.Step{SQL: sql, Columns: cols, Values: [][]driver.Value{{"COLUMN", "A", "Docs", "Payload", "NO", nil, nil, "Data", "Index", nil, nil, int64(3)}}}
	db, state := testsql.New(t, step)
	rows, err := LOBOwnershipBatchRows(t.Context(), db, o)
	if err != nil || state.Closed() != 0 || !rows.Next() || rows.Close() != nil || state.Closed() != 1 {
		t.Fatal(err)
	}
	db, state = testsql.New(t, step)
	if b, err := LOBOwnershipBatchJSON(t.Context(), db, o, rowset.Limits{}); err != nil || len(b) == 0 || state.Closed() != 1 {
		t.Fatal(string(b), err)
	}
	step.Values = append(step.Values, []driver.Value{"COLUMN", "A", "other", "Payload", "NO", nil, nil, "Data", "Index", nil, nil, int64(3)})
	db, state = testsql.New(t, step)
	if b, err := LOBOwnershipBatchJSON(t.Context(), db, o, rowset.Limits{}); !errors.Is(err, ErrInvalidEvidence) || b != nil || state.Closed() != 1 {
		t.Fatal(string(b), err)
	}
}
