package objects

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// IndexNameProvenance retains a top-level DBA_INDEXES row. Generated is Oracle's
// raw name flag. TableOwner and Table are the dictionary's base object identity
// and may refer to a cluster for a cluster index.
type IndexNameProvenance struct {
	IndexUsabilityRow
	Generated  session.Value
	TableOwner session.Value
	Table      session.Value
	IndexType  session.Value
	Uniqueness session.Value
}

// IndexNameProvenanceOptions supplies the numeric release and exact index owner.
type IndexNameProvenanceOptions struct {
	OracleVersion string
	Owner         string
}

// IndexNameProvenanceRequest supplies the admitted scope and statement reference.
type IndexNameProvenanceRequest struct {
	Options   IndexNameProvenanceOptions
	Reference reference.Reference
}

// IndexNameProvenanceResult retains scoped name facts and transport provenance.
type IndexNameProvenanceResult struct {
	Provenance DatasetProvenance
	Rows       []IndexNameProvenance
}

func indexNameProvenancePlan(options IndexNameProvenanceOptions) (datasetSelection, error) {
	return scopedDictionaryPlan(options.OracleVersion, "DBA_INDEXES", options.Owner, "",
		[]string{"OWNER", "INDEX_NAME", "STATUS", "PARTITIONED", "GENERATED",
			"TABLE_OWNER", "TABLE_NAME", "INDEX_TYPE", "UNIQUENESS"}, []string{"INDEX_NAME"})
}

// IndexNameProvenanceStatement selects reviewed top-level name facts with bound scope.
func IndexNameProvenanceStatement(options IndexNameProvenanceOptions) (string, []any, error) {
	p, err := indexNameProvenancePlan(options)
	return p.sql, p.args, err
}

func decodeIndexNameProvenance(result session.Result, p datasetSelection) ([]IndexNameProvenance, error) {
	return decodeScopedDictionary(result, p, func(r []session.Value, col map[string]int) (IndexNameProvenance, bool) {
		base, valid := indexUsabilityDictionaryRow(r, col, "OWNER")
		row := IndexNameProvenance{
			IndexUsabilityRow: base, Generated: r[col["GENERATED"]],
			TableOwner: r[col["TABLE_OWNER"]], Table: r[col["TABLE_NAME"]],
			IndexType: r[col["INDEX_TYPE"]], Uniqueness: r[col["UNIQUENESS"]],
		}
		return row, valid && (row.TableOwner.Null || dictionaryIdentity(row.TableOwner)) &&
			(row.Table.Null || dictionaryIdentity(row.Table))
	})
}

// DecodeIndexNameProvenance validates the complete projection without asserting transport completion.
func DecodeIndexNameProvenance(result session.Result, options IndexNameProvenanceOptions) (IndexNameProvenanceResult, error) {
	p, err := indexNameProvenancePlan(options)
	if err != nil {
		return IndexNameProvenanceResult{}, err
	}
	rows, err := decodeIndexNameProvenance(result, p)
	if err != nil {
		return IndexNameProvenanceResult{}, err
	}
	return IndexNameProvenanceResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadIndexNameProvenance executes one complete read on the admitted handle.
func ReadIndexNameProvenance(ctx context.Context, reader Reader, request IndexNameProvenanceRequest) (IndexNameProvenanceResult, error) {
	p, err := indexNameProvenancePlan(request.Options)
	if err != nil {
		return IndexNameProvenanceResult{}, err
	}
	rows, err := readScopedDictionary(ctx, reader, request.Reference, p, decodeIndexNameProvenance)
	if err != nil {
		return IndexNameProvenanceResult{}, err
	}
	p.provenance.Complete = true
	return IndexNameProvenanceResult{Provenance: p.provenance, Rows: rows}, nil
}

// IndexNameProvenanceRows returns the caller's actual native cursor.
func IndexNameProvenanceRows(ctx context.Context, q rowset.Queryer, options IndexNameProvenanceOptions) (*sql.Rows, error) {
	p, err := indexNameProvenancePlan(options)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// IndexNameProvenanceJSON owns a separate bounded cursor and publishes only complete results.
func IndexNameProvenanceJSON(ctx context.Context, q rowset.Queryer, options IndexNameProvenanceOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := indexNameProvenancePlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeIndexNameProvenance(result, p)
		return err
	})
}
