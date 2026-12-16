package objects

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// IndexUsabilityLevel selects one independent dictionary projection.
type IndexUsabilityLevel string

const (
	// IndexLevel reads the index definition and partitioned flag. Oracle's whole-index STATUS applies to nonpartitioned indexes.
	IndexLevel IndexUsabilityLevel = "index"
	// IndexPartitionLevel reads index partition rows, including the composite flag.
	IndexPartitionLevel IndexUsabilityLevel = "partition"
	// IndexSubpartitionLevel reads individual subpartition rows.
	IndexSubpartitionLevel IndexUsabilityLevel = "subpartition"
)

// IndexUsabilityRow retains raw usability at one index level, without deriving child status. The pointer fields are nil when their columns were omitted.
type IndexUsabilityRow struct {
	Owner        session.Value
	Name         session.Value
	Status       session.Value
	Partitioned  *session.Value
	Partition    *session.Value
	Composite    *session.Value
	Subpartition *session.Value
}

// IndexUsabilityOptions supplies the observed numeric release and exact DBA dictionary owner.
type IndexUsabilityOptions struct {
	OracleVersion string
	Owner         string
	Level         IndexUsabilityLevel
}

// IndexUsabilityRequest supplies the admitted scope and caller-owned statement reference.
type IndexUsabilityRequest struct {
	Options   IndexUsabilityOptions
	Reference reference.Reference
}

// IndexUsabilityResult retains scoped source rows and transport provenance.
type IndexUsabilityResult struct {
	Provenance DatasetProvenance
	Rows       []IndexUsabilityRow
}

// IndexUsabilityStatement selects the reviewed dictionary columns with bound scope.
func IndexUsabilityStatement(options IndexUsabilityOptions) (string, []any, error) {
	p, err := indexUsabilityPlan(options)
	return p.sql, p.args, err
}

func indexUsabilityPlan(options IndexUsabilityOptions) (datasetSelection, error) {
	switch options.Level {
	case IndexLevel:
		return scopedDictionaryPlan(options.OracleVersion, "DBA_INDEXES", options.Owner, "",
			[]string{"OWNER", "INDEX_NAME", "STATUS", "PARTITIONED"}, []string{"INDEX_NAME"})
	case IndexPartitionLevel, IndexSubpartitionLevel:
		return indexMemberPlan(options)
	default:
		return datasetSelection{}, ErrInvalidRequest
	}
}

// DecodeIndexUsability validates every selected row without asserting transport completion.
func DecodeIndexUsability(result session.Result, options IndexUsabilityOptions) (IndexUsabilityResult, error) {
	p, err := indexUsabilityPlan(options)
	if err != nil {
		return IndexUsabilityResult{}, err
	}
	rows, err := decodeIndexUsability(result, p)
	if err != nil {
		return IndexUsabilityResult{}, err
	}
	return IndexUsabilityResult{Provenance: p.provenance, Rows: rows}, nil
}

func decodeIndexUsability(result session.Result, p datasetSelection) ([]IndexUsabilityRow, error) {
	ownerColumn := "OWNER"
	if p.provenance.Source != "DBA_INDEXES" {
		ownerColumn = "INDEX_OWNER"
	}
	return decodeScopedDictionaryOwner(result, p, ownerColumn, func(r []session.Value, col map[string]int) (IndexUsabilityRow, bool) {
		return indexUsabilityDictionaryRow(r, col, ownerColumn)
	})
}

func indexUsabilityDictionaryRow(r []session.Value, col map[string]int, ownerColumn string) (IndexUsabilityRow, bool) {
	row := IndexUsabilityRow{Owner: r[col[ownerColumn]], Name: r[col["INDEX_NAME"]], Status: r[col["STATUS"]]}
	row.Partitioned = optionalDictionaryValue(r, col, "PARTITIONED")
	row.Partition = optionalDictionaryValue(r, col, "PARTITION_NAME")
	row.Composite = optionalDictionaryValue(r, col, "COMPOSITE")
	row.Subpartition = optionalDictionaryValue(r, col, "SUBPARTITION_NAME")
	return row, dictionaryIdentity(row.Name) &&
		(row.Partition == nil || dictionaryIdentity(*row.Partition)) &&
		(row.Subpartition == nil || dictionaryIdentity(*row.Subpartition))
}

// ReadIndexUsability executes one complete read on the caller's admitted handle.
func ReadIndexUsability(ctx context.Context, reader Reader, request IndexUsabilityRequest) (IndexUsabilityResult, error) {
	p, err := indexUsabilityPlan(request.Options)
	if err != nil {
		return IndexUsabilityResult{}, err
	}
	rows, err := readScopedDictionary(ctx, reader, request.Reference, p, decodeIndexUsability)
	if err != nil {
		return IndexUsabilityResult{}, err
	}
	p.provenance.Complete = true
	return IndexUsabilityResult{Provenance: p.provenance, Rows: rows}, nil
}

// IndexUsabilityRows returns the caller's actual native cursor.
func IndexUsabilityRows(ctx context.Context, q rowset.Queryer, options IndexUsabilityOptions) (*sql.Rows, error) {
	p, err := indexUsabilityPlan(options)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// IndexUsabilityJSON owns a separate bounded cursor and publishes only complete results.
func IndexUsabilityJSON(ctx context.Context, q rowset.Queryer, options IndexUsabilityOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := indexUsabilityPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeIndexUsability(result, p)
		return err
	})
}

func indexMemberPlan(options IndexUsabilityOptions) (datasetSelection, error) {
	source := "DBA_IND_PARTITIONS"
	columns := []string{"INDEX_OWNER", "INDEX_NAME", "PARTITION_NAME", "STATUS", "COMPOSITE"}
	keys := []string{"INDEX_NAME", "PARTITION_NAME"}
	if options.Level == IndexSubpartitionLevel {
		source = "DBA_IND_SUBPARTITIONS"
		columns = []string{"INDEX_OWNER", "INDEX_NAME", "PARTITION_NAME", "SUBPARTITION_NAME", "STATUS"}
		keys = append(keys, "SUBPARTITION_NAME")
	}
	return scopedDictionaryPlanOwner(options.OracleVersion, source, "INDEX_OWNER", options.Owner, "", columns, keys)
}

func optionalDictionaryValue(row []session.Value, columns map[string]int, name string) *session.Value {
	if i, ok := columns[name]; ok {
		value := row[i]
		return &value
	}
	return nil
}
