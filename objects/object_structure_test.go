package objects

import (
	"context"
	"database/sql/driver"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func TestStructureDictionaryScopes(t *testing.T) {
	for _, tc := range []struct {
		scope                           StructureScope
		source, owner, name, attributes string
	}{
		{StructureObjectOrigins, "DBA_OBJECTS", "OWNER", "OBJECT_NAME", "OBJECT_TYPE SUBOBJECT_NAME GENERATED SECONDARY EDITION_NAME"},
		{StructureTableLayouts, "DBA_PART_TABLES", "OWNER", "TABLE_NAME", "PARTITIONING_TYPE SUBPARTITIONING_TYPE PARTITION_COUNT PARTITIONING_KEY_COUNT SUBPARTITIONING_KEY_COUNT REF_PTN_CONSTRAINT_NAME INTERVAL AUTOLIST"},
		{StructureTableMembers, "DBA_TAB_PARTITIONS", "TABLE_OWNER", "TABLE_NAME", "PARTITION_NAME PARTITION_POSITION SUBPARTITION_COUNT COMPOSITE INTERVAL HIGH_VALUE_LENGTH HIGH_VALUE"},
		{StructureTableSubmembers, "DBA_TAB_SUBPARTITIONS", "TABLE_OWNER", "TABLE_NAME", "PARTITION_NAME SUBPARTITION_NAME SUBPARTITION_POSITION HIGH_VALUE_LENGTH HIGH_VALUE"},
		{StructurePartitionKeys, "DBA_PART_KEY_COLUMNS", "OWNER", "NAME", "OBJECT_TYPE COLUMN_NAME COLUMN_POSITION"},
		{StructureSubpartitionKeys, "DBA_SUBPART_KEY_COLUMNS", "OWNER", "NAME", "OBJECT_TYPE COLUMN_NAME COLUMN_POSITION"},
		{StructureIndexLayouts, "DBA_PART_INDEXES", "OWNER", "INDEX_NAME", "TABLE_NAME LOCALITY ALIGNMENT PARTITIONING_TYPE SUBPARTITIONING_TYPE PARTITION_COUNT PARTITIONING_KEY_COUNT SUBPARTITIONING_KEY_COUNT"},
		{StructureIndexMembers, "DBA_IND_PARTITIONS", "INDEX_OWNER", "INDEX_NAME", "PARTITION_NAME PARTITION_POSITION SUBPARTITION_COUNT COMPOSITE HIGH_VALUE_LENGTH HIGH_VALUE"},
		{StructureIndexSubmembers, "DBA_IND_SUBPARTITIONS", "INDEX_OWNER", "INDEX_NAME", "PARTITION_NAME SUBPARTITION_NAME SUBPARTITION_POSITION HIGH_VALUE_LENGTH HIGH_VALUE"},
		{StructureIndexColumns, "DBA_IND_COLUMNS", "INDEX_OWNER", "INDEX_NAME", "TABLE_OWNER TABLE_NAME COLUMN_NAME COLUMN_POSITION DESCEND"},
		{StructureIndexExpressions, "DBA_IND_EXPRESSIONS", "INDEX_OWNER", "INDEX_NAME", "TABLE_OWNER TABLE_NAME COLUMN_POSITION COLUMN_EXPRESSION"},
		{StructureConstraintColumns, "DBA_CONS_COLUMNS", "OWNER", "CONSTRAINT_NAME", "TABLE_NAME COLUMN_NAME POSITION"},
		{StructureConstraintDefinitions, "DBA_CONSTRAINTS", "OWNER", "CONSTRAINT_NAME", "TABLE_NAME CONSTRAINT_TYPE GENERATED R_OWNER R_CONSTRAINT_NAME DELETE_RULE DEFERRABLE DEFERRED INDEX_OWNER INDEX_NAME ORIGIN_CON_ID SEARCH_CONDITION"},
		{StructureIdentitySequences, "DBA_TAB_IDENTITY_COLS", "OWNER", "TABLE_NAME", "COLUMN_NAME GENERATION_TYPE SEQUENCE_NAME"},
		{StructureVirtualColumns, "DBA_TAB_COLS", "OWNER", "TABLE_NAME", "COLUMN_NAME HIDDEN_COLUMN USER_GENERATED VIRTUAL_COLUMN DATA_TYPE DEFAULT_LENGTH DATA_DEFAULT"},
		{StructureAuxiliaryTables, "DBA_TABLES", "OWNER", "TABLE_NAME", "IOT_TYPE IOT_NAME NESTED SECONDARY"},
		{StructureNestedStorage, "DBA_NESTED_TABLES", "OWNER", "TABLE_NAME", "PARENT_TABLE_NAME PARENT_TABLE_COLUMN"},
		{StructureMaterializedViewLogs, "DBA_MVIEW_LOGS", "LOG_OWNER", "LOG_TABLE", "MASTER"},
		{StructureSecondaryObjects, "DBA_SECONDARY_OBJECTS", "SECONDARY_OBJECT_OWNER", "SECONDARY_OBJECT_NAME", "INDEX_OWNER INDEX_NAME SECONDARY_OBJDATA_TYPE"},
	} {
		t.Run(string(tc.scope), func(t *testing.T) {
			for _, version := range []string{"9.2.0.8.0", "10.1.0.5.0", "10.2.0.5.0", "11.1.0.7.0", "11.2.0.4.0", "12.1.0.2.0", "12.2.0.1.0", "18.1", "26.1", "23ai", "19", ""} {
				q, args, err := ObjectStructureStatement(ObjectStructureOptions{OracleVersion: version, Owner: "HR", Scope: tc.scope})
				if !errors.Is(err, ErrUnsupportedVersion) || q != "" || args != nil {
					t.Fatalf("unsupported release %q: %q %v %v", version, q, args, err)
				}
			}
			for _, version := range []string{"19.3.0.0.0", "21.3", "23.4", "23.26.4.1.0"} {
				o := ObjectStructureOptions{OracleVersion: version, Owner: "A'B", Scope: tc.scope}
				q, args, err := ObjectStructureStatement(o)
				if err != nil || !reflect.DeepEqual(args, []any{o.Owner}) || strings.Contains(q, o.Owner) || !strings.Contains(q, " FROM SYS."+tc.source+" d WHERE NLSSORT(d."+tc.owner+", 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY')") ||
					!strings.Contains(q, "d."+tc.name+" AS OBJECT_NAME") || !strings.Contains(q, " AS SOURCE_CON_ID") {
					t.Fatalf("%s invalid selection: %q %v %v", version, q, args, err)
				}
				if tc.scope == StructureVirtualColumns && !strings.Contains(q, "d.VIRTUAL_COLUMN = 'YES'") {
					t.Fatal("ordinary defaults admitted")
				}
				data := session.Result{Columns: append([]string{"OWNER", "OBJECT_NAME", "SOURCE_CON_ID"}, strings.Fields(strings.NewReplacer("HIGH_VALUE_LENGTH HIGH_VALUE", "HIGH_VALUE_LENGTH HIGH_VALUE_LENGTH_UNIT HIGH_VALUE", "DEFAULT_LENGTH DATA_DEFAULT", "DEFAULT_LENGTH DEFAULT_LENGTH_UNIT DATA_DEFAULT").Replace(tc.attributes))...)}
				values := make([]session.Value, len(data.Columns))
				for i, col := range data.Columns {
					switch col {
					case "OWNER":
						values[i].Text = o.Owner
					case "OBJECT_NAME":
						values[i].Text = "MiXeD"
					case "SOURCE_CON_ID":
						values[i].Text = "77"
					case "COLUMN_POSITION", "PARTITION_POSITION", "SUBPARTITION_POSITION", "POSITION", "PARTITION_COUNT", "SUBPARTITION_COUNT", "HIGH_VALUE_LENGTH", "DEFAULT_LENGTH", "PARTITIONING_KEY_COUNT", "SUBPARTITIONING_KEY_COUNT":
						values[i].Text = "2"
					case "HIGH_VALUE_LENGTH_UNIT", "DEFAULT_LENGTH_UNIT":
						values[i].Text = "AL32UTF8_BYTES"
						continue
					case "HIGH_VALUE", "DATA_DEFAULT":
						values[i].Text = "XY"
					default:
						values[i].Text = "X"
					}
					if i > 2 && !strings.Contains(q, "d."+col+" AS "+col) {
						t.Fatalf("missing %s in %s", col, q)
					}
				}
				data.Rows = [][]session.Value{values, values}
				got, err := DecodeObjectStructure(data, o)
				if err == nil && len(got.Rows) == 2 {
					for _, field := range []struct {
						col string
						val *session.Value
					}{{"PARTITION_COUNT", got.Rows[0].PartitionCount}, {"SUBPARTITION_COUNT", got.Rows[0].SubpartitionCount}} {
						expected := strings.Contains(" "+tc.attributes+" ", " "+field.col+" ")
						if expected != (field.val != nil) || field.val != nil && field.val.Text != "2" {
							t.Fatalf("%s projection %v", field.col, field.val)
						}
					}
				}
				if err != nil || got.Provenance.Complete || got.Provenance.Source != tc.source || len(got.Rows) != 2 || got.Rows[0].Object.Text != "MiXeD" || got.Rows[1].Scope != tc.scope {
					t.Fatalf("%s scope: %+v %v", version, got, err)
				}
			}
		})
	}
	for _, o := range []ObjectStructureOptions{{"19.3", "", StructureIndexColumns}, {"19.3", "A", "db_users"}, {"19.3", "A\x00", StructureIdentitySequences}} {
		if q, args, err := ObjectStructureStatement(o); !errors.Is(err, ErrInvalidRequest) || q != "" || args != nil {
			t.Fatalf("invalid request emitted %q", q)
		}
	}
}

func TestStructurePreservesEvidence(t *testing.T) {
	o := ObjectStructureOptions{"19.3", "HR", StructureIndexExpressions}
	expr := "UPPER(\"a / b\") || 'X  Y'"
	data := session.Result{Columns: []string{"OWNER", "OBJECT_NAME", "SOURCE_CON_ID", "TABLE_OWNER", "TABLE_NAME", "COLUMN_POSITION", "COLUMN_EXPRESSION"},
		Rows: [][]session.Value{{{Text: "HR"}, {Text: "I"}, {Text: "3"}, {Text: "APP"}, {Text: "T"}, {Text: "1"}, {Text: expr}}}}
	ref := coreReference(t)
	reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		if stmt.Reference != ref || !reflect.DeepEqual(stmt.Args, []any{"HR"}) {
			t.Fatal("reference or binds lost")
		}
		return data, nil
	})
	req := ObjectStructureRequest{Options: o, Reference: ref, Limits: rowset.Limits{MaxRows: 1}}
	if _, err := ReadObjectStructure(t.Context(), datasetTestReader(nil), req); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal("accepted nil reader")
	}
	data.Rows[0][5].Text = "00"
	if _, err := DecodeObjectStructure(data, o); !errors.Is(err, ErrInvalidEvidence) {
		t.Fatal("accepted zero ordinal")
	}
	data.Rows[0][5].Text = "01"
	got, err := ReadObjectStructure(t.Context(), reader, req)
	if err != nil || !got.Provenance.Complete || len(got.Rows) != 1 || got.Rows[0].ColumnPosition.Text != "01" || got.Rows[0].ColumnExpression.Text != expr || got.Rows[0].ColumnName != nil || got.Rows[0].TableOwner.Text != "APP" {
		t.Fatalf("expression: %+v %v", got, err)
	}
	data.Rows[0][6] = session.Value{Null: true}
	got, err = DecodeObjectStructure(data, o)
	if err != nil || got.Rows[0].ColumnExpression == nil || !got.Rows[0].ColumnExpression.Null {
		t.Fatalf("lost NULL: %+v %v", got, err)
	}
	data.Rows = append(data.Rows, append([]session.Value(nil), data.Rows[0]...))
	got, err = ReadObjectStructure(t.Context(), reader, req)
	if !errors.Is(err, rowset.ErrCapacity) || got.Rows != nil || got.Provenance.Complete {
		t.Fatalf("capacity: %+v %v", got, err)
	}
	for i, replacement := range []session.Value{{Text: "hr"}, {Null: true}, {Text: "-1"}, {Null: true}, {Text: ""}, {Text: "0"}, {Text: "invalid", Null: true}} {
		data.Rows[1][i] = replacement
		if partial, err := DecodeObjectStructure(data, o); !errors.Is(err, ErrInvalidEvidence) || partial.Rows != nil {
			t.Fatalf("accepted bad row column %d: %v", i, err)
		}
		data.Rows[1][i] = data.Rows[0][i]
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancelling := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) { cancel(); return data, nil })
	if partial, err := ReadObjectStructure(ctx, cancelling, req); !errors.Is(err, context.Canceled) || partial.Rows != nil {
		t.Fatalf("lost cancellation %v", err)
	}
}

