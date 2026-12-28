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

func TestStorageSettingsStatementScopes(t *testing.T) {
	for _, tc := range []struct {
		scope                    StorageScope
		view, required, excluded string
	}{
		{TableStorage, "DBA_TABLES", "d.COMPRESS_FOR AS COMPRESS_FOR", "PREFIX_LENGTH"},
		{TableStorageDefault, "DBA_PART_TABLES", "d.DEF_COMPRESS_FOR AS COMPRESS_FOR", "PREFIX_LENGTH"},
		{TableStoragePartition, "DBA_TAB_PARTITIONS", "d.COMPRESSION AS COMPRESSION", "PREFIX_LENGTH"},
		{TableStorageSubpart, "DBA_TAB_SUBPARTITIONS", "d.SUBPARTITION_NAME AS SUBPARTITION_NAME", "PREFIX_LENGTH"},
		{IndexStorage, "DBA_INDEXES", "d.PREFIX_LENGTH AS PREFIX_LENGTH", "COMPRESS_FOR"},
		{IndexStoragePartition, "DBA_IND_PARTITIONS", "d.COMPRESSION AS COMPRESSION", "PREFIX_LENGTH"},
		{IndexStorageSubpart, "DBA_IND_SUBPARTITIONS", "d.COMPRESSION AS COMPRESSION", "PREFIX_LENGTH"},
		{LOBStorage, "DBA_LOBS", "d.IN_ROW AS IN_ROW", "DBA_SEGMENTS"},
		{LOBStorageDefault, "DBA_PART_LOBS", "d.DEF_COMPRESS AS COMPRESSION", "DBA_SEGMENTS"},
		{LOBStoragePartition, "DBA_LOB_PARTITIONS", "d.COMPRESSION AS COMPRESSION", "DBA_SEGMENTS"},
		{LOBStorageSubpart, "DBA_LOB_SUBPARTITIONS", "LEFT JOIN SYS.DBA_TAB_SUBPARTITIONS", "DBA_SEGMENTS"},
	} {
		t.Run(string(tc.scope), func(t *testing.T) {
			for _, version := range []string{"12.1.0.2.0", "12.2.0.1.0", "18.1.0.0.0", "19.3.0.0.0", "21.3.0.0.0", "23.9.0.0.0", "23.26.4.1.0"} {
				options := StorageSettingsOptions{OracleVersion: version, Scope: tc.scope, Owner: "Case Owner"}
				sql, args, err := StorageSettingsStatement(options)
				if err != nil || !reflect.DeepEqual(args, []any{"Case Owner"}) || !strings.Contains(sql, "FROM SYS."+tc.view+" d") ||
					!strings.Contains(sql, tc.required) || !strings.Contains(sql, "AS SOURCE_CON_ID") ||
					strings.Contains(sql, tc.excluded) || strings.Contains(sql, "Case Owner") || strings.Contains(sql, ":2") {
					t.Fatalf("%s: %s %v %v", version, sql, args, err)
				}
			}
		})
	}
}

func TestStorageSettingsLegacyProjection(t *testing.T) {
	for _, tc := range []struct {
		version     string
		scope       StorageScope
		excluded    string
		unsupported bool
	}{
		{"9.2.0.8.0", TableStorage, "", true},
		{"9.2.0.8.0", LOBStorage, "d.TABLESPACE_NAME", false},
		{"9.2.0.8.0", TableStorageDefault, "DEF_COMPRESS_FOR", false},
		{"10.1.0.5.0", TableStorage, "COMPRESS_FOR", false},
		{"10.2.0.5.0", TableStoragePartition, "", true},
		{"10.2.0.5.0", IndexStorageSubpart, "", true},
		{"10.2.0.5.0", LOBStoragePartition, "d.SECUREFILE", false},
		{"11.1.0.7.0", LOBStorageDefault, "SOURCE_CON_ID", false},
		{"11.2.0.4.0", IndexStorageSubpart, "PREFIX_LENGTH", false},
		{"26.1.0.0.0", LOBStorage, "", true},
	} {
		t.Run(tc.version+" "+string(tc.scope), func(t *testing.T) {
			sql, args, err := StorageSettingsStatement(StorageSettingsOptions{OracleVersion: tc.version, Scope: tc.scope, Owner: "APP", Object: "Mixed Name"})
			if tc.unsupported {
				if !errors.Is(err, ErrUnsupportedVersion) || sql != "" || args != nil {
					t.Fatalf("executed unsupported source: %s %v %v", sql, args, err)
				}
				return
			}
			if err != nil || !reflect.DeepEqual(args, []any{"APP", "Mixed Name"}) || strings.Contains(sql, tc.excluded) || strings.Contains(sql, "SOURCE_CON_ID") || !strings.Contains(sql, "NLSSORT(:2") {
				t.Fatalf("wrong legacy selection: %s %v %v", sql, args, err)
			}
		})
	}
}

