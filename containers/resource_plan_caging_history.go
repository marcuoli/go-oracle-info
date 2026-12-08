package containers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ResourcePlanCagingHistoryRequest supplies the admitted scope and caller reference.
type ResourcePlanCagingHistoryRequest struct {
	Options   ResourceOptions
	Reference reference.Reference
}

// ResourcePlanCagingRow preserves the historical flag exactly as Oracle reported
// it. The plan sequence resets on each member startup. The container fields are
// absent on pre-multitenant releases, and present on admitted modern sources.
type ResourcePlanCagingRow struct {
	InstanceID        session.Value
	ContainerID       *session.Value
	SourceContainerID *session.Value
	PlanSequence      session.Value
	PlanID            session.Value
	PlanName          session.Value
	StartTime         session.Value
	EndTime           session.Value
	InstanceCaging    session.Value
}

// ResourcePlanCagingHistoryResult preserves visible plan events and provenance.
type ResourcePlanCagingHistoryResult struct {
	Provenance Provenance
	Rows       []ResourcePlanCagingRow
}

// ResourcePlanCagingHistoryStatement selects observable instance caging history.
func ResourcePlanCagingHistoryStatement(options ResourceOptions) (string, error) {
	p, err := resourcePlanCagingPlan(options)
	return p.sql, err
}

func resourcePlanCagingPlan(options ResourceOptions) (selection, error) {
	const view = "GV$RSRC_PLAN_HISTORY"
	const order = "v.INST_ID, v.SEQUENCE#, v.START_TIME"
	p := Provenance{Source: view, OracleVersion: options.OracleVersion, Scope: options.Scope}
	fields := []field{
		raw("INST_ID", rowset.Integer), resourcePlanSequence(), exact("ID"), raw("NAME", rowset.Text),
		resourceDate("START_TIME"), resourceDate("END_TIME"), raw("INSTANCE_CAGING", rowset.Text),
	}
	// INSTANCE_CAGING is documented from 11.2.0.2. Earlier history has no flag.
	if n, ok := oracleversion.Parse(options.OracleVersion); ok && n[0] == 11 && n[1] == 2 && n[2] == 0 && n[3] >= 2 {
		if options.Scope != NonCDB {
			return selection{}, ErrUnsupportedScope
		}
		return selectFields(view, p, fields, nil, "1 = 1", order), nil
	}

	// Check the numeric release independently of the 21c non-CDB restriction.
	scope := options.Scope
	if scope == NonCDB {
		scope = Root
	}
	if _, err := profile(options.OracleVersion, scope); err != nil {
		return selection{}, err
	}
	n, _ := oracleversion.Parse(options.OracleVersion)
	if options.Scope == NonCDB && n[0] >= 21 {
		return selection{}, ErrUnsupportedScope
	}

	// Keep global rows distinct from the observer's own container rows.
	// A direct PDB read can legitimately see no matching history.
	predicate := "(v.CON_ID = 0 OR v.CON_ID = " + connectedContainer + ")"
	switch options.Scope {
	case Root:
		predicate += " AND " + connectedContainer + " = 1"
	case NonCDB:
		predicate += " AND " + connectedContainer + " = 0"
	default:
		predicate += " AND " + connectedContainer + " >= 1"
	}
	extras := []field{raw("CON_ID", rowset.Integer), projected("SOURCE_CON_ID", connectedContainer, rowset.Integer)}
	return selectFields(view, p, fields, extras, predicate, order+", v.CON_ID"), nil
}

// DecodeResourcePlanCagingHistory validates the complete projection and every row.
func DecodeResourcePlanCagingHistory(result session.Result, options ResourceOptions) (ResourcePlanCagingHistoryResult, error) {
	p, err := resourcePlanCagingPlan(options)
	if err != nil {
		return ResourcePlanCagingHistoryResult{}, err
	}
	return decodeResourcePlanCagingHistory(result, p)
}

func decodeResourcePlanCagingHistory(result session.Result, p selection) (ResourcePlanCagingHistoryResult, error) {
	index, err := resultIndex(result, p)
	if err != nil {
		return ResourcePlanCagingHistoryResult{}, err
	}
	rows := make([]ResourcePlanCagingRow, len(result.Rows))
	sourceIndex, hasSource := index["SOURCE_CON_ID"]
	for i, row := range result.Rows {
		if i > 0 && hasSource && row[sourceIndex] != result.Rows[0][sourceIndex] {
			return ResourcePlanCagingHistoryResult{}, ErrInvalidEvidence
		}
		v := ResourcePlanCagingRow{
			InstanceID: row[index["INST_ID"]], ContainerID: optional(row, index, "CON_ID"),
			SourceContainerID: optional(row, index, "SOURCE_CON_ID"),
			PlanSequence:      row[index["PLAN_SEQUENCE"]], PlanID: row[index["ID"]], PlanName: row[index["NAME"]],
			StartTime: row[index["START_TIME"]], EndTime: row[index["END_TIME"]],
			InstanceCaging: row[index["INSTANCE_CAGING"]],
		}
		if id(v.InstanceID) < 1 || !unsigned(v.PlanSequence) || !unsigned(v.PlanID) ||
			!resourceCivil(v.StartTime) || !resourceCivil(v.EndTime) || !validCagingContainer(v, p.provenance.Scope) {
			return ResourcePlanCagingHistoryResult{}, ErrInvalidEvidence
		}
		rows[i] = v
	}
	return ResourcePlanCagingHistoryResult{Provenance: p.provenance, Rows: rows}, nil
}

func validCagingContainer(row ResourcePlanCagingRow, scope Scope) bool {
	if row.ContainerID == nil {
		return scope == NonCDB && row.SourceContainerID == nil
	}
	if row.ContainerID.Null || row.SourceContainerID == nil || row.SourceContainerID.Null {
		return false
	}
	con, observer := id(*row.ContainerID), id(*row.SourceContainerID)
	if con != 0 && con != observer {
		return false
	}
	switch scope {
	case Root:
		return observer == 1
	case NonCDB:
		return observer == 0
	default:
		return observer >= 1
	}
}

// ReadResourcePlanCagingHistory reads a complete buffered observation from the admitted reader.
func ReadResourcePlanCagingHistory(ctx context.Context, reader Reader, request ResourcePlanCagingHistoryRequest) (ResourcePlanCagingHistoryResult, error) {
	p, err := resourcePlanCagingPlan(request.Options)
	if err != nil {
		return ResourcePlanCagingHistoryResult{}, err
	}
	result, err := readSource(ctx, reader, p, request.Reference)
	if err != nil {
		return ResourcePlanCagingHistoryResult{}, err
	}
	facts, err := decodeResourcePlanCagingHistory(result, p)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return ResourcePlanCagingHistoryResult{}, sourceFailure(p.provenance.Source, err, false)
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ResourcePlanCagingHistoryRows returns the native cursor owned by the caller.
func ResourcePlanCagingHistoryRows(ctx context.Context, q rowset.Queryer, options ResourceOptions) (*sql.Rows, error) {
	p, err := resourcePlanCagingPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql)
	return rows, sourceFailure(p.provenance.Source, err, true)
}

// ResourcePlanCagingHistoryJSON returns one complete bounded native observation.
func ResourcePlanCagingHistoryJSON(ctx context.Context, q rowset.Queryer, options ResourceOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := resourcePlanCagingPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeResourcePlanCagingHistory(result, p)
		return err
	})
}
