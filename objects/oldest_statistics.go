package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-info/classification"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// OldestStatisticsRequest retains the existing capability/owner/sample selection
// and adds a caller-owned reference. It never classifies application owners.
type OldestStatisticsRequest struct {
	Options   StatisticsOptions
	Owners    []string
	Reference reference.Reference
}

// OldestStatisticsResult preserves the existing nullable Statistics model.
// Complete refers to the selected sample transport, never the whole dictionary.
type OldestStatisticsResult struct {
	Provenance DatasetProvenance
	Rows       []Statistics
}

func oldestDatasetPlan(options StatisticsOptions, owners []string) (datasetSelection, error) {
	return statisticsDatasetPlan(options, owners, nil)
}

func statisticsDatasetPlan(options StatisticsOptions, owners []string, selected *classifiedSelection) (datasetSelection, error) {
	switch options.OracleMajor {
	case 11, 12, 18, 19, 21, 23:
	default:
		return datasetSelection{}, ErrUnsupportedVersion
	}
	query, args, err := statisticsStatement(options, owners, selected)
	if err != nil {
		return datasetSelection{}, err
	}
	schema := make([]rowset.Column, 0, 9)
	for _, name := range statisticsNames(options.OracleMajor) {
		schema = append(schema, rowset.Column{Name: name, Kind: rowset.Text})
	}
	p := datasetSelection{sql: query, args: args, schema: schema, provenance: DatasetProvenance{Source: "DBA_TAB_STATISTICS", OracleMajor: options.OracleMajor, Scope: "admitted_owner_oldest_statistics_sample", Limit: options.Limit, Owners: append([]string(nil), owners...), OracleMaintainedFilter: options.OracleMaintainedAvailable}}
	if selected != nil {
		p.excludedOwners = selected.excluded
		p.provenance.OracleMaintainedFilter = selected.userFlag || selected.objectFlag
		p.provenance.Scope = "classified_oldest_statistics_sample"
	}
	return p, nil
}

// DecodeOldestStatistics adds source/sample provenance around the existing pure
// decoder, retaining nullable fields and explicit optional SCOPE admission.
func DecodeOldestStatistics(result session.Result, options StatisticsOptions, owners ...string) (OldestStatisticsResult, error) {
	p, err := oldestDatasetPlan(options, owners)
	if err != nil {
		return OldestStatisticsResult{}, err
	}
	return decodeOldestDataset(result, p)
}