func storageTestInput(t *testing.T, opts StorageSettingsOptions, fields map[string]string) session.Result {
	t.Helper()
	p, err := storageSettingsPlan(opts)
	if err != nil {
		t.Fatal(err)
	}
	data := session.Result{Rows: [][]session.Value{make([]session.Value, len(p.schema))}}
	for i, column := range p.schema {
		data.Columns = append(data.Columns, column.Name)
		text, present := fields[column.Name]
		data.Rows[0][i] = session.Value{Text: text, Null: !present}
	}
	return data
}

func TestStorageSettingsDecodeScopeAndNull(t *testing.T) {
	options := StorageSettingsOptions{OracleVersion: "23.26", Scope: LOBStorageSubpart, Owner: "APP", Object: "Docs"}
	data := storageTestInput(t, options, map[string]string{
		"OWNER": "APP", "OBJECT_NAME": "Docs", "COLUMN_NAME": strings.Repeat("X", 144), "SUBPARTITION_NAME": "P_B",
		"LOB_PARTITION_NAME": "SYS_LOB_P12", "SOURCE_CON_ID": "77", "IN_ROW": "NO", "COMPRESSION": "HIGH",
	})
	result, err := DecodeStorageSettings(data, options)
	if err != nil || result.Provenance.Complete || len(result.Rows) != 1 {
		t.Fatalf("wrong decoded result: %+v %v", result, err)
	}
	row := result.Rows[0]
	if !row.Partition.Null || row.Subpartition.Text != "P_B" || row.SourceContainerID.Text != "77" ||
		row.InRow.Text != "NO" || row.Compression.Text != "HIGH" || row.Encrypt == nil || !row.Encrypt.Null ||
		row.PrefixLength != nil || row.LOBPartition.Text != "SYS_LOB_P12" || len(row.Column.Text) != 144 {
		t.Fatalf("lost raw or optional findings: %+v", row)
	}
	corrupt := append([]session.Value(nil), data.Rows[0]...)
	corrupt[0] = session.Value{Text: "app"}
	data.Rows = append(data.Rows, corrupt)
	if result, err = DecodeStorageSettings(data, options); !errors.Is(err, ErrInvalidEvidence) || result.Rows != nil {
		t.Fatalf("admitted foreign owner or exposed successful prefix: %+v %v", result, err)
	}
}

func TestStorageSettingsReadsSchemaBeyondTableLimit(t *testing.T) {
	options := StorageSettingsOptions{OracleVersion: "19.3", Scope: LOBStorage, Owner: "APP"}
	data := storageTestInput(t, options, map[string]string{
		"OWNER": "APP", "OBJECT_NAME": "T000", "COLUMN_NAME": "C", "SOURCE_CON_ID": "3", "IN_ROW": "YES", "COMPRESSION": "NO", "RETENTION": "900",
	})
	for i := 1; i < 130; i++ {
		row := append([]session.Value(nil), data.Rows[0]...)
		row[1] = session.Value{Text: fmt.Sprintf("T%03d", i)}
		data.Rows = append(data.Rows, row)
	}
	ref := coreReference(t)
	reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		if stmt.Reference != ref || !reflect.DeepEqual(stmt.Args, []any{"APP"}) || strings.Contains(stmt.Text, "DBA_SEGMENTS") {
			t.Fatalf("wrong schema inventory query: %+v", stmt)
		}
		return data, nil
	})
	request := StorageSettingsRequest{Options: options, Reference: ref, Limits: rowset.Limits{MaxRows: 130}}
	got, err := ReadStorageSettings(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || len(got.Rows) != 130 || got.Rows[129].Object.Text != "T129" || got.Rows[129].Retention.Text != "900" {
		t.Fatalf("schema inventory failed: %d rows, %v", len(got.Rows), err)
	}
	request.Limits.MaxRows = 129
	got, err = ReadStorageSettings(t.Context(), reader, request)
	if !errors.Is(err, rowset.ErrCapacity) || got.Provenance.Complete || got.Rows != nil {
		t.Fatalf("capacity accepted: %+v %v", got.Provenance, err)
	}
}

