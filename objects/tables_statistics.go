package objects

import (
	"context"
	"database/sql"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// TablesStatisticsSQL reads optimizer row estimates for the bound owner (:1).
// NULL NUM_ROWS/LAST_ANALYZED remain NULL. Dates have database-local precision
// without an invented offset. The expression pins the Gregorian calendar;
// callers retain age, missing-statistics and policy
// decisions. These are recorded statistics, never an exact current row count.
const TablesStatisticsSQL = statisticsColumns + " FROM DBA_TABLES WHERE OWNER=:1 AND TEMPORARY='N' AND NESTED='NO' AND SECONDARY='N' AND NVL(IOT_TYPE,'HEAP')<>'IOT_OVERFLOW' ORDER BY TABLE_NAME"

// TablesStatisticsRow preserves source values and SQL NULL without application policy.
type TablesStatisticsRow struct {
	Name          session.Value
	EstimatedRows session.Value
	LastAnalyzed  session.Value
}

// TablesStatisticsOptions admits the independently reviewed source selection.
// New projections admit numeric majors 19, 21 and 23. Oracle 26ai uses its
// observed numeric version. Older compatibility selectors remain unchanged.
type TablesStatisticsOptions struct {
	OracleMajor int
	Owner       string
}

// TablesStatisticsRequest supplies admitted options and a caller-owned SQL reference.
type TablesStatisticsRequest struct {
	Options   TablesStatisticsOptions
	Reference reference.Reference
}

// TablesStatisticsResult retains source order and duplicates. Pure Decode does not
// establish transport completion; successful owned Read/JSON does.
type TablesStatisticsResult struct {
	Provenance DatasetProvenance
	Rows       []TablesStatisticsRow
}

// TablesStatisticsStatement selects reviewed SQL with bound values, owning no connection.
func TablesStatisticsStatement(options TablesStatisticsOptions) (string, []any, error) {
	return TablesStatisticsStatementForRelease(options, "")
}

// TablesStatisticsStatementForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains TablesStatisticsStatement admission.
func TablesStatisticsStatementForRelease(options TablesStatisticsOptions, version string) (string, []any, error) {
	p, err := tablesStatisticsDatasetPlanForRelease(options, version)
	return p.sql, p.args, err
}

func tablesStatisticsDatasetPlan(options TablesStatisticsOptions) (datasetSelection, error) {
	return tablesStatisticsDatasetPlanForRelease(options, "")
}

func tablesStatisticsDatasetPlanForRelease(options TablesStatisticsOptions, version string) (datasetSelection, error) {
	if version == "" {
		if err := datasetMajor(options.OracleMajor); err != nil {
			return datasetSelection{}, err
		}
	} else if !oracleversion.MatchesFamily(version, options.OracleMajor, 9, 2) {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	if _, err := QuoteIdentifier(options.Owner); err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	query := strings.Replace(TablesStatisticsSQL, "SELECT TABLE_NAME,", "SELECT TABLE_NAME AS TABLE_NAME,", 1)
	query = strings.NewReplacer("OWNER=:1", "NLSSORT(OWNER, 'NLS_SORT=BINARY')=NLSSORT(:1, 'NLS_SORT=BINARY')").Replace(query)
	return datasetSelection{sql: query, args: []any{options.Owner}, schema: []rowset.Column{{Name: "TABLE_NAME", Kind: rowset.Text}, {Name: "ROW_COUNT", Kind: rowset.Text}, {Name: "LAST_ANALYZED", Kind: rowset.Text}}, provenance: DatasetProvenance{Source: "DBA_TABLES", OracleMajor: options.OracleMajor, Scope: "exact_owner_recorded_optimizer_estimates_not_current_counts", Owner: options.Owner}}, nil
}

// DecodeTablesStatistics validates the entire shape and every row before returning facts.
func DecodeTablesStatistics(result session.Result, options TablesStatisticsOptions) (TablesStatisticsResult, error) {
	return DecodeTablesStatisticsForRelease(result, options, "")
}

// DecodeTablesStatisticsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains DecodeTablesStatistics admission.
func DecodeTablesStatisticsForRelease(result session.Result, options TablesStatisticsOptions, version string) (TablesStatisticsResult, error) {
	p, err := tablesStatisticsDatasetPlanForRelease(options, version)
	if err != nil {
		return TablesStatisticsResult{}, err
	}
	return decodeDatasetTablesStatistics(result, p)
}

func decodeDatasetTablesStatistics(result session.Result, p datasetSelection) (TablesStatisticsResult, error) {
	index, err := datasetColumns(result, p)
	if err != nil {
		return TablesStatisticsResult{}, err
	}
	rows := make([]TablesStatisticsRow, len(result.Rows))
	for i, r := range result.Rows {
		rows[i] = TablesStatisticsRow{Name: r[index["TABLE_NAME"]], EstimatedRows: r[index["ROW_COUNT"]], LastAnalyzed: r[index["LAST_ANALYZED"]]}
	}
	return TablesStatisticsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadTablesStatistics executes once through an admitted complete bounded reader.
// Query/terminal/close/cancellation/domain failures publish no successful prefix.
func ReadTablesStatistics(ctx context.Context, reader Reader, request TablesStatisticsRequest) (TablesStatisticsResult, error) {
	return ReadTablesStatisticsForRelease(ctx, reader, request, "")
}

// ReadTablesStatisticsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ReadTablesStatistics admission.
func ReadTablesStatisticsForRelease(ctx context.Context, reader Reader, request TablesStatisticsRequest, version string) (TablesStatisticsResult, error) {
	p, err := tablesStatisticsDatasetPlanForRelease(request.Options, version)
	if err != nil {
		return TablesStatisticsResult{}, err
	}
	if !projection.ValidReader(reader) || request.Reference.Validate() != nil {
		return TablesStatisticsResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return TablesStatisticsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return TablesStatisticsResult{}, err
	}
	facts, err := decodeDatasetTablesStatistics(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return TablesStatisticsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// TablesStatisticsRows returns the actual caller-native cursor; its caller owns
// Next/Scan/Err/Close, affinity, cancellation and finite stream budgets.
//
//oracleinfo:json TablesStatisticsJSON forward
func TablesStatisticsRows(ctx context.Context, q rowset.Queryer, options TablesStatisticsOptions) (*sql.Rows, error) {
	return TablesStatisticsRowsForRelease(ctx, q, options, "")
}

// TablesStatisticsRowsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains TablesStatisticsRows admission.
//
//oracleinfo:json TablesStatisticsJSONForRelease validate readDatasetJSON p decodeDatasetTablesStatistics p
func TablesStatisticsRowsForRelease(ctx context.Context, q rowset.Queryer, options TablesStatisticsOptions, version string) (*sql.Rows, error) {
	p, err := tablesStatisticsDatasetPlanForRelease(options, version)
	if err != nil {
		return nil, err
	}
	r, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return r, nil
}

// TableInventoryRequest permits a names-only alternative when independent
// counts will be collected. Both references belong to the same admitted lease.
type TableInventoryRequest struct {
	OracleVersion, Owner string
	AllowNamesOnly       bool
	Statistics, Names    reference.Reference
}

// TableInventory never represents absent statistics as recorded SQL NULLs.
type TableInventory struct {
	Statistics        *TablesStatisticsResult
	Names             *TablesResult
	StatisticsFailure error `json:"-"`
}

// ReadTableInventory keeps the same exact owner and table eligibility on both reads.
func ReadTableInventory(ctx context.Context, r Reader, req TableInventoryRequest) (TableInventory, error) {
	major, ok := oracleversion.LegacyFactMajor(req.OracleVersion)
	if !ok {
		return TableInventory{}, ErrUnsupportedVersion
	}
	if req.AllowNamesOnly && !projection.DistinctReferences(req.Statistics, req.Names) {
		return TableInventory{}, ErrInvalidRequest
	}
	stats, err := ReadTablesStatisticsForRelease(ctx, r, TablesStatisticsRequest{Options: TablesStatisticsOptions{OracleMajor: major, Owner: req.Owner}, Reference: req.Statistics}, req.OracleVersion)
	if err == nil {
		return TableInventory{Statistics: &stats}, nil
	}
	out := TableInventory{StatisticsFailure: err}
	if !req.AllowNamesOnly || ctx.Err() != nil || !projection.OnlyDiagnostic(err, "ORA-00904", "ORA-00942", "ORA-01031") {
		return out, err
	}
	names, err := ReadTablesForRelease(ctx, r, TablesRequest{Options: TablesOptions{OracleMajor: major, Owner: req.Owner}, Reference: req.Names}, req.OracleVersion)
	if err == nil {
		out.Names = &names
	}
	return out, err
}