func TestStructureCursors(t *testing.T) {
	o := ObjectStructureOptions{"23.26", "APP", StructureTableMembers}
	q, _, err := ObjectStructureStatement(o)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(q, "d.HIGH_VALUE AS HIGH_VALUE FROM SYS.DBA_TAB_PARTITIONS") {
		t.Fatal("LONG must be last")
	}
	step := testsql.Step{SQL: q, Columns: []string{"OWNER", "OBJECT_NAME", "SOURCE_CON_ID", "PARTITION_NAME", "PARTITION_POSITION", "SUBPARTITION_COUNT", "COMPOSITE", "INTERVAL", "HIGH_VALUE_LENGTH", "HIGH_VALUE_LENGTH_UNIT", "HIGH_VALUE"},
		Values: [][]driver.Value{{"APP", "T", int64(77), "SYS_P8", int64(1), int64(0), "NO", "YES", int64(3), "AL32UTF8_BYTES", "100"}}}
	db, state := testsql.New(t, step, step)
	rows, err := ObjectStructureRows(t.Context(), db, o)
	if err != nil || state.Closed() != 0 || !rows.Next() {
		t.Fatalf("cursor ownership %v", err)
	}
	if err = rows.Close(); err != nil || state.Closed() != 1 {
		t.Fatalf("close %v", err)
	}
	body, err := ObjectStructureJSON(t.Context(), db, o, rowset.Limits{})
	var result struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Rows [][]jsontext.Value `json:"rows"`
		} `json:"data"`
	}
	if err != nil || state.Closed() != 2 || json.Unmarshal(body, &result) != nil || !result.Provenance.Complete || len(result.Data.Rows) != 1 || string(result.Data.Rows[0][4]) != "1" || string(result.Data.Rows[0][10]) != "\"100\"" {
		t.Fatalf("envelope %s %v", body, err)
	}
	cause := errors.New("late error")
	for _, failure := range []string{"iteration", "close", "identity", "truncated"} {
		bad := step
		switch failure {
		case "iteration":
			bad.NextErr = cause
		case "close":
			bad.CloseErr = cause
		case "truncated":
			bad.Values = [][]driver.Value{{"APP", "T", int64(77), "P", int64(1), int64(0), "NO", "NO", int64(5), "AL32UTF8_BYTES", "100"}}
		case "identity":
			bad.Values = [][]driver.Value{{"OTHER", "T", int64(77), "P", int64(1), int64(0), "NO", "NO", nil, "AL32UTF8_BYTES", nil}}
		}
		db, state := testsql.New(t, bad)
		if b, err := ObjectStructureJSON(t.Context(), db, o, rowset.Limits{}); err == nil || len(b) != 0 || state.Closed() != 1 || (failure == "iteration" || failure == "close") && !errors.Is(err, cause) {
			t.Fatalf("%s partial payload %q %v", failure, b, err)
		}
	}
}
func TestStructureVirtualExpressionLength(t *testing.T) {
	o := ObjectStructureOptions{"19.3", "HR", StructureVirtualColumns}
	q, _, err := ObjectStructureStatement(o)
	if err != nil || !strings.Contains(q, "AS DEFAULT_LENGTH_UNIT, d.DATA_DEFAULT AS DATA_DEFAULT FROM") {
		t.Fatalf("projection %s %v", q, err)
	}
	cols := strings.Fields("OWNER OBJECT_NAME SOURCE_CON_ID COLUMN_NAME HIDDEN_COLUMN USER_GENERATED VIRTUAL_COLUMN DATA_TYPE DEFAULT_LENGTH DEFAULT_LENGTH_UNIT DATA_DEFAULT")
	for _, tc := range []struct {
		unit, expr string
		complete   bool
	}{
		{"AL32UTF8_BYTES", "X", false}, {"AL32UTF8_BYTES", "é", true}, {"UNVERIFIED", "X", true},
	} {
		row := []driver.Value{"HR", "T", int64(3), "COL", "YES", "NO", "YES", "VARCHAR2", int64(2), tc.unit, tc.expr}
		db, state := testsql.New(t, testsql.Step{SQL: q, Columns: cols, Values: [][]driver.Value{row}})
		payload, err := ObjectStructureJSON(t.Context(), db, o, rowset.Limits{})
		if state.Closed() != 1 || (err == nil) != tc.complete || (len(payload) > 0) != tc.complete || (!tc.complete && !errors.Is(err, ErrInvalidEvidence)) {
			t.Fatalf("JSON completion %+v %v", tc, err)
		}
		values := make([]session.Value, len(row))
		for i, v := range row {
			values[i].Text = fmt.Sprint(v)
		}
		reader := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
			return session.Result{Columns: cols, Rows: [][]session.Value{values}}, nil
		})
		got, err := ReadObjectStructure(t.Context(), reader, ObjectStructureRequest{Options: o, Reference: coreReference(t)})
		if got.Provenance.Complete != tc.complete || (err == nil) != tc.complete || (!tc.complete && (got.Rows != nil || !errors.Is(err, ErrInvalidEvidence))) {
			t.Fatalf("owned completion %+v %v", tc, err)
		}
		if tc.complete && (got.Rows[0].DataDefault.Text != tc.expr || got.Rows[0].DefaultLengthUnit.Text != tc.unit) {
			t.Fatal("virtual expression changed")
		}
	}
}
