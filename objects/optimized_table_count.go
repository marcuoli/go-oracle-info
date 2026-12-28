package objects

import (
	"context"
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// TableCountStrategy describes the requested count access path. Oracle can ignore hints.
type TableCountStrategy string

const (
	TableCountOptimizer         TableCountStrategy = "optimizer"
	TableCountIndexFastFullScan TableCountStrategy = "index_fast_full_scan"
	TableCountFullTableScan     TableCountStrategy = "full_table_scan"
)

// TableCountMetadata describes the visible evidence considered for a requested hint.
type TableCountMetadata string

const (
	TableCountMetadataNotRequested TableCountMetadata = "not_requested"
	TableCountMetadataEligiblePK   TableCountMetadata = "eligible_pk"
	TableCountMetadataNoEligiblePK TableCountMetadata = "no_eligible_pk"
	TableCountMetadataUnknown      TableCountMetadata = "unknown"
)

// OptimizedTableCountRequest supplies one admitted table and caller-owned references.
// MetadataReference is required when a positive parallel degree is requested.
type OptimizedTableCountRequest struct {
	Options           TableCountOptions
	MetadataReference reference.Reference
	Reference         reference.Reference
}

// OptimizedTableCountResult includes the exact count and the requested access path.
// MetadataComplete records completion of the visible dictionary read. Index identity
// is populated only when its use is requested. No execution plan is inferred.
type OptimizedTableCountResult struct {
	TableCountResult
	Strategy         TableCountStrategy
	Metadata         TableCountMetadata
	MetadataComplete bool
	IndexOwner       string
	IndexName        string
}

const countMetadataSource = "ALL_TABLES/ALL_CONSTRAINTS/ALL_INDEXES"

const countMetadataSQL = `SELECT t.OWNER AS TABLE_OWNER, t.TABLE_NAME AS TABLE_NAME,
       CASE
           WHEN t.IOT_TYPE IS NOT NULL OR t.TEMPORARY <> 'N' OR t.PARTITIONED <> 'NO'
                OR t.NESTED <> 'NO' OR t.CLUSTER_NAME IS NOT NULL OR t.EXTERNAL <> 'NO' THEN 'UNKNOWN'
           WHEN t.TEMPORARY IS NULL OR t.PARTITIONED IS NULL
                OR t.NESTED IS NULL OR t.EXTERNAL IS NULL THEN 'UNKNOWN'
           WHEN c.CONSTRAINT_NAME IS NULL THEN 'NO_ELIGIBLE_PK'
           WHEN c.STATUS <> 'ENABLED' OR c.VALIDATED <> 'VALIDATED'
                OR c.DEFERRABLE <> 'NOT DEFERRABLE' THEN 'NO_ELIGIBLE_PK'
           WHEN c.STATUS IS NULL OR c.VALIDATED IS NULL OR c.DEFERRABLE IS NULL
                OR i.INDEX_NAME IS NULL THEN 'UNKNOWN'
           WHEN i.INDEX_TYPE = 'NORMAL' AND i.STATUS = 'VALID' AND i.VISIBILITY = 'VISIBLE'
                AND i.PARTITIONED = 'NO' THEN 'ELIGIBLE_PK'
           WHEN i.INDEX_TYPE IS NULL OR i.STATUS IS NULL OR i.VISIBILITY IS NULL
                OR i.PARTITIONED IS NULL THEN 'UNKNOWN'
           ELSE 'NO_ELIGIBLE_PK'
       END AS INDEX_ELIGIBILITY,
       i.OWNER AS INDEX_OWNER, i.INDEX_NAME AS INDEX_NAME
FROM ALL_TABLES t
LEFT JOIN ALL_CONSTRAINTS c
  ON NLSSORT(c.OWNER, 'NLS_SORT=BINARY') = NLSSORT(t.OWNER, 'NLS_SORT=BINARY')
 AND NLSSORT(c.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(t.TABLE_NAME, 'NLS_SORT=BINARY')
 AND c.CONSTRAINT_TYPE = 'P'
LEFT JOIN ALL_INDEXES i
  ON NLSSORT(i.OWNER, 'NLS_SORT=BINARY') = NLSSORT(c.INDEX_OWNER, 'NLS_SORT=BINARY')
 AND NLSSORT(i.INDEX_NAME, 'NLS_SORT=BINARY') = NLSSORT(c.INDEX_NAME, 'NLS_SORT=BINARY')
 AND NLSSORT(i.TABLE_OWNER, 'NLS_SORT=BINARY') = NLSSORT(t.OWNER, 'NLS_SORT=BINARY')
 AND NLSSORT(i.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(t.TABLE_NAME, 'NLS_SORT=BINARY')
 AND i.TABLE_TYPE = 'TABLE'
WHERE NLSSORT(t.OWNER, 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY')
  AND NLSSORT(t.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(:2, 'NLS_SORT=BINARY')`

// ReadOptimizedTableCount runs a bounded count on the caller's admitted lease.
// Degree zero uses the existing optimizer SQL. Positive degrees request a hint
// only when connected-dictionary evidence supports that strategy.
func ReadOptimizedTableCount(ctx context.Context, reader Reader, request OptimizedTableCountRequest) (OptimizedTableCountResult, error) {
	options := request.Options
	degree := options.ParallelDegree
	options.ParallelDegree = 0
	countPlan, err := tableCountDatasetPlan(options)
	if err != nil {
		return OptimizedTableCountResult{}, err
	}
	if degree < 0 || degree > MaxParallelDegree || !projection.ValidReader(reader) ||
		request.Reference.Validate() != nil || (degree > 0 && request.MetadataReference.Validate() != nil) {
		return OptimizedTableCountResult{}, ErrInvalidRequest
	}
	if err := datasetReadError(ctx, countPlan, nil); err != nil {
		return OptimizedTableCountResult{}, err
	}
	out := OptimizedTableCountResult{Strategy: TableCountOptimizer, Metadata: TableCountMetadataNotRequested}
	if degree > 0 {
		if err := readCountMetadata(ctx, reader, request, &out); err != nil {
			return OptimizedTableCountResult{}, err
		}
		var pathHint string
		switch out.Metadata {
		case TableCountMetadataEligiblePK:
			out.Strategy = TableCountIndexFastFullScan
			quoted, err := QuoteIdentifier(out.IndexName)
			if err != nil {
				return OptimizedTableCountResult{}, ErrInvalidEvidence
			}
			pathHint = "INDEX_FFS(t " + quoted + ")"
		case TableCountMetadataNoEligiblePK:
			out.Strategy = TableCountFullTableScan
			pathHint = "FULL(t)"
		}
		if pathHint != "" {
			countPlan.sql = "SELECT /*+ " + pathHint + " PARALLEL(" + strconv.Itoa(degree) + ") */ " +
				strings.TrimPrefix(countPlan.sql, "SELECT ") + " t"
		}
	}

	if err := datasetReadError(ctx, countPlan, nil); err != nil {
		return OptimizedTableCountResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: countPlan.sql, Reference: request.Reference})
	if err = datasetReadError(ctx, countPlan, err); err != nil {
		return OptimizedTableCountResult{}, err
	}
	facts, err := decodeDatasetTableCount(result, countPlan)
	if err == nil && facts.Rows[0].Count.Null {
		err = ErrInvalidEvidence
	}
	if err = datasetReadError(ctx, countPlan, err); err != nil {
		return OptimizedTableCountResult{}, err
	}
	facts.Provenance.Complete = true
	out.TableCountResult = facts
	return out, nil
}

