package objects

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/marcuoli/go-oracle-info/internal/datetime"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// TableMetricKind selects one exact aggregate over an admitted local table.
type TableMetricKind string

const (
	DuplicateKeys TableMetricKind = "duplicate_keys"
	TimeBuckets   TableMetricKind = "time_buckets"
	MonetarySum   TableMetricKind = "monetary_sum"
	DateRange     TableMetricKind = "date_range"
)

// TableMetricType is the expected connected dictionary type of a column.
type TableMetricType string

const (
	MetricNumber      TableMetricType = "NUMBER"
	MetricText        TableMetricType = "TEXT"
	MetricDate        TableMetricType = "DATE"
	MetricTimestamp   TableMetricType = "TIMESTAMP"
	MetricTimestampTZ TableMetricType = "TIMESTAMP WITH TIME ZONE"
)

// TableMetricColumn identifies a selected exact dictionary column and type.
type TableMetricColumn struct {
	Name string
	Type TableMetricType
}

// TimeBucket selects the Gregorian interval. Zoned timestamps are bucketed in UTC.
type TimeBucket string

const (
	BucketDay   TimeBucket = "DD"
	BucketMonth TimeBucket = "MM"
)

// TableMetricOptions selects one ordinary application table. Choose exactly one
// of Current or Snapshot. Current is statement-consistent and carries no SCN.
// Historical reads have no silent current-read fallback. MaxBuckets bounds
// emitted groups; actual scan work is governed by caller admission and deadline.
type TableMetricOptions struct {
	OracleVersion string
	Owner         string
	Table         string
	Kind          TableMetricKind
	Columns       []TableMetricColumn
	Bucket        TimeBucket
	MaxBuckets    int
	Current       bool
	Snapshot      *TableSnapshot
}

// TableMetricRequest supplies the caller's references for metadata, endpoint
// identity and the selected aggregate. Use one owned physical connection.
type TableMetricRequest struct {
	Options           TableMetricOptions
	MetadataReference reference.Reference
	ScopeReference    reference.Reference
	Reference         reference.Reference
}

// TableMetricRow retains exact projected scalar values and SQL NULL. Nil fields
// were not projected by this metric. Duplicate groups include NULL keys using
// Oracle GROUP BY semantics and publish counts only.
type TableMetricRow struct {
	DuplicateGroups *session.Value
	DuplicateRows   *session.Value
	BucketStart     *session.Value
	Rows            *session.Value
	NonNull         *session.Value
	Sum             *session.Value
	Minimum         *session.Value
	Maximum         *session.Value
}

// TableMetricResult records the confirmed observer and exact selected evidence.
// A pure decoder does not populate Endpoint or mark the transport complete.
type TableMetricResult struct {
	Kind      TableMetricKind
	Owner     string
	Table     string
	TimeBasis string
	Snapshot  *TableSnapshot
	Endpoint  *TableSnapshot
	Rows      []TableMetricRow
	Complete  bool
}

var (
	// ErrTableMetricScope means the expected local table, types or snapshot scope
	// could not be established. No application-table statement was attempted.
	ErrTableMetricScope = errors.New("could not confirm Oracle table metric scope")
	metricNumber        = regexp.MustCompile("^[+-]?(?:[0-9]+(?:[.][0-9]*)?|[.][0-9]+)(?:[eE][+-]?[0-9]+)?$")
	metricTimestampType = regexp.MustCompile("^TIMESTAMP(?:\\([0-9]\\))?( WITH TIME ZONE)?$")
)

type tableMetricPlan struct {
	options TableMetricOptions
	value   datasetSelection
	table   datasetSelection
	scope   datasetSelection
	basis   string
}