func TestStorageSettingsJSONAtomic(t *testing.T) {
	opts := StorageSettingsOptions{OracleVersion: "23.26", Scope: IndexStoragePartition, Owner: "APP"}
	stmt, _, err := StorageSettingsStatement(opts)
	if err != nil {
		t.Fatal(err)
	}
	data := storageTestInput(t, opts, nil)
	step := testsql.Step{
		SQL: stmt, Columns: data.Columns,
		Values: [][]driver.Value{{"APP", "DOCS_IX", "P2025", "ADVANCED LOW", "YES", int64(77)}},
	}
	db, state := testsql.New(t, step)
	payload, err := StorageSettingsJSON(t.Context(), db, opts, rowset.Limits{})
	var envelope struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Rows [][]jsontext.Value `json:"rows"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(payload, &envelope) != nil || !envelope.Provenance.Complete ||
		len(envelope.Data.Rows) != 1 || len(envelope.Data.Rows[0]) != 6 ||
		string(envelope.Data.Rows[0][5]) != "77" || state.Closed() != 1 {
		t.Fatalf("wrong complete JSON: %s %v", payload, err)
	}
	cause := errors.New("terminal cursor failure")
	step.NextErr = cause
	db, state = testsql.New(t, step)
	if payload, err = StorageSettingsJSON(t.Context(), db, opts, rowset.Limits{}); len(payload) != 0 ||
		!errors.Is(err, cause) || state.Closed() != 1 {
		t.Fatalf("incomplete JSON or cursor leak: %s %v", payload, err)
	}
}

func TestStorageSettingsPartitionAndFilterProvenance(t *testing.T) {
	for _, composite := range []string{"YES", "NO"} {
		opts := StorageSettingsOptions{OracleVersion: "19.3", Scope: TableStoragePartition, Owner: "APP", Object: "DOCS"}
		data := storageTestInput(t, opts, map[string]string{"OWNER": "APP", "OBJECT_NAME": "DOCS", "PARTITION_NAME": "P1", "COMPRESSION": "ENABLED", "COMPOSITE": composite, "SOURCE_CON_ID": "3"})
		result, err := DecodeStorageSettings(data, opts)
		if err != nil || len(result.Rows) != 1 || result.Rows[0].Composite == nil ||
			result.Rows[0].Composite.Text != composite || result.Provenance.Table != "DOCS" || result.Provenance.Index != "" {
			t.Fatalf("lost table partition scope or composite flag: %+v %v", result, err)
		}
	}
	opts := StorageSettingsOptions{OracleVersion: "19.3", Scope: IndexStorage, Owner: "APP", Object: "DOCS_IX"}
	data := storageTestInput(t, opts, map[string]string{"OWNER": "APP", "OBJECT_NAME": "DOCS_IX", "COMPRESSION": "ENABLED", "PREFIX_LENGTH": "2", "SOURCE_CON_ID": "3"})
	got, err := DecodeStorageSettings(data, opts)
	if err != nil || got.Provenance.Table != "" || got.Provenance.Index != "DOCS_IX" || len(got.Rows) != 1 || got.Rows[0].PrefixLength.Text != "2" {
		t.Fatalf("incorrect index provenance or prefix: %+v %v", got, err)
	}
	data.Rows[0][1].Text = "DOCS"
	if _, err := DecodeStorageSettings(data, opts); !errors.Is(err, ErrInvalidEvidence) {
		t.Fatalf("accepted table name as index filter: %v", err)
	}
	opts = StorageSettingsOptions{OracleVersion: "11.1.0.7.0", Scope: LOBStorageDefault, Owner: "APP"}
	data = storageTestInput(t, opts, map[string]string{"OWNER": "APP", "OBJECT_NAME": "DOCS", "COLUMN_NAME": "BODY", "PCTVERSION": "12", "IN_ROW": "YES"})
	got, err = DecodeStorageSettings(data, opts)
	if err != nil || len(got.Rows) != 1 || got.Rows[0].PctVersion == nil ||
		got.Rows[0].PctVersion.Text != "12" || got.Rows[0].SourceContainerID != nil {
		t.Fatalf("lost 11.1 DEF_PCTVERSION or changed pre-CDB shape: %+v %v", got, err)
	}
}
