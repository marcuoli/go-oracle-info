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

func TestTablePartitionDefinitionsAndKeysSelection(t *testing.T) {
	for _, version := range []string{"9.2.0.8", "10.1.0.5", "10.2.0.5", "11.1.0.7", "11.2.0.4", "12.1.0.2", "12.2.0.1", "18.3", "19.3", "21.3", "23.4", "23.26.4"} {
		for _, tc := range []struct {
			level        TablePartitionLevel
			source, keys string
		}{
			{TablePartition, "DBA_TAB_PARTITIONS", "DBA_PART_KEY_COLUMNS"},
			{TableSubpartition, "DBA_TAB_SUBPARTITIONS", "DBA_SUBPART_KEY_COLUMNS"},
		} {
			options := TablePartitionOptions{OracleVersion: version, Owner: "Exact Owner", Table: "Exact Table", Level: tc.level}
			statement, args, err := TablePartitionDefinitionsStatement(options)
			wantBound := tc.level == TablePartition || !strings.HasPrefix(version, "9.") && !strings.HasPrefix(version, "10.")
			if err != nil || !strings.Contains(statement, "FROM "+tc.source+" p JOIN DBA_PART_TABLES") ||
				strings.Contains(statement, "p.HIGH_VALUE AS HIGH_VALUE") != wantBound || strings.Contains(statement, "DBA_TAB_STATISTICS") ||
				strings.Contains(statement, "Exact ") || !reflect.DeepEqual(args, []any{options.Owner, options.Table}) {
				t.Fatalf("%s %s: %q %v %v", version, tc.level, statement, args, err)
			}
			statement, args, err = TablePartitionKeysStatement(options)
			if err != nil || !strings.Contains(statement, "FROM "+tc.keys) ||
				!strings.Contains(statement, "k.OBJECT_TYPE = 'TABLE' ORDER BY k.COLUMN_POSITION") ||
				strings.Contains(statement, "Exact ") || !reflect.DeepEqual(args, []any{options.Owner, options.Table}) {
				t.Fatalf("%s %s: %q %v %v", version, tc.level, statement, args, err)
			}
		}
	}
	options := TablePartitionOptions{OracleVersion: "19.3", Owner: "APP", Level: TablePartition}
	if sql, _, err := TablePartitionDefinitionsStatement(options); sql != "" || !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(sql, err)
	}
	options.Table, options.OracleVersion = "T", "26.0"
	if sql, _, err := TablePartitionKeysStatement(options); sql != "" || !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatal(sql, err)
	}
}

func TestTablePartitionDefinitionsPreserveParentAndBound(t *testing.T) {
	options := TablePartitionOptions{OracleVersion: "19.3", Owner: "APP", Table: "Orders", Level: TableSubpartition}
	data := session.Result{Columns: strings.Fields("OWNER TABLE_NAME PARTITION_NAME SUBPARTITION_NAME POSITION PARTITIONING_TYPE SUBPARTITIONING_TYPE HIGH_VALUE_LENGTH HIGH_VALUE_LENGTH_UNIT HIGH_VALUE"),
		Rows: [][]session.Value{
			{{Text: "APP"}, {Text: "Orders"}, {Text: "P1"}, {Text: "S1"}, {Text: "1"}, {Text: "RANGE"}, {Text: "LIST"}, {Text: "5"}, {Text: "AL32UTF8_BYTES"}, {Text: "'a,b'"}},
			{{Text: "APP"}, {Text: "Orders"}, {Text: "P2"}, {Text: "S1"}, {Text: "1"}, {Text: "RANGE"}, {Text: "LIST"}, {Text: "7"}, {Text: "AL32UTF8_BYTES"}, {Text: "DEFAULT"}},
		}}
	got, err := DecodeTablePartitionDefinitions(data, options)
	if err != nil || got.Provenance.Complete || len(got.Rows) != 2 || got.Rows[0].Bound.Text != "'a,b'" || got.Rows[1].Partition.Text != "P2" {
		t.Fatal(got, err)
	}
	ref, err := reference.NewReference("unit", "objects", "table_partition_definition", 1)
	if err != nil {
		t.Fatal(err)
	}
	request := TablePartitionRequest{Options: options, Reference: ref}
	empty := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
		return session.Result{Columns: data.Columns}, nil
	})
	got, err = ReadTablePartitionDefinitions(t.Context(), empty, request)
	if err != nil || !got.Provenance.Complete || got.Rows == nil || len(got.Rows) != 0 {
		t.Fatal(got, err)
	}
	data.Rows[1][2].Text = "P1"
	got, err = DecodeTablePartitionDefinitions(data, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
}