func selectTableMetric(options TableMetricOptions) (tableMetricPlan, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return tableMetricPlan{}, ErrUnsupportedVersion
	}
	if options.Current == (options.Snapshot != nil) || len(options.Columns) == 0 || len(options.Columns) > 8 ||
		(options.Snapshot != nil && !validTableSnapshot(*options.Snapshot, major, tableCaptureSnapshot)) {
		return tableMetricPlan{}, ErrInvalidRequest
	}
	owner, eOwner := QuoteIdentifier(options.Owner)
	table, eTable := QuoteIdentifier(options.Table)
	if eOwner != nil || eTable != nil {
		return tableMetricPlan{}, ErrInvalidRequest
	}
	switch strings.ToUpper(options.Owner) {
	case "SYS", "SYSTEM", "PUBLIC":
		return tableMetricPlan{}, ErrInvalidRequest
	}
	keys := make([]string, len(options.Columns))
	seen := make(map[string]bool)
	for i, column := range options.Columns {
		name, err := QuoteIdentifier(column.Name)
		if err != nil || seen[column.Name] {
			return tableMetricPlan{}, ErrInvalidRequest
		}
		switch column.Type {
		case MetricNumber, MetricText, MetricDate, MetricTimestamp, MetricTimestampTZ:
		default:
			return tableMetricPlan{}, ErrInvalidRequest
		}
		seen[column.Name] = true
		keys[i] = "t." + name
	}
	if options.Kind != DuplicateKeys && len(keys) != 1 {
		return tableMetricPlan{}, ErrInvalidRequest
	}
	if options.Kind != TimeBuckets && (options.Bucket != "" || options.MaxBuckets != 0) {
		return tableMetricPlan{}, ErrInvalidRequest
	}
	options.Columns = append([]TableMetricColumn(nil), options.Columns...)
	var args []any
	from := " FROM " + owner + "." + table
	if options.Snapshot != nil {
		local := *options.Snapshot
		options.Snapshot = &local
		from += " AS OF SCN TO_NUMBER(:1)"
		args = append(args, local.SCN)
	}
	from += " t"
	column := keys[0]
	kind := options.Columns[0].Type
	temporal := column
	basis := ""
	switch kind {
	case MetricTimestampTZ:
		temporal = "SYS_EXTRACT_UTC(" + column + ")"
		basis = "utc"
	case MetricDate, MetricTimestamp:
		basis = "civil"
	}
	number := exactOracleNumber
	var statement string
	var names []string
	switch options.Kind {
	case DuplicateKeys:
		group := strings.Join(keys, ", ")
		statement = "SELECT " + number("COUNT(*)") + " AS DUPLICATE_GROUPS, " +
			number("NVL(SUM(g.GROUP_ROWS), 0)") + " AS DUPLICATE_ROWS" +
			" FROM (SELECT COUNT(*) AS GROUP_ROWS" + from + " GROUP BY " + group + " HAVING COUNT(*) > 1) g"
		names = strings.Fields("DUPLICATE_GROUPS DUPLICATE_ROWS")
		basis = ""
	case MonetarySum:
		if kind != MetricNumber {
			return tableMetricPlan{}, ErrInvalidRequest
		}
		statement = "SELECT " + number("COUNT(*)") + " AS ROW_COUNT, " + number("COUNT("+column+")") + " AS NON_NULL_COUNT, " +
			number("SUM("+column+")") + " AS EXACT_SUM" + from
		names = strings.Fields("ROW_COUNT NON_NULL_COUNT EXACT_SUM")
	case DateRange:
		if basis == "" {
			return tableMetricPlan{}, ErrInvalidRequest
		}
		statement = "SELECT " + number("g.ROW_COUNT") + " AS ROW_COUNT, " + number("g.NON_NULL_COUNT") + " AS NON_NULL_COUNT, " +
			metricTimeText("g.MIN_VALUE", kind) + " AS MIN_VALUE, " + metricTimeText("g.MAX_VALUE", kind) + " AS MAX_VALUE " +
			"FROM (SELECT COUNT(*) AS ROW_COUNT, COUNT(" + temporal + ") AS NON_NULL_COUNT, MIN(" + temporal + ") AS MIN_VALUE, MAX(" + temporal + ") AS MAX_VALUE" + from + ") g"
		names = strings.Fields("ROW_COUNT NON_NULL_COUNT MIN_VALUE MAX_VALUE")
	case TimeBuckets:
		if basis == "" || (options.Bucket != BucketDay && options.Bucket != BucketMonth) || options.MaxBuckets <= 0 || options.MaxBuckets > 1200 {
			return tableMetricPlan{}, ErrInvalidRequest
		}
		bucket := "TRUNC(CAST(" + temporal + " AS DATE), '" + string(options.Bucket) + "')"
		limit := fmt.Sprintf(":%d", len(args)+1)
		args = append(args, options.MaxBuckets+1)
		statement = "SELECT " + metricTimeText("g.BUCKET_VALUE", MetricDate) + " AS BUCKET_START, " +
			number("g.ROW_COUNT") + " AS ROW_COUNT FROM (SELECT " + bucket + " AS BUCKET_VALUE, COUNT(*) AS ROW_COUNT" +
			from + " GROUP BY " + bucket + " ORDER BY BUCKET_VALUE NULLS LAST) g WHERE ROWNUM <= " + limit
		names = strings.Fields("BUCKET_START ROW_COUNT")
	default:
		return tableMetricPlan{}, ErrInvalidRequest
	}
	scope, err := tableSnapshotSelection(options.OracleVersion, metricScopeMode(options))
	if err != nil {
		return tableMetricPlan{}, err
	}
	value := datasetSelection{sql: statement, args: args, schema: textSchema(names),
		provenance: DatasetProvenance{Source: "selected_application_table", OracleMajor: major, Scope: "caller_admitted_endpoint_table_metric", Owner: options.Owner, Table: options.Table}}
	return tableMetricPlan{options: options, value: value, table: tableMetricMetadata(options, major), scope: scope, basis: basis}, nil
}

