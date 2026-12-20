package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// TablePartitionLevel selects either table partitions or their subpartitions.
type TablePartitionLevel string

const (
	TablePartition    TablePartitionLevel = "partition"
	TableSubpartition TablePartitionLevel = "subpartition"
)

// TablePartitionOptions admits one exact application table in the connected container.
type TablePartitionOptions struct {
	OracleVersion string
	Owner         string
	Table         string
	Level         TablePartitionLevel
}

// TablePartitionRequest carries the caller's scope and statement reference.
type TablePartitionRequest struct {
	Options   TablePartitionOptions
	Reference reference.Reference
}

// TablePartitionDefinition preserves the dictionary's bound text and reported
// length when the view projects them. Nil bound fields mean the columns are
// unavailable for the release. A selected HIGH_VALUE is LONG and can be SQL
// NULL. BoundLengthUnit states whether the source length can be validated
// against AL32UTF8 bytes or is unverified for another database character set.
// A NULL Subpartition identifies a partition row.
type TablePartitionDefinition struct {
	Owner, Table, Partition, Subpartition   session.Value
	Position, Partitioning, Subpartitioning session.Value
	Bound, BoundLength, BoundLengthUnit     *session.Value
}

// TablePartitionDefinitionsResult retains structural facts independently of statistics.
type TablePartitionDefinitionsResult struct {
	Provenance DatasetProvenance
	Rows       []TablePartitionDefinition
}

// TablePartitionKey retains the exact dictionary column name and ordinal.
type TablePartitionKey struct {
	Owner, Table, ColumnName, Position session.Value
}

// TablePartitionKeysResult retains the ordered keys for the requested level.
type TablePartitionKeysResult struct {
	Provenance DatasetProvenance
	Rows       []TablePartitionKey
}

func tablePartitionSources(level TablePartitionLevel) (members, keys string, err error) {
	switch level {
	case TablePartition:
		return "DBA_TAB_PARTITIONS", "DBA_PART_KEY_COLUMNS", nil
	case TableSubpartition:
		return "DBA_TAB_SUBPARTITIONS", "DBA_SUBPART_KEY_COLUMNS", nil
	default:
		return "", "", ErrInvalidRequest
	}
}

func tablePartitionDefinitionsPlan(options TablePartitionOptions) (datasetSelection, error) {
	source, _, err := tablePartitionSources(options.Level)
	if err != nil {
		return datasetSelection{}, err
	}
	if _, err := QuoteIdentifier(options.Table); err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	plan, err := scopedDictionaryPlanOwner(options.OracleVersion, source, "TABLE_OWNER", options.Owner, options.Table,
		[]string{"OWNER", "TABLE_NAME", "PARTITION_NAME", "SUBPARTITION_NAME", "POSITION", "PARTITIONING_TYPE", "SUBPARTITIONING_TYPE"}, nil)
	if err != nil {
		return datasetSelection{}, err
	}
	subpartition, position := "CAST(NULL AS VARCHAR2(128))", "p.PARTITION_POSITION"
	if options.Level == TableSubpartition {
		subpartition, position = "p.SUBPARTITION_NAME", "p.SUBPARTITION_POSITION"
	}
	// Oracle9i and 10g document no bound columns in DBA_TAB_SUBPARTITIONS.
	// Keep a selected LONG last and preserve its dictionary length.
	boundProjection := ""
	if options.Level == TablePartition || plan.provenance.OracleMajor >= 11 {
		boundProjection = ", TO_CHAR(p.HIGH_VALUE_LENGTH, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS HIGH_VALUE_LENGTH, " +
			"CASE WHEN SUBSTR(SYS_CONTEXT('USERENV', 'LANGUAGE'), -9) = '.AL32UTF8' THEN 'AL32UTF8_BYTES' ELSE 'UNVERIFIED' END AS HIGH_VALUE_LENGTH_UNIT, " +
			"p.HIGH_VALUE AS HIGH_VALUE"
		plan.schema = append(plan.schema, rowset.Column{Name: "HIGH_VALUE_LENGTH", Kind: rowset.Text},
			rowset.Column{Name: "HIGH_VALUE_LENGTH_UNIT", Kind: rowset.Text}, rowset.Column{Name: "HIGH_VALUE", Kind: rowset.Text})
	}
	plan.sql = "SELECT p.TABLE_OWNER AS OWNER, p.TABLE_NAME AS TABLE_NAME, p.PARTITION_NAME AS PARTITION_NAME, " +
		subpartition + " AS SUBPARTITION_NAME, " +
		"TO_CHAR(" + position + ", 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS POSITION, " +
		"t.PARTITIONING_TYPE AS PARTITIONING_TYPE, t.SUBPARTITIONING_TYPE AS SUBPARTITIONING_TYPE" + boundProjection +
		" FROM " + source + " p JOIN DBA_PART_TABLES t ON NLSSORT(t.OWNER, 'NLS_SORT=BINARY') = NLSSORT(p.TABLE_OWNER, 'NLS_SORT=BINARY') " +
		"AND NLSSORT(t.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(p.TABLE_NAME, 'NLS_SORT=BINARY') " +
		"WHERE NLSSORT(p.TABLE_OWNER, 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY') " +
		"AND NLSSORT(p.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(:2, 'NLS_SORT=BINARY') " +
		"ORDER BY NLSSORT(p.PARTITION_NAME, 'NLS_SORT=BINARY'), " + position
	plan.provenance.Scope = "connected_container_exact_table_partition_definition"
	return plan, nil
}