func TestTablePartitionKeysOrdinalAndAtomicJSON(t *testing.T) {
	options := TablePartitionOptions{OracleVersion: "19.3", Owner: "APP", Table: "Orders", Level: TablePartition}
	statement, _, err := TablePartitionKeysStatement(options)
	if err != nil {
		t.Fatal(err)
	}
	columns := strings.Fields("OWNER TABLE_NAME COLUMN_NAME COLUMN_POSITION")
	source := session.Result{Columns: columns, Rows: [][]session.Value{
		{{Text: "APP"}, {Text: "Orders"}, {Text: "b"}, {Text: "1"}},
		{{Text: "APP"}, {Text: "Orders"}, {Text: "A"}, {Text: "2"}},
	}}
	got, err := DecodeTablePartitionKeys(source, options)
	if err != nil || len(got.Rows) != 2 || got.Rows[0].ColumnName.Text != "b" || got.Rows[1].Position.Text != "2" {
		t.Fatal(got, err)
	}
	db, state := testsql.New(t, testsql.Step{SQL: statement, Columns: columns, Values: [][]driver.Value{
		{"APP", "Orders", "b", "1"}, {"APP", "Orders", "A", "1"},
	}})
	payload, err := TablePartitionKeysJSON(t.Context(), db, options, rowset.Limits{MaxRows: 4, MaxBytes: 32 << 10})
	if !errors.Is(err, ErrInvalidEvidence) || payload != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err, state.Closed())
	}
}

func TestTablePartitionBoundRejectsTruncatedUTF8(t *testing.T) {
	options := TablePartitionOptions{OracleVersion: "19.3", Owner: "APP", Table: "Orders", Level: TableSubpartition}
	columns := strings.Fields("OWNER TABLE_NAME PARTITION_NAME SUBPARTITION_NAME POSITION PARTITIONING_TYPE SUBPARTITIONING_TYPE HIGH_VALUE_LENGTH HIGH_VALUE_LENGTH_UNIT HIGH_VALUE")
	data := session.Result{Columns: columns, Rows: [][]session.Value{
		{{Text: "APP"}, {Text: "Orders"}, {Text: "P1"}, {Text: "S1"}, {Text: "1"}, {Text: "RANGE"}, {Text: "LIST"}, {Text: "100"}, {Text: "AL32UTF8_BYTES"}, {Text: "123"}},
	}}
	if got, err := DecodeTablePartitionDefinitions(data, options); !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	statement, _, err := TablePartitionDefinitionsStatement(options)
	if err != nil {
		t.Fatal(err)
	}
	db, state := testsql.New(t, testsql.Step{SQL: statement, Columns: columns, Values: [][]driver.Value{
		{"APP", "Orders", "P1", "S1", "1", "RANGE", "LIST", "100", "AL32UTF8_BYTES", "123"},
	}})
	if payload, err := TablePartitionDefinitionsJSON(t.Context(), db, options, rowset.Limits{MaxRows: 4, MaxBytes: 32 << 10}); !errors.Is(err, ErrInvalidEvidence) || payload != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err, state.Closed())
	}
	data.Rows[0][7].Text = "4"
	data.Rows[0][9].Text = "'é'"
	got, err := DecodeTablePartitionDefinitions(data, options)
	if err != nil || len(got.Rows) != 1 || got.Rows[0].Bound.Text != "'é'" || got.Rows[0].BoundLengthUnit.Text != "AL32UTF8_BYTES" {
		t.Fatal(got, err)
	}
	data.Rows[0][7].Text = "3"
	data.Rows[0][8].Text = "UNVERIFIED"
	got, err = DecodeTablePartitionDefinitions(data, options)
	if err != nil || len(got.Rows) != 1 || got.Rows[0].Bound.Text != "'é'" || got.Rows[0].BoundLengthUnit.Text != "UNVERIFIED" {
		t.Fatal(got, err)
	}
}

func TestLegacySubpartitionDefinitionOmitsBound(t *testing.T) {
	options := TablePartitionOptions{OracleVersion: "10.2", Owner: "APP", Table: "Orders", Level: TableSubpartition}
	data := session.Result{
		Columns: strings.Fields("OWNER TABLE_NAME PARTITION_NAME SUBPARTITION_NAME POSITION PARTITIONING_TYPE SUBPARTITIONING_TYPE"),
		Rows:    [][]session.Value{{{Text: "APP"}, {Text: "Orders"}, {Text: "P1"}, {Text: "S1"}, {Text: "1"}, {Text: "RANGE"}, {Text: "HASH"}}},
	}
	result, err := DecodeTablePartitionDefinitions(data, options)
	if err != nil || len(result.Rows) != 1 || result.Rows[0].Bound != nil || result.Rows[0].BoundLength != nil || result.Rows[0].BoundLengthUnit != nil {
		t.Fatal(result, err)
	}
}
