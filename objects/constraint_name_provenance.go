package objects

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// ConstraintNameProvenance retains DBA_CONSTRAINTS name origin and the exact
// backing index reference when Oracle supplies it. Generated is the raw
// dictionary value, including SQL NULL or an unfamiliar value.
type ConstraintNameProvenance struct {
	Constraint
	Generated  session.Value
	IndexOwner session.Value
	IndexName  session.Value
}

// ConstraintNameProvenanceResult retains scoped name facts and transport provenance.
type ConstraintNameProvenanceResult struct {
	Provenance DatasetProvenance
	Rows       []ConstraintNameProvenance
}

func constraintNameProvenancePlan(options ConstraintsOptions) (datasetSelection, error) {
	return scopedDictionaryPlan(options.OracleVersion, "DBA_CONSTRAINTS", options.Owner, options.Table,
		[]string{"OWNER", "TABLE_NAME", "CONSTRAINT_NAME", "CONSTRAINT_TYPE", "STATUS", "VALIDATED",
			"GENERATED", "INDEX_OWNER", "INDEX_NAME"}, []string{"TABLE_NAME", "CONSTRAINT_NAME"})
}

// ConstraintNameProvenanceStatement selects raw name origin and index references with exact bindings.
func ConstraintNameProvenanceStatement(options ConstraintsOptions) (string, []any, error) {
	p, err := constraintNameProvenancePlan(options)
	return p.sql, p.args, err
}

func decodeConstraintNameProvenance(result session.Result, p datasetSelection) ([]ConstraintNameProvenance, error) {
	return decodeScopedDictionary(result, p, func(r []session.Value, col map[string]int) (ConstraintNameProvenance, bool) {
		base, valid := constraintDictionaryRow(r, col, p.provenance.Table)
		row := ConstraintNameProvenance{
			Constraint: base, Generated: r[col["GENERATED"]],
			IndexOwner: r[col["INDEX_OWNER"]], IndexName: r[col["INDEX_NAME"]],
		}
		return row, valid && (row.IndexOwner.Null || dictionaryIdentity(row.IndexOwner)) &&
			(row.IndexName.Null || dictionaryIdentity(row.IndexName))
	})
}

// DecodeConstraintNameProvenance validates the complete projection without asserting transport completion.
func DecodeConstraintNameProvenance(result session.Result, options ConstraintsOptions) (ConstraintNameProvenanceResult, error) {
	p, err := constraintNameProvenancePlan(options)
	if err != nil {
		return ConstraintNameProvenanceResult{}, err
	}
	rows, err := decodeConstraintNameProvenance(result, p)
	if err != nil {
		return ConstraintNameProvenanceResult{}, err
	}
	return ConstraintNameProvenanceResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadConstraintNameProvenance executes one complete read on the admitted handle.
func ReadConstraintNameProvenance(ctx context.Context, reader Reader, request ConstraintsRequest) (ConstraintNameProvenanceResult, error) {
	p, err := constraintNameProvenancePlan(request.Options)
	if err != nil {
		return ConstraintNameProvenanceResult{}, err
	}
	rows, err := readScopedDictionary(ctx, reader, request.Reference, p, decodeConstraintNameProvenance)
	if err != nil {
		return ConstraintNameProvenanceResult{}, err
	}
	p.provenance.Complete = true
	return ConstraintNameProvenanceResult{Provenance: p.provenance, Rows: rows}, nil
}

// ConstraintNameProvenanceRows returns the caller's actual native cursor.
func ConstraintNameProvenanceRows(ctx context.Context, q rowset.Queryer, options ConstraintsOptions) (*sql.Rows, error) {
	p, err := constraintNameProvenancePlan(options)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// ConstraintNameProvenanceJSON owns a separate bounded cursor and publishes only complete results.
func ConstraintNameProvenanceJSON(ctx context.Context, q rowset.Queryer, options ConstraintsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := constraintNameProvenancePlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeConstraintNameProvenance(result, p)
		return err
	})
}