// TablePartitionDefinitionsStatement selects structural facts by exact owner, table and level.
func TablePartitionDefinitionsStatement(options TablePartitionOptions) (string, []any, error) {
	plan, err := tablePartitionDefinitionsPlan(options)
	return plan.sql, plan.args, err
}

// DecodeTablePartitionDefinitions validates the selected shape without asserting transport completion.
func DecodeTablePartitionDefinitions(result session.Result, options TablePartitionOptions) (TablePartitionDefinitionsResult, error) {
	plan, err := tablePartitionDefinitionsPlan(options)
	if err != nil {
		return TablePartitionDefinitionsResult{}, err
	}
	rows, err := decodeTablePartitionDefinitions(result, plan)
	if err != nil {
		return TablePartitionDefinitionsResult{}, err
	}
	return TablePartitionDefinitionsResult{Provenance: plan.provenance, Rows: rows}, nil
}

func decodeTablePartitionDefinitions(result session.Result, plan datasetSelection) ([]TablePartitionDefinition, error) {
	subpartitions := plan.provenance.Source == "DBA_TAB_SUBPARTITIONS"
	seen := make(map[[2]string]bool, len(result.Rows))
	return decodeScopedDictionary(result, plan, func(values []session.Value, col map[string]int) (TablePartitionDefinition, bool) {
		row := TablePartitionDefinition{
			Owner: values[col["OWNER"]], Table: values[col["TABLE_NAME"]], Partition: values[col["PARTITION_NAME"]],
			Subpartition: values[col["SUBPARTITION_NAME"]], Position: values[col["POSITION"]],
			Partitioning: values[col["PARTITIONING_TYPE"]], Subpartitioning: values[col["SUBPARTITIONING_TYPE"]],
			Bound: optionalDictionaryValue(values, col, "HIGH_VALUE"), BoundLength: optionalDictionaryValue(values, col, "HIGH_VALUE_LENGTH"),
			BoundLengthUnit: optionalDictionaryValue(values, col, "HIGH_VALUE_LENGTH_UNIT"),
		}
		key := [2]string{row.Partition.Text, row.Subpartition.Text}
		pos, posErr := strconv.ParseUint(row.Position.Text, 10, 64)
		validChild := subpartitions && dictionaryIdentity(row.Subpartition) || !subpartitions && row.Subpartition.Null
		valid := row.Table.Text == plan.provenance.Table && dictionaryIdentity(row.Table) && dictionaryIdentity(row.Partition) &&
			validChild && !seen[key] && !row.Position.Null && posErr == nil && pos > 0 && validTablePartitionBound(row) &&
			!row.Partitioning.Null && row.Partitioning.Text != "" && !row.Subpartitioning.Null && row.Subpartitioning.Text != ""
		seen[key] = true
		return row, valid
	})
}

func validTablePartitionBound(row TablePartitionDefinition) bool {
	return validDictionaryLong(row.Bound, row.BoundLength, row.BoundLengthUnit)
}

// Verify byte lengths only when the database character set matches Go strings.
func validDictionaryLong(value, size, unit *session.Value) bool {
	if value == nil {
		return true
	}
	if size == nil || unit == nil {
		return false
	}
	utf8Bytes := unit.Text == "AL32UTF8_BYTES"
	if unit.Null || (!utf8Bytes && unit.Text != "UNVERIFIED") {
		return false
	}
	length, err := strconv.ParseUint(size.Text, 10, 64)
	if value.Null {
		return size.Null || err == nil && length == 0
	}
	if value.Text == "" || size.Null || err != nil || length == 0 {
		return false
	}
	// Only AL32UTF8 establishes equivalence with the driver's UTF-8 string bytes.
	return !utf8Bytes || utf8.ValidString(value.Text) && length == uint64(len(value.Text))
}

// ReadTablePartitionDefinitions returns one complete structural dictionary observation.
func ReadTablePartitionDefinitions(ctx context.Context, reader Reader, request TablePartitionRequest) (TablePartitionDefinitionsResult, error) {
	plan, err := tablePartitionDefinitionsPlan(request.Options)
	if err != nil {
		return TablePartitionDefinitionsResult{}, err
	}
	rows, err := readScopedDictionary(ctx, reader, request.Reference, plan, decodeTablePartitionDefinitions)
	if err != nil {
		return TablePartitionDefinitionsResult{}, err
	}
	plan.provenance.Complete = true
	return TablePartitionDefinitionsResult{Provenance: plan.provenance, Rows: rows}, nil
}

