package sqlplan

import (
	"math/big"
	"strconv"

	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-session/session"
)

// PlanElapsed contains summed counters and their exact reduced ratio in
// microseconds per execution. A ratio like "10/3" retains its full precision.
type PlanElapsed struct {
	PlanHashValue             uint32 `json:"plan_hash_value"`
	Snapshots                 int    `json:"snapshots"`
	Executions                string `json:"executions"`
	ElapsedMicros             string `json:"elapsed_micros"`
	ElapsedMicrosPerExecution string `json:"elapsed_micros_per_execution"`
}

// PlanComparison describes the observed change in average elapsed time.
// A higher average can signal a regression but does not establish the cause.
type PlanComparison struct {
	Baseline     *PlanElapsed `json:"baseline,omitempty"`
	Candidate    *PlanElapsed `json:"candidate,omitempty"`
	PlanChanged  bool         `json:"plan_changed"`
	Direction    string       `json:"direction"`
	UnknownCause string       `json:"unknown_cause,omitempty"`
}

// CompareSQLHistory compares explicitly chosen plans from two consecutive or
// disjoint windows for the same SQL ID, repository, container and instance.
// The caller must establish that both observations refer to the same admitted repository.
// The comparison requires complete reads and applies to the captured deltas.
func CompareSQLHistory(baseline SQLHistoryResult, baselinePlan uint32, candidate SQLHistoryResult, candidatePlan uint32) (PlanComparison, error) {
	before, after := baseline.Provenance, candidate.Provenance
	if baselinePlan == 0 || candidatePlan == 0 || !comparableHistory(before, after) {
		return PlanComparison{}, ErrInvalidRequest
	}
	prior, priorMean, priorContainer, priorCause := planElapsed(baseline, baselinePlan)
	current, currentMean, currentContainer, currentCause := planElapsed(candidate, candidatePlan)
	out := PlanComparison{Baseline: prior, Candidate: current, PlanChanged: baselinePlan != candidatePlan, Direction: "unknown"}
	switch {
	case priorCause != "":
		out.UnknownCause = priorCause
	case currentCause != "":
		out.UnknownCause = currentCause
	case priorContainer != currentContainer:
		out.UnknownCause = "container_id_changed"
	default:
		switch currentMean.Cmp(priorMean) {
		case -1:
			out.Direction = "lower"
		case 0:
			out.Direction = "unchanged"
		case 1:
			out.Direction = "higher"
		}
	}
	return out, nil
}

func comparableHistory(before, after SQLProvenance) bool {
	a, b := before.History, after.History
	if !before.Complete || !after.Complete || before.Source != "DBA_HIST_SQLSTAT" || after.Source != before.Source ||
		!validSQLID(before.SQLID) || before.SQLID != after.SQLID || a == nil || b == nil ||
		a.DBID == 0 || a.DBID != b.DBID || a.InstanceNumber == 0 || a.InstanceNumber != b.InstanceNumber ||
		a.AfterSnapshot >= a.ThroughSnapshot || b.AfterSnapshot >= b.ThroughSnapshot ||
		a.ThroughSnapshot > b.AfterSnapshot || (a.ContainerDBID == nil) != (b.ContainerDBID == nil) {
		return false
	}
	return a.ContainerDBID == nil || *a.ContainerDBID == *b.ContainerDBID
}

func planElapsed(result SQLHistoryResult, plan uint32) (*PlanElapsed, *big.Rat, string, string) {
	seen := make(map[uint64]struct{})
	var executions, elapsed big.Int
	var container string
	scope := result.Provenance.History
	for _, row := range result.Rows {
		if row.PlanHashValue.Null || row.PlanHashValue.Text == "0" {
			return nil, nil, "", "missing_plan_hash"
		}
		hash, err := strconv.ParseUint(row.PlanHashValue.Text, 10, 32)
		if err != nil || hash == 0 {
			return nil, nil, "", "invalid_plan_hash"
		}
		if uint32(hash) != plan {
			continue
		}
		snap, err := strconv.ParseUint(row.SnapshotID.Text, 10, 64)
		if err != nil || row.SnapshotID.Null || snap <= scope.AfterSnapshot || snap > scope.ThroughSnapshot ||
			row.SQLID.Null || row.SQLID.Text != result.Provenance.SQLID {
			return nil, nil, "", "invalid_snapshot"
		}
		if _, duplicate := seen[snap]; duplicate {
			return nil, nil, "", "ambiguous_snapshot_delta"
		}
		if scope.ContainerDBID != nil {
			if row.ContainerID == nil || row.ContainerID.Null || !numeric.IsUnsignedInteger(row.ContainerID.Text) ||
				(len(seen) != 0 && container != row.ContainerID.Text) {
				return nil, nil, "", "ambiguous_container_id"
			}
			container = row.ContainerID.Text
		}
		seen[snap] = struct{}{}
		e, ok := nonnegativeCounter(row.Deltas.Executions)
		t, timeOK := nonnegativeCounter(row.Deltas.ElapsedMicros)
		if !ok || !timeOK {
			return nil, nil, "", "unavailable_execution_or_elapsed_delta"
		}
		if e.Sign() == 0 && t.Sign() != 0 {
			return nil, nil, "", "elapsed_without_executions"
		}
		executions.Add(&executions, e)
		elapsed.Add(&elapsed, t)
	}
	if len(seen) == 0 {
		return nil, nil, "", "missing_plan_samples"
	}
	if executions.Sign() == 0 {
		return nil, nil, "", "zero_execution_delta"
	}
	mean := new(big.Rat).SetFrac(&elapsed, &executions)
	return &PlanElapsed{
		PlanHashValue: plan, Snapshots: len(seen), Executions: executions.String(),
		ElapsedMicros: elapsed.String(), ElapsedMicrosPerExecution: mean.RatString(),
	}, mean, container, ""
}

func nonnegativeCounter(value session.Value) (*big.Int, bool) {
	if value.Null || !numeric.IsUnsignedInteger(value.Text) {
		return nil, false
	}
	return new(big.Int).SetString(value.Text, 10)
}