func textSchema(names []string) []rowset.Column {
	schema := make([]rowset.Column, len(names))
	for i, name := range names {
		schema[i] = rowset.Column{Name: name, Kind: rowset.Text}
	}
	return schema
}

func metricTimeText(value string, kind TableMetricType) string {
	expression := datetime.GregorianDate(value)
	switch kind {
	case MetricTimestamp:
		expression = datetime.GregorianTimestamp9(value)
	case MetricTimestampTZ:
		expression = datetime.GregorianUTCTimestamp9(value)
	}
	return "CASE WHEN " + value + " IS NULL THEN NULL ELSE CASE WHEN TO_CHAR(" + value +
		", 'BC', 'NLS_DATE_LANGUAGE=American') = 'BC' THEN '-' END || LTRIM(" + expression + ", '-') END"
}

func tableMetricMetadata(options TableMetricOptions, major int) datasetSelection {
	const binary = ", 'NLS_SORT=BINARY')"
	const columns = "SELECT t.OWNER AS OWNER, t.TABLE_NAME AS TABLE_NAME, c.COLUMN_NAME AS COLUMN_NAME, c.DATA_TYPE AS DATA_TYPE, c.DATA_TYPE_OWNER AS DATA_TYPE_OWNER"
	ordinary := " AND t.TEMPORARY = 'N' AND t.NESTED = 'NO' AND t.SECONDARY = 'N' AND t.IOT_TYPE IS NULL AND t.CLUSTER_NAME IS NULL" +
		" AND NOT EXISTS (SELECT 1 FROM ALL_EXTERNAL_TABLES e WHERE NLSSORT(e.OWNER, 'NLS_SORT=BINARY')=NLSSORT(t.OWNER, 'NLS_SORT=BINARY')" +
		" AND NLSSORT(e.TABLE_NAME, 'NLS_SORT=BINARY')=NLSSORT(t.TABLE_NAME, 'NLS_SORT=BINARY'))"
	if major >= 19 {
		// A hybrid table can expose external partitions even when it is
		// absent from ALL_EXTERNAL_TABLES.
		ordinary += " AND t.HYBRID = 'NO'"
	}
	fields := make([]string, len(options.Columns))
	args := []any{options.Owner, options.Table}
	for i, column := range options.Columns {
		fields[i] = fmt.Sprintf("NLSSORT(:%d%s", i+3, binary)
		args = append(args, column.Name)
	}
	statement := columns + " FROM ALL_TABLES t JOIN ALL_TAB_COLUMNS c ON NLSSORT(t.OWNER" + binary +
		"=NLSSORT(c.OWNER" + binary + " AND NLSSORT(t.TABLE_NAME" + binary + "=NLSSORT(c.TABLE_NAME" + binary +
		" WHERE NLSSORT(t.OWNER" + binary + "=NLSSORT(:1" + binary + " AND NLSSORT(t.TABLE_NAME" + binary + "=NLSSORT(:2" + binary +
		ordinary + " AND NLSSORT(c.COLUMN_NAME" + binary + " IN (" + strings.Join(fields, ", ") + ")"
	return datasetSelection{sql: statement, args: args, schema: textSchema(strings.Fields("OWNER TABLE_NAME COLUMN_NAME DATA_TYPE DATA_TYPE_OWNER")),
		provenance: DatasetProvenance{Source: "ALL_TABLES/ALL_TAB_COLUMNS/ALL_EXTERNAL_TABLES", OracleMajor: major, Scope: "visible_ordinary_local_table_columns", Owner: options.Owner, Table: options.Table}}
}