// TablePartitionDefinitionsRows returns the actual caller-native cursor.
func TablePartitionDefinitionsRows(ctx context.Context, q rowset.Queryer, options TablePartitionOptions) (*sql.Rows, error) {
	plan, err := tablePartitionDefinitionsPlan(options)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, plan)
}

// TablePartitionDefinitionsJSON publishes validated structural rows atomically.
func TablePartitionDefinitionsJSON(ctx context.Context, q rowset.Queryer, options TablePartitionOptions, limits rowset.Limits) (json.RawMessage, error) {
	plan, err := tablePartitionDefinitionsPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, plan, limits, func(result session.Result) error {
		_, err := decodeTablePartitionDefinitions(result, plan)
		return err
	})
}

func tablePartitionKeysPlan(options TablePartitionOptions) (datasetSelection, error) {
	_, source, err := tablePartitionSources(options.Level)
	if err != nil {
		return datasetSelection{}, err
	}
	if _, err := QuoteIdentifier(options.Table); err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	plan, err := scopedDictionaryPlan(options.OracleVersion, source, options.Owner, options.Table,
		[]string{"OWNER", "TABLE_NAME", "COLUMN_NAME", "COLUMN_POSITION"}, nil)
	if err != nil {
		return datasetSelection{}, err
	}
	plan.sql = "SELECT k.OWNER AS OWNER, k.NAME AS TABLE_NAME, k.COLUMN_NAME AS COLUMN_NAME, " +
		"TO_CHAR(k.COLUMN_POSITION, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS COLUMN_POSITION FROM " + source + " k" +
		" WHERE NLSSORT(k.OWNER, 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY')" +
		" AND NLSSORT(k.NAME, 'NLS_SORT=BINARY') = NLSSORT(:2, 'NLS_SORT=BINARY')" +
		" AND k.OBJECT_TYPE = 'TABLE' ORDER BY k.COLUMN_POSITION"
	// Order by the numeric source column so the text projection cannot put 10 before 2.
	plan.provenance.Scope = "connected_container_exact_table_partition_keys"
	return plan, nil
}

// TablePartitionKeysStatement selects the ordered keys for an exact table and level.
func TablePartitionKeysStatement(options TablePartitionOptions) (string, []any, error) {
	plan, err := tablePartitionKeysPlan(options)
	return plan.sql, plan.args, err
}

// DecodeTablePartitionKeys validates dictionary key names and ordinals.
func DecodeTablePartitionKeys(result session.Result, options TablePartitionOptions) (TablePartitionKeysResult, error) {
	plan, err := tablePartitionKeysPlan(options)
	if err != nil {
		return TablePartitionKeysResult{}, err
	}
	rows, err := decodeTablePartitionKeys(result, plan)
	if err != nil {
		return TablePartitionKeysResult{}, err
	}
	return TablePartitionKeysResult{Provenance: plan.provenance, Rows: rows}, nil
}

func decodeTablePartitionKeys(result session.Result, plan datasetSelection) ([]TablePartitionKey, error) {
	var position uint64
	return decodeScopedDictionary(result, plan, func(values []session.Value, col map[string]int) (TablePartitionKey, bool) {
		row := TablePartitionKey{Owner: values[col["OWNER"]], Table: values[col["TABLE_NAME"]], ColumnName: values[col["COLUMN_NAME"]], Position: values[col["COLUMN_POSITION"]]}
		pos, err := strconv.ParseUint(row.Position.Text, 10, 64)
		valid := dictionaryIdentity(row.Table) && row.Table.Text == plan.provenance.Table &&
			!row.ColumnName.Null && row.ColumnName.Text != "" && !row.Position.Null && err == nil && pos > position
		position = pos
		return row, valid
	})
}

// ReadTablePartitionKeys returns one complete observation of ordered key columns.
func ReadTablePartitionKeys(ctx context.Context, reader Reader, request TablePartitionRequest) (TablePartitionKeysResult, error) {
	plan, err := tablePartitionKeysPlan(request.Options)
	if err != nil {
		return TablePartitionKeysResult{}, err
	}
	rows, err := readScopedDictionary(ctx, reader, request.Reference, plan, decodeTablePartitionKeys)
	if err != nil {
		return TablePartitionKeysResult{}, err
	}
	plan.provenance.Complete = true
	return TablePartitionKeysResult{Provenance: plan.provenance, Rows: rows}, nil
}

// TablePartitionKeysRows returns the actual caller-native cursor.
func TablePartitionKeysRows(ctx context.Context, q rowset.Queryer, options TablePartitionOptions) (*sql.Rows, error) {
	plan, err := tablePartitionKeysPlan(options)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, plan)
}

// TablePartitionKeysJSON publishes validated key columns atomically.
func TablePartitionKeysJSON(ctx context.Context, q rowset.Queryer, options TablePartitionOptions, limits rowset.Limits) (json.RawMessage, error) {
	plan, err := tablePartitionKeysPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, plan, limits, func(result session.Result) error {
		_, err := decodeTablePartitionKeys(result, plan)
		return err
	})
}
