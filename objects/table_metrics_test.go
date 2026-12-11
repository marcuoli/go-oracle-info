package objects

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

type tableMetricReader func(context.Context, session.Statement) (session.Result, error)

func (r tableMetricReader) Query(ctx context.Context, s session.Statement) (session.Result, error) {
	return r(ctx, s)
}

func TestTableMetricLocalSnapshotAndMetadataGuards(t *testing.T) {
	snapshot := TableSnapshot{SCN: "1234567890123", DBID: "123", ResetlogsSCN: "456", DatabaseName: "PROD", ContainerID: "4", PDBGUID: "89ABCDEF0123456789ABCDEF01234567", PDBIncarnation: "2", PDBResetlogsSCN: "8312"}
	options := TableMetricOptions{OracleVersion: "23.26.4.1.0", Owner: "Case Owner", Table: "T", Kind: MonetarySum, Columns: []TableMetricColumn{{Name: "ORDER-TOTAL", Type: MetricNumber}}, Snapshot: &snapshot}
	sql, args, err := TableMetricStatement(options)
	if err != nil || !reflect.DeepEqual(args, []any{snapshot.SCN}) || strings.Contains(sql, snapshot.SCN) ||
		!strings.Contains(sql, "\"Case Owner\".\"T\" AS OF SCN TO_NUMBER(:1)") || !strings.Contains(sql, "SUM(t.\"ORDER-TOTAL\")") {
		t.Fatal(sql, args, err)
	}
	p, err := selectTableMetric(options)
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := reference.NewReference("fixture", "table_metric", "read", 1)
	req := TableMetricRequest{Options: options, MetadataReference: ref, ScopeReference: ref, Reference: ref}
	identity := session.Result{Columns: strings.Fields("SCN DBID RESETLOGS_SCN DATABASE_NAME CONTAINER_ID PDB_GUID PDB_INCARNATION PDB_RESETLOGS_SCN"),
		Rows: [][]session.Value{{{Null: true}, {Text: snapshot.DBID}, {Text: snapshot.ResetlogsSCN}, {Text: snapshot.DatabaseName}, {Text: snapshot.ContainerID}, {Text: snapshot.PDBGUID}, {Text: snapshot.PDBIncarnation}, {Text: snapshot.PDBResetlogsSCN}}}}
	metadata := session.Result{Columns: strings.Fields("OWNER TABLE_NAME COLUMN_NAME DATA_TYPE DATA_TYPE_OWNER"),
		Rows: [][]session.Value{{{Text: options.Owner}, {Text: options.Table}, {Text: options.Columns[0].Name}, {Text: "NUMBER"}, {Null: true}}}}
	value := session.Result{Columns: strings.Fields("ROW_COUNT NON_NULL_COUNT EXACT_SUM"), Rows: [][]session.Value{{{Text: "4"}, {Text: "2"}, {Text: "12345678901234567890.132"}}}}
	calls := 0
	reader := tableMetricReader(func(_ context.Context, s session.Statement) (session.Result, error) {
		calls++
		switch s.Text {
		case p.scope.sql:
			return identity, nil
		case p.table.sql:
			return metadata, nil
		case p.value.sql:
			return value, nil
		}
		return session.Result{}, errors.New("unexpected statement")
	})
	got, err := ReadTableMetric(t.Context(), reader, req)
	if err != nil || calls != 3 || !got.Complete || got.Endpoint.DBID != "123" || got.Snapshot.SCN != snapshot.SCN ||
		got.Rows[0].Sum.Text != "12345678901234567890.132" {
		t.Fatal(got, calls, err)
	}
	identity.Rows[0][4].Text = "5"
	calls = 0
	got, err = ReadTableMetric(t.Context(), reader, req)
	if !errors.Is(err, ErrTableMetricScope) || calls != 1 || got.Complete {
		t.Fatal(got, calls, err)
	}
	identity.Rows[0][4].Text = snapshot.ContainerID
	identity.Rows[0][6].Text = "3"
	calls = 0
	got, err = ReadTableMetric(t.Context(), reader, req)
	if !errors.Is(err, ErrTableMetricScope) || calls != 1 || got.Complete {
		t.Fatal(got, calls, err)
	}
	identity.Rows[0][6] = session.Value{Null: true}
	calls = 0
	got, err = ReadTableMetric(t.Context(), reader, req)
	if !errors.Is(err, ErrPDBIncarnationUnavailable) || calls != 1 || got.Complete {
		t.Fatal(got, calls, err)
	}
	identity.Rows[0][6] = session.Value{Text: snapshot.PDBIncarnation}
	metadata.Rows[0][3].Text = "BINARY_DOUBLE"
	calls = 0
	got, err = ReadTableMetric(t.Context(), reader, req)
	if !errors.Is(err, ErrTableMetricScope) || calls != 2 || got.Complete {
		t.Fatal(got, calls, err)
	}
}
func TestTableMetricBucketsAndLegacyScope(t *testing.T) {
	options := TableMetricOptions{OracleVersion: "9.2.0.8.0", Owner: "APP", Table: "T", Kind: TimeBuckets,
		Columns: []TableMetricColumn{{Name: "STAMP", Type: MetricTimestampTZ}}, Bucket: BucketMonth, MaxBuckets: 1, Current: true}
	sql, args, err := TableMetricStatement(options)
	if err != nil || !reflect.DeepEqual(args, []any{2}) || !strings.Contains(sql, "SYS_EXTRACT_UTC(t.\"STAMP\")") ||
		!strings.Contains(sql, "ROWNUM <= :1") {
		t.Fatal(sql, args, err)
	}
	scope, err := TableSnapshotStatement(TableSnapshotOptions{OracleVersion: options.OracleVersion})
	if err != nil || strings.Contains(scope, "CURRENT_SCN") || strings.Contains(scope, "DB_UNIQUE_NAME") ||
		strings.Contains(scope, "V$PDBS") || !strings.Contains(scope, "DBMS_FLASHBACK.GET_SYSTEM_CHANGE_NUMBER") {
		t.Fatal(scope, err)
	}
	raw := session.Result{Columns: []string{"BUCKET_START", "ROW_COUNT"}, Rows: [][]session.Value{{{Null: true}, {Text: "1"}}}}
	got, err := DecodeTableMetric(raw, options)
	if err != nil || got.TimeBasis != "utc" || !got.Rows[0].BucketStart.Null || got.Complete || got.Endpoint != nil {
		t.Fatal(got, err)
	}
	raw.Rows = append(raw.Rows, []session.Value{{Text: "2026-01-01T00:00:00"}, {Text: "1"}})
	if observed, err := DecodeTableMetric(raw, options); !errors.Is(err, rowset.ErrCapacity) || observed.Rows != nil {
		t.Fatal(observed, err)
	}
}

