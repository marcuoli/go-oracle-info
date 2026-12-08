package containers

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ResourceCPUSamplesRequest supplies the admitted scope and caller reference.
type ResourceCPUSamplesRequest struct {
	Options   ResourceOptions
	Reference reference.Reference
}

// ResourceCPUSample preserves a Resource Manager interval on one reporting
// member. PlanSequence is Oracle SEQUENCE#, which resets at instance startup.
// NumCPUs is the reported count for this sample. Its meaning depends on caging.
type ResourceCPUSample struct {
	InstanceID           session.Value
	ContainerID          session.Value
	SourceContainerID    session.Value
	BeginTime            session.Value
	EndTime              session.Value
	IntervalCentiseconds session.Value
	PlanSequence         session.Value
	PlanName             session.Value
	NumCPUs              session.Value
}

// ResourceCPUSamplesResult preserves visible source rows and transport provenance.
type ResourceCPUSamplesResult struct {
	Provenance Provenance
	Rows       []ResourceCPUSample
}

// ResourceCPUSamplesStatement selects the separate CPU sample projection.
func ResourceCPUSamplesStatement(options ResourceOptions) (string, error) {
	p, err := resourceCPUPlan(options)
	return p.sql, err
}

func resourceCPUPlan(options ResourceOptions) (selection, error) {
	fields := []field{
		resourceDate("BEGIN_TIME"), resourceDate("END_TIME"), exact("INTSIZE_CSEC"),
		resourcePlanSequence(), raw("PLAN_NAME", rowset.Text), exact("NUM_CPUS"),
	}
	return resourceSelection(options, "GV$RSRCPDBMETRIC", fields, "v.CON_ID, v.INST_ID, v.END_TIME, v.BEGIN_TIME, v.SEQUENCE#")
}

// DecodeResourceCPUSamples validates the entire selected shape and all rows.
func DecodeResourceCPUSamples(result session.Result, options ResourceOptions) (ResourceCPUSamplesResult, error) {
	p, err := resourceCPUPlan(options)
	if err != nil {
		return ResourceCPUSamplesResult{}, err
	}
	return decodeResourceCPUSamples(result, p)
}

func decodeResourceCPUSamples(result session.Result, p selection) (ResourceCPUSamplesResult, error) {
	index, err := resultIndex(result, p)
	if err != nil {
		return ResourceCPUSamplesResult{}, err
	}
	rows := make([]ResourceCPUSample, len(result.Rows))
	for i, row := range result.Rows {
		if i > 0 && row[index["SOURCE_CON_ID"]] != result.Rows[0][index["SOURCE_CON_ID"]] {
			return ResourceCPUSamplesResult{}, ErrInvalidEvidence
		}
		v := ResourceCPUSample{
			InstanceID: row[index["INST_ID"]], ContainerID: row[index["CON_ID"]],
			SourceContainerID: row[index["SOURCE_CON_ID"]],
			BeginTime:         row[index["BEGIN_TIME"]], EndTime: row[index["END_TIME"]],
			IntervalCentiseconds: row[index["INTSIZE_CSEC"]],
			PlanSequence:         row[index["PLAN_SEQUENCE"]], PlanName: row[index["PLAN_NAME"]],
			NumCPUs: row[index["NUM_CPUS"]],
		}
		if !validMember(v.InstanceID, v.ContainerID, v.SourceContainerID, p.provenance.Scope) ||
			!resourceCivil(v.BeginTime) || !resourceCivil(v.EndTime) ||
			!unsigned(v.IntervalCentiseconds) || !unsigned(v.PlanSequence) || !unsigned(v.NumCPUs) {
			return ResourceCPUSamplesResult{}, ErrInvalidEvidence
		}
		rows[i] = v
	}
	return ResourceCPUSamplesResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadResourceCPUSamples reads a complete buffered observation from the admitted reader.
func ReadResourceCPUSamples(ctx context.Context, reader Reader, request ResourceCPUSamplesRequest) (ResourceCPUSamplesResult, error) {
	p, err := resourceCPUPlan(request.Options)
	if err != nil {
		return ResourceCPUSamplesResult{}, err
	}
	result, err := readSource(ctx, reader, p, request.Reference)
	if err != nil {
		return ResourceCPUSamplesResult{}, err
	}
	facts, err := decodeResourceCPUSamples(result, p)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return ResourceCPUSamplesResult{}, sourceFailure(p.provenance.Source, err, false)
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ResourceCPUSamplesRows returns the native cursor owned by the caller.
func ResourceCPUSamplesRows(ctx context.Context, q rowset.Queryer, options ResourceOptions) (*sql.Rows, error) {
	p, err := resourceCPUPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql)
	return rows, sourceFailure(p.provenance.Source, err, true)
}

// ResourceCPUSamplesJSON returns one complete bounded native observation.
func ResourceCPUSamplesJSON(ctx context.Context, q rowset.Queryer, options ResourceOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := resourceCPUPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeResourceCPUSamples(result, p)
		return err
	})
}