func matchesMetricType(raw string, expected TableMetricType) bool {
	switch expected {
	case MetricText:
		switch raw {
		case "VARCHAR2", "NVARCHAR2", "CHAR", "NCHAR":
			return true
		}
		return false
	case MetricTimestamp, MetricTimestampTZ:
		match := metricTimestampType.FindStringSubmatch(raw)
		return match != nil && (match[1] != "") == (expected == MetricTimestampTZ)
	default:
		return raw == string(expected)
	}
}

func verifyMetricMetadata(raw session.Result, plan tableMetricPlan) error {
	i, err := datasetColumns(raw, plan.table)
	if err != nil {
		return err
	}
	if len(raw.Rows) != len(plan.options.Columns) {
		return ErrTableMetricScope
	}
	expected := make(map[string]TableMetricType, len(plan.options.Columns))
	for _, column := range plan.options.Columns {
		expected[column.Name] = column.Type
	}
	for _, row := range raw.Rows {
		name := row[i["COLUMN_NAME"]].Text
		kind, selected := expected[name]
		if !selected || row[i["OWNER"]].Text != plan.options.Owner || row[i["TABLE_NAME"]].Text != plan.options.Table ||
			!row[i["DATA_TYPE_OWNER"]].Null || !matchesMetricType(row[i["DATA_TYPE"]].Text, kind) {
			return ErrTableMetricScope
		}
		delete(expected, name)
	}
	return nil
}

func readAggregateSource(ctx context.Context, p datasetSelection, read func(datasetSelection) (session.Result, error)) (session.Result, error) {
	if err := datasetReadError(ctx, p, nil); err != nil {
		return session.Result{}, err
	}
	raw, err := read(p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return session.Result{}, err
	}
	return raw, nil
}

func metricScopeMode(options TableMetricOptions) tableSnapshotMode {
	if options.Snapshot != nil {
		return tableVerifySnapshot
	}
	return tableCurrentScope
}