func TestTableSnapshotOracleFamilies(t *testing.T) {
	for _, v := range []struct {
		version         string
		uniqueName, pdb bool
	}{
		{"9.2.0.8.0", false, false}, {"10.1.0.5.0", true, false}, {"10.2.0.5.0", true, false},
		{"11.1.0.7.0", true, false}, {"11.2.0.4.0", true, false}, {"12.1.0.2.0", true, true}, {"12.2.0.1.0", true, true},
		{"18.0.0.0.0", true, true}, {"19.3.0.0.0", true, true}, {"21.3.0.0.0", true, true}, {"23.0.0.0.0", true, true}, {"23.26.4.1.0", true, true},
	} {
		sql, err := TableSnapshotStatement(TableSnapshotOptions{OracleVersion: v.version})
		if err != nil || strings.Contains(sql, "d.DB_UNIQUE_NAME") != v.uniqueName || strings.Contains(sql, "V$PDBS") != v.pdb ||
			strings.Contains(sql, "SYS_CONTEXT") != v.pdb || strings.Contains(sql, "V$PDB_INCARNATION") != v.pdb {
			t.Fatal(v, sql, err)
		}
	}
	options := TableMetricOptions{OracleVersion: "19.3", Owner: "SOE", Table: "T", Kind: DateRange,
		Columns: []TableMetricColumn{{Name: "STAMP", Type: MetricTimestampTZ}}, Current: true}
	sql, _, err := TableMetricStatement(options)
	if err != nil || !strings.Contains(sql, "MIN(SYS_EXTRACT_UTC(t.\"STAMP\"))") || !strings.Contains(sql, "'Z'") {
		t.Fatal(sql, err)
	}
	raw := session.Result{Columns: strings.Fields("ROW_COUNT NON_NULL_COUNT MIN_VALUE MAX_VALUE"),
		Rows: [][]session.Value{{{Text: "2"}, {Text: "2"}, {Text: "2026-12-11T08:42:49.123456789Z"}, {Text: "2026-12-11T08:42:49.123456790Z"}}}}
	got, err := DecodeTableMetric(raw, options)
	if err != nil || got.Rows[0].Maximum.Text != "2026-12-11T08:42:49.123456790Z" || got.TimeBasis != "utc" {
		t.Fatal(got, err)
	}
}

func TestTableMetricsExcludeHybridAndKeepCurrentScopeIndependent(t *testing.T) {
	options := TableMetricOptions{OracleVersion: "19.3", Owner: "SOE", Table: "WAREHOUSES", Kind: DuplicateKeys,
		Columns: []TableMetricColumn{{Name: "WAREHOUSE_ID", Type: MetricNumber}}, Current: true}
	for _, tc := range []struct {
		version string
		hybrid  bool
	}{{"18.0", false}, {"19.3", true}, {"23.26.4.1.0", true}} {
		options.OracleVersion = tc.version
		plan, err := selectTableMetric(options)
		if err != nil || !strings.Contains(plan.table.sql, "ALL_EXTERNAL_TABLES") ||
			strings.Contains(plan.table.sql, "t.HYBRID = 'NO'") != tc.hybrid ||
			strings.Contains(plan.scope.sql, "V$PDB_INCARNATION") {
			t.Fatal(tc, plan.table.sql, plan.scope.sql, err)
		}
	}
}