func readCountMetadata(ctx context.Context, reader Reader, request OptimizedTableCountRequest, out *OptimizedTableCountResult) error {
	p := datasetSelection{
		provenance: DatasetProvenance{Source: countMetadataSource},
		schema: []rowset.Column{
			{Name: "TABLE_OWNER", Kind: rowset.Text}, {Name: "TABLE_NAME", Kind: rowset.Text},
			{Name: "INDEX_ELIGIBILITY", Kind: rowset.Text}, {Name: "INDEX_OWNER", Kind: rowset.Text},
			{Name: "INDEX_NAME", Kind: rowset.Text},
		},
	}
	options := request.Options
	out.Metadata = TableCountMetadataUnknown
	result, err := reader.Query(ctx, session.Statement{
		Text: countMetadataSQL, Args: []any{options.Owner, options.Table}, Reference: request.MetadataReference,
	})
	if err != nil && ctx.Err() == nil && projection.SourceAccessClass(err) != nil {
		return nil
	}
	if err = datasetReadError(ctx, p, err); err != nil {
		return err
	}
	index, err := datasetColumns(result, p)
	if err != nil || len(result.Rows) > 1 {
		return datasetReadError(ctx, p, ErrInvalidEvidence)
	}
	out.MetadataComplete = true
	if len(result.Rows) == 0 {
		return nil
	}
	row := result.Rows[0]
	if row[index["TABLE_OWNER"]].Text != options.Owner || row[index["TABLE_NAME"]].Text != options.Table {
		return datasetReadError(ctx, p, ErrInvalidEvidence)
	}
	switch row[index["INDEX_ELIGIBILITY"]].Text {
	case "UNKNOWN":
		return nil
	case "NO_ELIGIBLE_PK":
		out.Metadata = TableCountMetadataNoEligiblePK
		return nil
	case "ELIGIBLE_PK":
		owner, name := row[index["INDEX_OWNER"]].Text, row[index["INDEX_NAME"]].Text
		// Only a table-owned index with an ordinary hint token is eligible. Oracle
		// parses hint text as a comment, where identifier quoting cannot protect */.
		if owner == options.Owner && safeCountIndexHintName(name) {
			out.Metadata = TableCountMetadataEligiblePK
			out.IndexOwner, out.IndexName = owner, name
			return nil
		}
		return nil
	default:
		return datasetReadError(ctx, p, ErrInvalidEvidence)
	}
}

