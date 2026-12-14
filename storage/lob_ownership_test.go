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
