package sqlplan

import (
	"errors"
	"testing"

	"github.com/marcuoli/go-oracle-session/session"
)

func comparisonHistory(first, last uint64, rows ...SQLHistoryRow) SQLHistoryResult {
	return SQLHistoryResult{Provenance: SQLProvenance{
		Source: "DBA_HIST_SQLSTAT", SQLID: performanceTestSQLID, Complete: true,
		History: &HistoryScope{DBID: 17, InstanceNumber: 2, AfterSnapshot: first, ThroughSnapshot: last},
	}, Rows: rows}
}

func comparisonRow(snap, hash, count, elapsed string) SQLHistoryRow {
	return SQLHistoryRow{SQLID: session.Value{Text: performanceTestSQLID},
		SnapshotID: session.Value{Text: snap}, PlanHashValue: session.Value{Text: hash},
		Deltas: SQLCounters{Executions: session.Value{Text: count}, ElapsedMicros: session.Value{Text: elapsed}},
	}
}

func TestCompareSQLHistoryWeightsExecutions(t *testing.T) {
	// Averaging the per-row averages would incorrectly produce 55, higher
	// than the candidate's 20. Weighted by executions, the prior mean is 10.9.
	prior := comparisonHistory(10, 12, comparisonRow("11", "1", "1", "100"),
		comparisonRow("12", "1", "99", "990"))
	current := comparisonHistory(12, 14, comparisonRow("13", "2", "3", "60"),
		comparisonRow("14", "3", "40", "1"))
	got, err := CompareSQLHistory(prior, 1, current, 2)
	if err != nil || !got.PlanChanged || got.Direction != "higher" || got.UnknownCause != "" ||
		got.Baseline.Snapshots != 2 || got.Baseline.Executions != "100" || got.Baseline.ElapsedMicros != "1090" ||
		got.Baseline.ElapsedMicrosPerExecution != "109/10" || got.Candidate.ElapsedMicrosPerExecution != "20" {
		t.Fatal(got, err)
	}

	prior.Rows[0] = comparisonRow("11", "1", "1", "123456789012345678902")
	prior.Rows[1] = comparisonRow("12", "1", "2", "2")
	current.Rows[0] = comparisonRow("13", "1", "3", "123456789012345678904")
	got, err = CompareSQLHistory(prior, 1, current, 1)
	if err != nil || got.PlanChanged || got.Direction != "unchanged" ||
		got.Baseline.ElapsedMicrosPerExecution != "123456789012345678904/3" {
		t.Fatal(got, err)
	}
}

func TestCompareSQLHistoryWithholdsUnsupportedFindings(t *testing.T) {
	prior := comparisonHistory(10, 12, comparisonRow("11", "1", "3", "10"))
	for _, tc := range []struct {
		cause string
		rows  []SQLHistoryRow
	}{
		{"missing_plan_samples", nil},
		{"ambiguous_snapshot_delta", []SQLHistoryRow{comparisonRow("13", "2", "1", "40"), comparisonRow("13", "2", "2", "41")}},
		{"zero_execution_delta", []SQLHistoryRow{comparisonRow("13", "2", "0", "0")}},
		{"elapsed_without_executions", []SQLHistoryRow{comparisonRow("13", "2", "0", "123")}},
		{"unavailable_execution_or_elapsed_delta", []SQLHistoryRow{comparisonRow("13", "2", "1", "-1")}},
	} {
		t.Run(tc.cause, func(t *testing.T) {
			got, err := CompareSQLHistory(prior, 1, comparisonHistory(12, 14, tc.rows...), 2)
			if err != nil || got.Direction != "unknown" || got.UnknownCause != tc.cause ||
				got.Candidate != nil || got.Baseline.ElapsedMicrosPerExecution != "10/3" {
				t.Fatal(got, err)
			}
		})
	}
	incomplete := prior
	incomplete.Provenance.Complete = false
	if _, err := CompareSQLHistory(incomplete, 1, comparisonHistory(12, 14, comparisonRow("13", "2", "1", "10")), 2); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(err)
	}
	current := comparisonHistory(11, 14, comparisonRow("13", "2", "1", "10"))
	if _, err := CompareSQLHistory(prior, 1, current, 2); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(err)
	}
	current.Provenance.History.AfterSnapshot = 12
	current.Provenance.History.InstanceNumber = 3
	if _, err := CompareSQLHistory(prior, 1, current, 2); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(err)
	}
}