func verifyMetricEndpoint(ctx context.Context, plan tableMetricPlan, read func(datasetSelection) (session.Result, error)) (TableSnapshot, error) {
	raw, err := readAggregateSource(ctx, plan.scope, read)
	if err != nil {
		return TableSnapshot{}, err
	}
	scope, err := decodeTableSnapshot(raw, plan.scope, metricScopeMode(plan.options))
	if err != nil {
		return TableSnapshot{}, err
	}
	if plan.options.Snapshot != nil {
		expected := *plan.options.Snapshot
		expected.SCN = ""
		if scope != expected {
			return TableSnapshot{}, ErrTableMetricScope
		}
	}
	raw, err = readAggregateSource(ctx, plan.table, read)
	if err != nil {
		return TableSnapshot{}, err
	}
	if err = verifyMetricMetadata(raw, plan); err != nil {
		return TableSnapshot{}, err
	}
	return scope, nil
}

// TableMetricStatement returns the value query for a caller that already proved
// the exact ordinary table, types and snapshot scope on its owned connection.
// ReadTableMetric, TableMetricRows and TableMetricJSON perform those checks.
func TableMetricStatement(options TableMetricOptions) (string, []any, error) {
	p, err := selectTableMetric(options)
	return p.value.sql, p.value.args, err
}

// DecodeTableMetric validates the full aggregate without claiming preflight or EOF.
func DecodeTableMetric(raw session.Result, options TableMetricOptions) (TableMetricResult, error) {
	p, err := selectTableMetric(options)
	if err != nil {
		return TableMetricResult{}, err
	}
	return decodeTableMetric(raw, p)
}

func decodeTableMetric(raw session.Result, plan tableMetricPlan) (TableMetricResult, error) {
	index, err := datasetColumns(raw, plan.value)
	if err != nil {
		return TableMetricResult{}, err
	}
	if plan.options.Kind == TimeBuckets {
		if len(raw.Rows) > plan.options.MaxBuckets {
			return TableMetricResult{}, rowset.ErrCapacity
		}
	} else if len(raw.Rows) != 1 {
		return TableMetricResult{}, ErrInvalidEvidence
	}
	out := TableMetricResult{Kind: plan.options.Kind, Owner: plan.options.Owner, Table: plan.options.Table,
		TimeBasis: plan.basis, Snapshot: plan.options.Snapshot, Rows: make([]TableMetricRow, 0, len(raw.Rows))}
	for _, row := range raw.Rows {
		field := func(name string) *session.Value {
			i, ok := index[name]
			if !ok {
				return nil
			}
			v := row[i]
			return &v
		}
		fact := TableMetricRow{DuplicateGroups: field("DUPLICATE_GROUPS"), DuplicateRows: field("DUPLICATE_ROWS"),
			BucketStart: field("BUCKET_START"), Rows: field("ROW_COUNT"), NonNull: field("NON_NULL_COUNT"),
			Sum: field("EXACT_SUM"), Minimum: field("MIN_VALUE"), Maximum: field("MAX_VALUE")}
		for _, count := range []*session.Value{fact.DuplicateGroups, fact.DuplicateRows, fact.Rows, fact.NonNull} {
			if count != nil && (count.Null || !snapshotInteger(count.Text, false)) {
				return TableMetricResult{}, ErrInvalidEvidence
			}
		}
		if (fact.Sum != nil && !fact.Sum.Null && !metricNumber.MatchString(fact.Sum.Text)) ||
			!validMetricTime(fact.BucketStart, MetricDate) || !validMetricTime(fact.Minimum, plan.options.Columns[0].Type) ||
			!validMetricTime(fact.Maximum, plan.options.Columns[0].Type) {
			return TableMetricResult{}, ErrInvalidEvidence
		}
		out.Rows = append(out.Rows, fact)
	}
	return out, nil
}

func validMetricTime(v *session.Value, kind TableMetricType) bool {
	if v == nil || v.Null {
		return true
	}
	layout := "2006-01-02T15:04:05"
	if kind == MetricTimestamp || kind == MetricTimestampTZ {
		layout += ".000000000"
	}
	if kind == MetricTimestampTZ {
		layout += "Z"
	}
	value := strings.TrimPrefix(v.Text, "-")
	t, err := time.Parse(layout, value)
	return err == nil && t.Year() > 0 && t.Format(layout) == value
}