func safeCountIndexHintName(name string) bool {
	if len(name) == 0 || len(name) > 128 {
		return false
	}
	for _, r := range name {
		if (r >= 'A' && r <= 'Z') || (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') ||
			r == '_' || r == '$' || r == '#' {
			continue
		}
		return false
	}
	return true
}

// TableCountMetadataUnsupported means that the requested hint was omitted
// before execution because its metadata plan does not cover this release.
const TableCountMetadataUnsupported TableCountMetadata = "unsupported_release"

// ReadOptimizedTableCountForRelease selects the exact unhinted count on older
// releases. A failed statement never causes a second table scan.
func ReadOptimizedTableCountForRelease(ctx context.Context, r Reader, req OptimizedTableCountRequest, version string) (OptimizedTableCountResult, error) {
	o := req.Options
	if !oracleversion.MatchesFamily(version, o.OracleMajor, 9, 2) {
		return OptimizedTableCountResult{}, ErrUnsupportedVersion
	}
	if o.ParallelDegree < 0 || o.ParallelDegree > MaxParallelDegree {
		return OptimizedTableCountResult{}, ErrInvalidRequest
	}
	if datasetMajor(o.OracleMajor) == nil {
		return ReadOptimizedTableCount(ctx, r, req)
	}
	fact, err := ReadExactCount(ctx, r, ExactCountRequest{Options: ExactCountOptions{OracleVersion: version, Owner: o.Owner, Table: o.Table}, Reference: req.Reference})
	if err != nil {
		return OptimizedTableCountResult{}, err
	}
	metadata := TableCountMetadataNotRequested
	if o.ParallelDegree > 0 {
		metadata = TableCountMetadataUnsupported
	}
	return OptimizedTableCountResult{TableCountResult: TableCountResult{Provenance: fact.Provenance.DatasetProvenance, Rows: []TableCountRow{{Count: fact.Count}}}, Strategy: TableCountOptimizer, Metadata: metadata}, nil
}
