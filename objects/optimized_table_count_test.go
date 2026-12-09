package objects

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestOptimizedTableCountStrategy(t *testing.T) {
	const exact = "9007199254740993"
	ref, _ := reference.NewReference("unit", "objects", "count", 1)
	metaRef, _ := reference.NewReference("unit", "objects", "metadata", 2)
	base := TableCountOptions{OracleMajor: 19, Owner: "HR", Table: "MiXeD"}
	plain, err := CountStatementWithOptions(base.Owner, base.Table, CountOptions{})
	if err != nil {
		t.Fatal(err)
	}
	metaColumns := []string{"TABLE_OWNER", "TABLE_NAME", "INDEX_ELIGIBILITY", "INDEX_OWNER", "INDEX_NAME"}
	for _, tc := range []struct {
		name, eligibility, index, prefix string
		degree                           int
		metadataError                    error
		wantMetadata                     TableCountMetadata
		wantStrategy                     TableCountStrategy
		wantComplete                     bool
	}{
		{"default", "", "", "", 0, nil, TableCountMetadataNotRequested, TableCountOptimizer, false},
		{"verified pk", "ELIGIBLE_PK", "PK_Mixed", "SELECT /*+ INDEX_FFS(t \"PK_Mixed\") PARALLEL(8) */ ", 8, nil, TableCountMetadataEligiblePK, TableCountIndexFastFullScan, true},
		{"visible no eligible pk", "NO_ELIGIBLE_PK", "", "SELECT /*+ FULL(t) PARALLEL(8) */ ", 8, nil, TableCountMetadataNoEligiblePK, TableCountFullTableScan, true},
		{"unknown index", "UNKNOWN", "", "", 8, nil, TableCountMetadataUnknown, TableCountOptimizer, true},
		{"no visible table", "", "", "", 8, nil, TableCountMetadataUnknown, TableCountOptimizer, true},
		{"unsafe hint token", "ELIGIBLE_PK", "PK*/ ADD DDL", "", 8, nil, TableCountMetadataUnknown, TableCountOptimizer, true},
		{"access denied", "", "", "", 8, errors.New("ORA-01031: denied"), TableCountMetadataUnknown, TableCountOptimizer, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			reader := datasetTestReader(func(_ context.Context, statement session.Statement) (session.Result, error) {
				calls++
				if tc.degree > 0 && calls == 1 {
					if statement.Reference != metaRef || !reflect.DeepEqual(statement.Args, []any{"HR", "MiXeD"}) ||
						!strings.Contains(statement.Text, "NLSSORT(:1, 'NLS_SORT=BINARY')") ||
						!strings.Contains(statement.Text, "NLSSORT(:2, 'NLS_SORT=BINARY')") ||
						!strings.Contains(statement.Text, "LEFT JOIN ALL_INDEXES") {
						t.Fatalf("wrong metadata statement %+v", statement)
					}
					if tc.metadataError != nil {
						return session.Result{}, tc.metadataError
					}
					meta := session.Result{Columns: metaColumns}
					if tc.eligibility != "" {
						indexOwner, indexName := session.Value{Null: true}, session.Value{Null: true}
						if tc.index != "" {
							indexOwner, indexName = session.Value{Text: "HR"}, session.Value{Text: tc.index}
						}
						meta.Rows = [][]session.Value{{{Text: "HR"}, {Text: "MiXeD"}, {Text: tc.eligibility}, indexOwner, indexName}}
					}
					return meta, nil
				}
				wantSQL := plain
				if tc.prefix != "" {
					wantSQL = tc.prefix + strings.TrimPrefix(plain, "SELECT ") + " t"
				}
				if statement.Reference != ref || statement.Text != wantSQL || len(statement.Args) != 0 {
					t.Fatalf("wrong count statement %+v; want %q", statement, wantSQL)
				}
				return session.Result{Columns: []string{"ROW_COUNT"}, Rows: [][]session.Value{{{Text: exact}}}}, nil
			})
			options := base
			options.ParallelDegree = tc.degree
			out, err := ReadOptimizedTableCount(t.Context(), reader, OptimizedTableCountRequest{Options: options, MetadataReference: metaRef, Reference: ref})
			if err != nil || out.Strategy != tc.wantStrategy || out.Metadata != tc.wantMetadata ||
				out.MetadataComplete != tc.wantComplete || !out.Provenance.Complete || len(out.Rows) != 1 ||
				out.Rows[0].Count.Text != exact || (tc.degree == 0 && calls != 1) || (tc.degree > 0 && calls != 2) {
				t.Fatalf("unexpected result %+v, errors %v, calls %d", out, err, calls)
			}
			if tc.wantStrategy == TableCountIndexFastFullScan {
				if out.IndexName != tc.index || out.IndexOwner != base.Owner {
					t.Fatalf("missing verified backing index: %+v", out)
				}
			} else if out.IndexName != "" || out.IndexOwner != "" {
				t.Fatalf("wrong index attribution: %+v", out)
			}
		})
	}
}

func TestOptimizedTableCountRejectsPartialOrMismatchedMetadata(t *testing.T) {
	metaColumns := []string{"TABLE_OWNER", "TABLE_NAME", "INDEX_ELIGIBILITY", "INDEX_OWNER", "INDEX_NAME"}
	valid := []session.Value{{Text: "HR"}, {Text: "T"}, {Text: "NO_ELIGIBLE_PK"}, {Null: true}, {Null: true}}
	wrong := append([]session.Value(nil), valid...)
	wrong[1].Text = "t"
	ref, _ := reference.NewReference("unit", "objects", "count", 1)
	request := OptimizedTableCountRequest{Options: TableCountOptions{OracleMajor: 23, Owner: "HR", Table: "T", ParallelDegree: 8},
		MetadataReference: ref, Reference: ref}
	for _, rows := range [][][]session.Value{{wrong}, {valid, valid}} {
		calls := 0
		reader := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
			calls++
			return session.Result{Columns: metaColumns, Rows: rows}, nil
		})
		got, err := ReadOptimizedTableCount(t.Context(), reader, request)
		if !errors.Is(err, ErrInvalidEvidence) || calls != 1 || got.Rows != nil {
			t.Fatalf("mismatched metadata used: %+v (%v), calls %d", got, err, calls)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	calls := 0
	reader := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
		calls++
		cancel()
		return session.Result{Columns: metaColumns, Rows: [][]session.Value{valid}}, nil
	})
	out, err := ReadOptimizedTableCount(ctx, reader, request)
	if !errors.Is(err, context.Canceled) || calls != 1 || out.Rows != nil {
		t.Fatalf("cancellation allowed SQL continuation: %+v (%v), calls %d", out, err, calls)
	}
}