// ReadTableMetric checks local identity and ordinary table/column metadata,
// then runs one bounded aggregate on the same caller-owned connection.
func ReadTableMetric(ctx context.Context, reader Reader, request TableMetricRequest) (TableMetricResult, error) {
	p, err := selectTableMetric(request.Options)
	if err != nil {
		return TableMetricResult{}, err
	}
	if !projection.ValidReader(reader) || request.Reference.Validate() != nil ||
		request.ScopeReference.Validate() != nil || request.MetadataReference.Validate() != nil {
		return TableMetricResult{}, ErrInvalidRequest
	}
	endpoint, err := verifyMetricEndpoint(ctx, p, func(current datasetSelection) (session.Result, error) {
		ref := request.MetadataReference
		if current.sql == p.scope.sql {
			ref = request.ScopeReference
		}
		return reader.Query(ctx, session.Statement{Text: current.sql, Args: current.args, Reference: ref})
	})
	if err != nil {
		return TableMetricResult{}, err
	}
	raw, err := readAggregateSource(ctx, p.value, func(current datasetSelection) (session.Result, error) {
		return reader.Query(ctx, session.Statement{Text: current.sql, Args: current.args, Reference: request.Reference})
	})
	if err != nil {
		return TableMetricResult{}, err
	}
	out, err := decodeTableMetric(raw, p)
	if err = datasetReadError(ctx, p.value, err); err != nil {
		return TableMetricResult{}, err
	}
	out.Endpoint = &endpoint
	out.Complete = true
	return out, nil
}

func borrowedMetricEndpoint(ctx context.Context, q rowset.Queryer, p tableMetricPlan) (TableSnapshot, error) {
	return verifyMetricEndpoint(ctx, p, func(selection datasetSelection) (session.Result, error) {
		cursor, err := rowset.Query(ctx, q, selection.sql, selection.args...)
		if err != nil {
			return session.Result{}, err
		}
		items, err := rowset.Read(ctx, cursor, selection.schema, rowset.Limits{MaxRows: 9, MaxBytes: 16 << 10})
		if err != nil {
			return session.Result{}, err
		}
		raw, valid := projection.FromRowset(items)
		if !valid {
			return session.Result{}, ErrInvalidEvidence
		}
		return raw, nil
	})
}

// TableMetricRows checks scope through the admitted physical handle and returns
// the real value cursor. The caller must decode the bucket sentinel and own EOF.
//
//oracleinfo:json TableMetricJSON execute encodeTableMetricJSON p
func TableMetricRows(ctx context.Context, q rowset.Queryer, options TableMetricOptions) (*sql.Rows, error) {
	p, err := selectTableMetric(options)
	if err != nil {
		return nil, err
	}
	return openTableMetric(ctx, q, p)
}

func openTableMetric(ctx context.Context, q rowset.Queryer, p tableMetricPlan) (*sql.Rows, error) {
	if _, err := borrowedMetricEndpoint(ctx, q, p); err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.value.sql, p.value.args...)
}

func encodeTableMetricJSON(ctx context.Context, q rowset.Queryer, p tableMetricPlan, limits rowset.Limits) (jsontext.Value, error) {
	if _, err := rowset.Resolve(limits); err != nil {
		return nil, err
	}
	endpoint, err := borrowedMetricEndpoint(ctx, q, p)
	if err != nil {
		return nil, err
	}
	provenance := struct {
		DatasetProvenance
		Kind      TableMetricKind
		TimeBasis string
		Endpoint  TableSnapshot
		Snapshot  *TableSnapshot
	}{p.value.provenance, p.options.Kind, p.basis, endpoint, p.options.Snapshot}
	provenance.Complete = true
	return rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, p.value.sql, p.value.args...), p.value.schema, limits, rowset.EnvelopeOptions{
		Provenance: provenance,
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(raw session.Result) error {
			_, err := decodeTableMetric(raw, p)
			return err
		}),
	})
}
