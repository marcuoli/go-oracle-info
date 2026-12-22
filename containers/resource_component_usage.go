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

// ResourceComponentUsageRequest adds the caller-owned reference for GV$RSRC_PDB.
type ResourceComponentUsageRequest struct {
	Options   ResourceOptions
	Reference reference.Reference
}

// ResourceComponentUsageRow preserves the reporting instance, observed container
// and executing container. BufferCacheBytes and SharedPoolBytes are observed
// usage gauges, as exact decimal text or SQL NULL.
type ResourceComponentUsageRow struct {
	InstanceID        session.Value
	ContainerID       session.Value
	SourceContainerID session.Value
	BufferCacheBytes  session.Value
	SharedPoolBytes   session.Value
}

// ResourceComponentUsageResult retains row order and transport completeness.
type ResourceComponentUsageResult struct {
	Provenance Provenance
	Rows       []ResourceComponentUsageRow
}

// ResourceComponentUsageStatement selects visible member usage gauges.
func ResourceComponentUsageStatement(options ResourceOptions) (string, error) {
	p, err := resourceComponentUsagePlan(options)
	return p.sql, err
}

func resourceComponentUsagePlan(options ResourceOptions) (selection, error) {
	return resourceSelection(options, "GV$RSRC_PDB", []field{
		exact("BUFFER_CACHE_BYTES"),
		exact("SHARED_POOL_BYTES"),
	}, "v.CON_ID, v.INST_ID")
}

// DecodeResourceComponentUsage validates each row without adding completion.
func DecodeResourceComponentUsage(result session.Result, options ResourceOptions) (ResourceComponentUsageResult, error) {
	p, err := resourceComponentUsagePlan(options)
	if err != nil {
		return ResourceComponentUsageResult{}, err
	}
	return decodeResourceComponentUsage(result, p)
}

func decodeResourceComponentUsage(result session.Result, p selection) (ResourceComponentUsageResult, error) {
	index, err := resultIndex(result, p)
	if err != nil {
		return ResourceComponentUsageResult{}, err
	}
	rows := make([]ResourceComponentUsageRow, len(result.Rows))
	for i, row := range result.Rows {
		v := ResourceComponentUsageRow{
			InstanceID:        row[index["INST_ID"]],
			ContainerID:       row[index["CON_ID"]],
			SourceContainerID: row[index["SOURCE_CON_ID"]],
			BufferCacheBytes:  row[index["BUFFER_CACHE_BYTES"]],
			SharedPoolBytes:   row[index["SHARED_POOL_BYTES"]],
		}
		if !validMember(v.InstanceID, v.ContainerID, v.SourceContainerID, p.provenance.Scope) ||
			!unsigned(v.BufferCacheBytes) || !unsigned(v.SharedPoolBytes) {
			return ResourceComponentUsageResult{}, ErrInvalidEvidence
		}
		rows[i] = v
	}
	return ResourceComponentUsageResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadResourceComponentUsage reads one complete observation on an admitted scope.
func ReadResourceComponentUsage(ctx context.Context, reader Reader, request ResourceComponentUsageRequest) (ResourceComponentUsageResult, error) {
	p, err := resourceComponentUsagePlan(request.Options)
	if err != nil {
		return ResourceComponentUsageResult{}, err
	}
	raw, err := readSource(ctx, reader, p, request.Reference)
	if err != nil {
		return ResourceComponentUsageResult{}, err
	}
	facts, err := decodeResourceComponentUsage(raw, p)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return ResourceComponentUsageResult{}, sourceFailure(p.provenance.Source, err, false)
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ResourceComponentUsageRows transfers the native cursor to its caller.
func ResourceComponentUsageRows(ctx context.Context, q rowset.Queryer, options ResourceOptions) (*sql.Rows, error) {
	p, err := resourceComponentUsagePlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql)
	return rows, sourceFailure(p.provenance.Source, err, true)
}

// ResourceComponentUsageJSON publishes only a complete bounded observation.
func ResourceComponentUsageJSON(ctx context.Context, q rowset.Queryer, options ResourceOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := resourceComponentUsagePlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, func(raw session.Result) error {
		_, err := decodeResourceComponentUsage(raw, p)
		return err
	})
}
