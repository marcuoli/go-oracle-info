package objects

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ExactCountOptions names one admitted ordinary table or one of its members.
// The caller verifies parentage, cutoff, workload cost and access first.
type ExactCountOptions struct {
	OracleVersion, Owner, Table, Partition, Subpartition string
	ParallelDegree                                       int
}

// ExactCountRequest binds an exact count to a caller reference and finite limits.
type ExactCountRequest struct {
	Options   ExactCountOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// ExactCountProvenance records the requested member and hint, without claiming
// the server honored the hint or established a particular cutoff.
type ExactCountProvenance struct {
	DatasetProvenance
	OracleVersion  string `json:"oracle_version"`
	Partition      string `json:"partition,omitempty"`
	Subpartition   string `json:"subpartition,omitempty"`
	ParallelDegree int    `json:"parallel_degree,omitempty"`
}

// ExactCountResult retains the full decimal count without machine integer conversion.
type ExactCountResult struct {
	Provenance ExactCountProvenance
	Count      session.Value
}

func exactCountPlan(o ExactCountOptions) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(o.OracleVersion)
	if !ok || major < 19 && o.ParallelDegree != 0 {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	hint := CountOptions{ParallelDegree: o.ParallelDegree}
	var sql string
	var err error
	if o.Partition == "" && o.Subpartition == "" {
		sql, err = CountStatementWithOptions(o.Owner, o.Table, hint)
	} else {
		sql, err = CountSubobjectStatement(o.Owner, o.Table, o.Partition, o.Subpartition, hint)
	}
	if err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	return datasetSelection{sql: sql, schema: []rowset.Column{{Name: "ROW_COUNT", Kind: rowset.Text}}, provenance: DatasetProvenance{Source: "explicit_quoted_ordinary_table", Scope: "caller_admitted_exact_count", Owner: o.Owner, Table: o.Table, OracleMajor: major}}, nil
}

func countProvenance(p datasetSelection, o ExactCountOptions) ExactCountProvenance {
	return ExactCountProvenance{DatasetProvenance: p.provenance, OracleVersion: o.OracleVersion, Partition: o.Partition, Subpartition: o.Subpartition, ParallelDegree: o.ParallelDegree}
}

// ExactCountStatement selects quoted identifiers using the existing count builders.
func ExactCountStatement(o ExactCountOptions) (string, []any, error) {
	p, err := exactCountPlan(o)
	return p.sql, p.args, err
}

func decodeExactCount(result session.Result, p datasetSelection, o ExactCountOptions) (ExactCountResult, error) {
	f, err := decodeDatasetTableCount(result, p)
	if err != nil || f.Rows[0].Count.Null {
		return ExactCountResult{}, ErrInvalidEvidence
	}
	return ExactCountResult{Provenance: countProvenance(p, o), Count: f.Rows[0].Count}, nil
}

// DecodeExactCount requires exactly one non-NULL unsigned decimal.
func DecodeExactCount(result session.Result, o ExactCountOptions) (ExactCountResult, error) {
	p, err := exactCountPlan(o)
	if err != nil {
		return ExactCountResult{}, err
	}
	return decodeExactCount(result, p, o)
}

// ReadExactCount reads one statement through the admitted, bounded reader.
func ReadExactCount(ctx context.Context, reader Reader, req ExactCountRequest) (ExactCountResult, error) {
	p, err := exactCountPlan(req.Options)
	if err != nil {
		return ExactCountResult{}, err
	}
	limits, err := rowset.Resolve(req.Limits)
	if err != nil {
		return ExactCountResult{}, err
	}
	if !validDatasetReader(reader) || req.Reference.Validate() != nil {
		return ExactCountResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return ExactCountResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Reference: req.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return ExactCountResult{}, err
	}
	if !projection.FitsBufferedLimits(result, limits) {
		return ExactCountResult{}, &DatasetError{p.provenance.Source, rowset.ErrCapacity}
	}
	f, err := decodeExactCount(result, p, req.Options)
	if err = datasetReadError(ctx, p, err); err != nil {
		return ExactCountResult{}, err
	}
	f.Provenance.Complete = true
	return f, nil
}

// ExactCountRows transfers the native cursor and its lifecycle to the caller.
func ExactCountRows(ctx context.Context, q rowset.Queryer, o ExactCountOptions) (*sql.Rows, error) {
	p, err := exactCountPlan(o)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// ExactCountJSON closes and validates the independent result before encoding.
func ExactCountJSON(ctx context.Context, q rowset.Queryer, o ExactCountOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := exactCountPlan(o)
	if err != nil {
		return nil, err
	}
	p.provenance.Complete = true
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, p.sql), p.schema, limits, rowset.EnvelopeOptions{
		Provenance: countProvenance(p, o),
		Validate:   projection.ValidateRowset(ErrInvalidEvidence, func(r session.Result) error { _, err := decodeExactCount(r, p, o); return err }),
	})
	return payload, projection.WrapEnvelopeErrorExcept(err, func(cause error) error { return &DatasetError{p.provenance.Source, cause} }, "limits", "header")
}