func decodeOldestDataset(result session.Result, p datasetSelection) (OldestStatisticsResult, error) {
	if _, err := datasetColumns(result, p); err != nil {
		return OldestStatisticsResult{}, err
	}
	rows, err := DecodeStatistics(result, p.provenance.OracleMajor, p.provenance.Limit)
	if err != nil {
		return OldestStatisticsResult{}, errors.Join(ErrInvalidEvidence, err)
	}
	for _, r := range rows {
		if len(p.excludedOwners) > 0 && (!r.Owner.Valid || r.Owner.String == "" || slices.Contains(p.excludedOwners, r.Owner.String)) {
			return OldestStatisticsResult{}, ErrInvalidEvidence
		}
		if len(p.provenance.Owners) > 0 {
			admitted := false
			for _, owner := range p.provenance.Owners {
				admitted = admitted || (r.Owner.Valid && r.Owner.String == owner)
			}
			if !admitted {
				return OldestStatisticsResult{}, ErrInvalidEvidence
			}
		}
	}
	return OldestStatisticsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadOldestStatistics executes the admitted sample once and publishes no failed
// prefix. Source limits and Oracle-maintained capability remain explicit.
func ReadOldestStatistics(ctx context.Context, reader Reader, request OldestStatisticsRequest) (OldestStatisticsResult, error) {
	p, err := oldestDatasetPlan(request.Options, request.Owners)
	if err != nil {
		return OldestStatisticsResult{}, err
	}
	return readOldestStatistics(ctx, reader, request.Reference, p)
}

func readOldestStatistics(ctx context.Context, reader Reader, ref reference.Reference, p datasetSelection) (OldestStatisticsResult, error) {
	var err error
	if !validDatasetReader(reader) || ref.Validate() != nil {
		return OldestStatisticsResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return OldestStatisticsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: ref})
	if err = datasetReadError(ctx, p, err); err != nil {
		return OldestStatisticsResult{}, err
	}
	facts, err := decodeOldestDataset(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return OldestStatisticsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// OldestStatisticsRows returns the actual native sample cursor. Caller owns its
// complete lifecycle/budgets; a full sample never proves dictionary completeness.
func OldestStatisticsRows(ctx context.Context, q rowset.Queryer, options StatisticsOptions, owners ...string) (*sql.Rows, error) {
	p, err := oldestDatasetPlan(options, owners)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// OldestStatisticsJSON owns a separate cursor, preserves source order/NULLs and
// publishes no bytes on terminal, close, cancellation, domain or capacity errors.
func OldestStatisticsJSON(ctx context.Context, q rowset.Queryer, options StatisticsOptions, limits rowset.Limits, owners ...string) (json.RawMessage, error) {
	p, err := oldestDatasetPlan(options, owners)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeOldestDataset(r, p); return err })
}

// OldestStatisticsOptions carries the source selectors for the options-based fact APIs.
type OldestStatisticsOptions struct {
	StatisticsOptions
	Owners []string
}

// OldestStatisticsStatementWithOptions selects the same source as OldestStatisticsStatement using one options value.
func OldestStatisticsStatementWithOptions(options OldestStatisticsOptions) (string, []any, error) {
	return OldestStatisticsStatement(options.StatisticsOptions, options.Owners...)
}

// DecodeOldestStatisticsWithOptions selects the same source as DecodeOldestStatistics using one options value.
func DecodeOldestStatisticsWithOptions(result session.Result, options OldestStatisticsOptions) (OldestStatisticsResult, error) {
	return DecodeOldestStatistics(result, options.StatisticsOptions, options.Owners...)
}

// OldestStatisticsRowsWithOptions selects the same source as OldestStatisticsRows using one options value.
func OldestStatisticsRowsWithOptions(ctx context.Context, q rowset.Queryer, options OldestStatisticsOptions) (*sql.Rows, error) {
	return OldestStatisticsRows(ctx, q, options.StatisticsOptions, options.Owners...)
}

// OldestStatisticsJSONWithOptions selects the same source as OldestStatisticsJSON using one options value.
func OldestStatisticsJSONWithOptions(ctx context.Context, q rowset.Queryer, options OldestStatisticsOptions, limits rowset.Limits) (json.RawMessage, error) {
	return OldestStatisticsJSON(ctx, q, options.StatisticsOptions, limits, options.Owners...)
}

// These limits bound the selected result and the Oracle IN list, respectively.
// They are API budgets, not database limits or query-cost guarantees.
const (
	MaxStatisticsRows   = 1000
	MaxStatisticsOwners = 1000
)

var (
	ErrUnsupportedStatisticsVersion = errors.New("unsupported Oracle statistics version")
	ErrInvalidStatisticsOptions     = errors.New("invalid Oracle statistics options")
	ErrStatisticsOwnersRequired     = errors.New("admitted statistics owners required")
	ErrInvalidStatisticsEvidence    = errors.New("invalid Oracle statistics evidence")
)

// StatisticsOptions selects a bounded current-container dictionary observation.
// OracleMaintainedAvailable is an admitted dictionary capability, not inferred
// from major 12: DBA_USERS documents this column from 12.1.0.2. Without it,
// callers must supply a reliably classified application-owner allowlist.
type StatisticsOptions struct {
	OracleMajor               int
	Limit                     int
	OracleMaintainedAvailable bool
}

// Statistics retains recorded optimizer values, not current row counts. A NULL
// NumRows or LastAnalyzed is unrecorded/unknown, never a synthesized zero or date.
// A selected NULL StatTypeLocked denotes no statistics lock; non-NULL lock labels
// remain exact source text. Partition and Subpartition are independent identity
// fields. Scope is unselected (nil) on 11g, or a selected nullable SHARED/SESSION
// value on 12+. No timezone, freshness, application-owner or health is inferred.
type Statistics struct {
	Owner          sql.NullString
	Table          sql.NullString
	Partition      sql.NullString
	Subpartition   sql.NullString
	ObjectType     sql.NullString
	NumRows        sql.NullString
	LastAnalyzed   sql.NullString
	StatTypeLocked sql.NullString
	Scope          *sql.NullString
}

// OldestStatisticsStatement selects at most Limit rows across admitted owners,
// with NULL analysis dates first, then oldest dates and binary identity ordering.
// The limit and owner names are bound values. An empty owner list requires the
// admitted ORACLE_MAINTAINED capability and requires its exact 'N' flag;
// that flag alone does not establish application ownership. Otherwise the caller
// supplies the entire owner admission, with no heuristic internal-schema list.
// The complete bounded selection is not a complete dictionary inventory.
// Callers own grants, current-container admission, deadlines and complete reads.
func OldestStatisticsStatement(options StatisticsOptions, owners ...string) (string, []any, error) {
	return statisticsStatement(options, owners, nil)
}

func statisticsStatement(options StatisticsOptions, owners []string, selected *classifiedSelection) (string, []any, error) {
	if err := validateStatisticsSelection(options.OracleMajor, options.Limit); err != nil {
		return "", nil, err
	}
	if len(owners) > MaxStatisticsOwners || (options.OracleMaintainedAvailable && options.OracleMajor < 12) {
		return "", nil, ErrInvalidStatisticsOptions
	}
	if !options.OracleMaintainedAvailable && len(owners) == 0 {
		return "", nil, ErrStatisticsOwnersRequired
	}
	for _, owner := range owners {
		if _, err := QuoteIdentifier(owner); err != nil {
			return "", nil, ErrInvalidStatisticsOptions
		}
	}
	args := make([]any, len(owners))
	filter := ""
	if len(owners) > 0 {
		values := make([]string, len(owners))
		for i, owner := range owners {
			values[i] = "NLSSORT(:" + strconv.Itoa(i+1) + ", 'NLS_SORT=BINARY')"
			args[i] = owner
		}
		// Character equality/IN can broaden admission under NLS_COMP=LINGUISTIC.
		// Compare binary RAW keys on both sides, including the dictionary join.
		filter = " WHERE NLSSORT(s.OWNER, 'NLS_SORT=BINARY') IN (" + strings.Join(values, ",") + ")"
	}
	source := "DBA_TAB_STATISTICS"
	if selected != nil {
		source = "SYS.DBA_TAB_STATISTICS"
		if filter == "" {
			filter = " WHERE "
		} else {
			filter += " AND "
		}
		filter += selected.statisticsPredicate(&args)
	} else if options.OracleMaintainedAvailable {
		if filter == "" {
			filter = " WHERE "
		} else {
			filter += " AND "
		}
		filter += "EXISTS (SELECT 1 FROM DBA_USERS u WHERE NLSSORT(u.USERNAME, 'NLS_SORT=BINARY')=NLSSORT(s.OWNER, 'NLS_SORT=BINARY') AND u.ORACLE_MAINTAINED='N')"
	}
	names := statisticsNames(options.OracleMajor)
	outer := make([]string, len(names))
	for i, name := range names {
		outer[i] = name + " AS " + name
	}
	// Rank the raw DATE, never its formatted label. Scope disambiguates shared
	// and session-specific GTT statistics rather than merging their identities.
	order := "s.LAST_ANALYZED ASC NULLS FIRST"
	for _, name := range []string{"OWNER", "TABLE_NAME", "PARTITION_NAME", "SUBPARTITION_NAME", "OBJECT_TYPE"} {
		order += ", NLSSORT(s." + name + ", 'NLS_SORT=BINARY') ASC NULLS FIRST"
	}
	inner := "SELECT s.OWNER AS OWNER, s.TABLE_NAME AS TABLE_NAME, s.PARTITION_NAME AS PARTITION_NAME, s.SUBPARTITION_NAME AS SUBPARTITION_NAME, s.OBJECT_TYPE AS OBJECT_TYPE, " +
		"TO_CHAR(s.NUM_ROWS, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS NUM_ROWS, " +
		"TO_CHAR(s.LAST_ANALYZED, 'YYYY-MM-DD\"T\"HH24:MI:SS', 'NLS_CALENDAR=GREGORIAN') AS LAST_ANALYZED, s.STATTYPE_LOCKED AS STATTYPE_LOCKED"
	if options.OracleMajor >= 12 {
		inner += ", s.SCOPE AS SCOPE"
		order += ", NLSSORT(s.SCOPE, 'NLS_SORT=BINARY') ASC NULLS FIRST"
	}
	inner += ", ROW_NUMBER() OVER (ORDER BY " + order + ") AS STATISTICS_RANK FROM " + source + " s" + filter
	args = append(args, options.Limit)
	return "SELECT " + strings.Join(outer, ", ") + " FROM (" + inner + ") WHERE STATISTICS_RANK<=:" +
		strconv.Itoa(len(args)) + " ORDER BY STATISTICS_RANK", args, nil
}

// DecodeStatistics validates all aliases, row widths and the admitted row bound
// before returning any facts. It preserves source order, duplicates and raw NULL
// values. A successful empty selection differs from an unavailable/failed read.
// Never pass a failed, truncated or unfinalized cursor prefix as a complete Result.
func DecodeStatistics(result session.Result, major, limit int) ([]Statistics, error) {
	if err := validateStatisticsSelection(major, limit); err != nil {
		return nil, err
	}
	if len(result.Rows) > limit {
		return nil, ErrInvalidStatisticsEvidence
	}
	index, ok := projection.Columns(result, statisticsNames(major)...)
	if !ok {
		return nil, ErrInvalidStatisticsEvidence
	}
	facts := make([]Statistics, 0, len(result.Rows))
	for _, row := range result.Rows {
		field := func(name string) sql.NullString {
			value := row[index[name]]
			if value.Null {
				return sql.NullString{}
			}
			return sql.NullString{String: strings.Clone(value.Text), Valid: true}
		}
		fact := Statistics{
			Owner: field("OWNER"), Table: field("TABLE_NAME"),
			Partition: field("PARTITION_NAME"), Subpartition: field("SUBPARTITION_NAME"),
			ObjectType: field("OBJECT_TYPE"), NumRows: field("NUM_ROWS"),
			LastAnalyzed: field("LAST_ANALYZED"), StatTypeLocked: field("STATTYPE_LOCKED"),
		}
		if major >= 12 {
			scope := field("SCOPE")
			fact.Scope = &scope
		}
		facts = append(facts, fact)
	}
	return facts, nil
}

func validateStatisticsSelection(major, limit int) error {
	if major < 11 {
		return ErrUnsupportedStatisticsVersion
	}
	if limit < 1 || limit > MaxStatisticsRows {
		return ErrInvalidStatisticsOptions
	}
	return nil
}

func statisticsNames(major int) []string {
	names := []string{"OWNER", "TABLE_NAME", "PARTITION_NAME", "SUBPARTITION_NAME", "OBJECT_TYPE", "NUM_ROWS", "LAST_ANALYZED", "STATTYPE_LOCKED"}
	if major >= 12 {
		names = append(names, "SCOPE")
	}
	return names
}

// ClassifiedOldestStatisticsOptions restricts the admitted selection before aggregation
// or sampling. Preserve the context with the observation for later replay.
type ClassifiedOldestStatisticsOptions struct {
	Context classification.Context
	Owners  []string
	Limit   int
}

type ClassifiedOldestStatisticsRequest struct {
	Options   ClassifiedOldestStatisticsOptions
	Reference reference.Reference
}

func classifiedOldestStatisticsPlan(o ClassifiedOldestStatisticsOptions) (datasetSelection, error) {
	c, err := classifySelection(o.Context)
	if err != nil {
		return datasetSelection{}, err
	}
	return statisticsDatasetPlan(StatisticsOptions{OracleMajor: c.major, Limit: o.Limit, OracleMaintainedAvailable: c.userFlag}, o.Owners, c)
}

// ClassifiedOldestStatisticsStatement returns the narrowed SQL and bound values.
func ClassifiedOldestStatisticsStatement(o ClassifiedOldestStatisticsOptions) (string, []any, error) {
	p, err := classifiedOldestStatisticsPlan(o)
	return p.sql, p.args, err
}

// DecodeClassifiedOldestStatistics validates a supplied result without asserting completion.
func DecodeClassifiedOldestStatistics(r session.Result, o ClassifiedOldestStatisticsOptions) (OldestStatisticsResult, error) {
	p, err := classifiedOldestStatisticsPlan(o)
	if err != nil {
		return OldestStatisticsResult{}, err
	}
	return decodeOldestDataset(r, p)
}

// ReadClassifiedOldestStatistics reads the selected scope on the caller's admitted reader.
func ReadClassifiedOldestStatistics(ctx context.Context, r Reader, req ClassifiedOldestStatisticsRequest) (OldestStatisticsResult, error) {
	p, err := classifiedOldestStatisticsPlan(req.Options)
	if err != nil {
		return OldestStatisticsResult{}, err
	}
	return readOldestStatistics(ctx, r, req.Reference, p)
}

// ClassifiedOldestStatisticsRows returns a native cursor; caller owns iteration, budgets, Err and Close.
func ClassifiedOldestStatisticsRows(ctx context.Context, q rowset.Queryer, o ClassifiedOldestStatisticsOptions) (*sql.Rows, error) {
	p, err := classifiedOldestStatisticsPlan(o)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// ClassifiedOldestStatisticsJSON uses a separate cursor and publishes only a complete result.
func ClassifiedOldestStatisticsJSON(ctx context.Context, q rowset.Queryer, o ClassifiedOldestStatisticsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := classifiedOldestStatisticsPlan(o)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeOldestDataset(r, p); return err })
}
