package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// StructureScope selects a single owner-scoped dictionary observation.
// Long expressions remain text. They must never be executed as SQL.
type StructureScope string

const (
	StructureObjectOrigins         StructureScope = "objects"
	StructureTableLayouts          StructureScope = "part_tables"
	StructureTableMembers          StructureScope = "tab_partitions"
	StructureTableSubmembers       StructureScope = "tab_subpartitions"
	StructurePartitionKeys         StructureScope = "part_key_columns"
	StructureSubpartitionKeys      StructureScope = "subpart_key_columns"
	StructureIndexLayouts          StructureScope = "part_indexes"
	StructureIndexMembers          StructureScope = "ind_partitions"
	StructureIndexSubmembers       StructureScope = "ind_subpartitions"
	StructureIndexColumns          StructureScope = "ind_columns"
	StructureIndexExpressions      StructureScope = "ind_expressions"
	StructureConstraintColumns     StructureScope = "cons_columns"
	StructureConstraintDefinitions StructureScope = "constraints"
	StructureIdentitySequences     StructureScope = "tab_identity_cols"
	StructureVirtualColumns        StructureScope = "tab_cols"
	StructureAuxiliaryTables       StructureScope = "tables"
	StructureNestedStorage         StructureScope = "nested_tables"
	StructureMaterializedViewLogs  StructureScope = "mview_logs"
	StructureSecondaryObjects      StructureScope = "secondary_objects"
)

// ObjectStructureOptions identifies one exact schema in the admitted container.
type ObjectStructureOptions struct {
	OracleVersion, Owner string
	Scope                StructureScope
}

// ObjectStructureRequest supplies the statement reference and envelope limits.
type ObjectStructureRequest struct {
	Options   ObjectStructureOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// ObjectStructure retains the raw dictionary identity, local container and
// selected attributes of a structural observation. Object is the table, index,
// constraint, log or dependent name indicated by Scope. A nil attribute was not
// selected, while a non-nil Null value is an observed SQL NULL. Neither implies
// absence. A generated name alone does not establish a relationship.
type ObjectStructure struct {
	Scope                                                              StructureScope
	Owner, Object, SourceContainerID                                   session.Value
	ObjectType, SubobjectName, Generated                               *session.Value
	Secondary, EditionName, PartitioningType                           *session.Value
	PartitionCount, SubpartitionCount                                  *session.Value
	SubpartitioningType, PartitioningKeyCount, SubpartitioningKeyCount *session.Value
	PartitionConstraint, Interval, AutoList                            *session.Value
	PartitionName, PartitionPosition, Composite                        *session.Value
	HighValueLength, HighValueLengthUnit, HighValue, SubpartitionName  *session.Value
	SubpartitionPosition, ColumnName, ColumnPosition                   *session.Value
	TableName, Locality, Alignment                                     *session.Value
	TableOwner, Descend, ColumnExpression                              *session.Value
	Position, ConstraintType, ReferencedOwner                          *session.Value
	ReferencedConstraint, DeleteRule, Deferrable                       *session.Value
	Deferred, IndexOwner, IndexName                                    *session.Value
	OriginContainerID, SearchCondition, GenerationType                 *session.Value
	SequenceName, HiddenColumn, UserGenerated                          *session.Value
	VirtualColumn, DataType, DefaultLength, DefaultLengthUnit          *session.Value
	DataDefault, IOTType, IOTName                                      *session.Value
	Nested, ParentTableName, ParentTableColumn                         *session.Value
	Master, SecondaryObjectDataType                                    *session.Value
}

// ObjectStructureResult preserves complete rows and duplicate candidates in
// source order. Only a successful owned read establishes transport completion.
type ObjectStructureResult struct {
	Provenance DatasetProvenance
	Rows       []ObjectStructure
}

// Column names and predicates come only from this closed selection. LONG
// projections are last so a reader never needs a second LONG in the same row.
type structureView struct {
	source, owner, object, fields, ordering, predicate string
}

func structuralView(scope StructureScope) (structureView, error) {
	switch scope {
	case StructureObjectOrigins:
		return structureView{"DBA_OBJECTS", "OWNER", "OBJECT_NAME", "OBJECT_TYPE SUBOBJECT_NAME GENERATED SECONDARY EDITION_NAME", "OBJECT_TYPE SUBOBJECT_NAME EDITION_NAME", "d.OBJECT_TYPE IN ('TABLE','INDEX','TABLE PARTITION','TABLE SUBPARTITION','INDEX PARTITION','INDEX SUBPARTITION','LOB','LOB PARTITION','LOB SUBPARTITION','SEQUENCE','TRIGGER','MATERIALIZED VIEW','VIEW')"}, nil
	case StructureTableLayouts:
		return structureView{"DBA_PART_TABLES", "OWNER", "TABLE_NAME", "PARTITIONING_TYPE SUBPARTITIONING_TYPE PARTITION_COUNT PARTITIONING_KEY_COUNT SUBPARTITIONING_KEY_COUNT REF_PTN_CONSTRAINT_NAME INTERVAL AUTOLIST", "", ""}, nil
	case StructureTableMembers:
		return structureView{"DBA_TAB_PARTITIONS", "TABLE_OWNER", "TABLE_NAME", "PARTITION_NAME PARTITION_POSITION SUBPARTITION_COUNT COMPOSITE INTERVAL HIGH_VALUE_LENGTH HIGH_VALUE", "PARTITION_POSITION", ""}, nil
	case StructureTableSubmembers:
		return structureView{"DBA_TAB_SUBPARTITIONS", "TABLE_OWNER", "TABLE_NAME", "PARTITION_NAME SUBPARTITION_NAME SUBPARTITION_POSITION HIGH_VALUE_LENGTH HIGH_VALUE", "PARTITION_NAME SUBPARTITION_POSITION", ""}, nil
	case StructurePartitionKeys:
		return structureView{"DBA_PART_KEY_COLUMNS", "OWNER", "NAME", "OBJECT_TYPE COLUMN_NAME COLUMN_POSITION", "OBJECT_TYPE COLUMN_POSITION", ""}, nil
	case StructureSubpartitionKeys:
		return structureView{"DBA_SUBPART_KEY_COLUMNS", "OWNER", "NAME", "OBJECT_TYPE COLUMN_NAME COLUMN_POSITION", "OBJECT_TYPE COLUMN_POSITION", ""}, nil
	case StructureIndexLayouts:
		return structureView{"DBA_PART_INDEXES", "OWNER", "INDEX_NAME", "TABLE_NAME LOCALITY ALIGNMENT PARTITIONING_TYPE SUBPARTITIONING_TYPE PARTITION_COUNT PARTITIONING_KEY_COUNT SUBPARTITIONING_KEY_COUNT", "", ""}, nil
	case StructureIndexMembers:
		return structureView{"DBA_IND_PARTITIONS", "INDEX_OWNER", "INDEX_NAME", "PARTITION_NAME PARTITION_POSITION SUBPARTITION_COUNT COMPOSITE HIGH_VALUE_LENGTH HIGH_VALUE", "PARTITION_POSITION", ""}, nil
	case StructureIndexSubmembers:
		return structureView{"DBA_IND_SUBPARTITIONS", "INDEX_OWNER", "INDEX_NAME", "PARTITION_NAME SUBPARTITION_NAME SUBPARTITION_POSITION HIGH_VALUE_LENGTH HIGH_VALUE", "PARTITION_NAME SUBPARTITION_POSITION", ""}, nil
	case StructureIndexColumns:
		return structureView{"DBA_IND_COLUMNS", "INDEX_OWNER", "INDEX_NAME", "TABLE_OWNER TABLE_NAME COLUMN_NAME COLUMN_POSITION DESCEND", "COLUMN_POSITION", ""}, nil
	case StructureIndexExpressions:
		return structureView{"DBA_IND_EXPRESSIONS", "INDEX_OWNER", "INDEX_NAME", "TABLE_OWNER TABLE_NAME COLUMN_POSITION COLUMN_EXPRESSION", "COLUMN_POSITION", ""}, nil
	case StructureConstraintColumns:
		return structureView{"DBA_CONS_COLUMNS", "OWNER", "CONSTRAINT_NAME", "TABLE_NAME COLUMN_NAME POSITION", "TABLE_NAME POSITION", ""}, nil
	case StructureConstraintDefinitions:
		return structureView{"DBA_CONSTRAINTS", "OWNER", "CONSTRAINT_NAME", "TABLE_NAME CONSTRAINT_TYPE GENERATED R_OWNER R_CONSTRAINT_NAME DELETE_RULE DEFERRABLE DEFERRED INDEX_OWNER INDEX_NAME ORIGIN_CON_ID SEARCH_CONDITION", "TABLE_NAME", ""}, nil
	case StructureIdentitySequences:
		return structureView{"DBA_TAB_IDENTITY_COLS", "OWNER", "TABLE_NAME", "COLUMN_NAME GENERATION_TYPE SEQUENCE_NAME", "COLUMN_NAME", ""}, nil
	case StructureVirtualColumns:
		return structureView{"DBA_TAB_COLS", "OWNER", "TABLE_NAME", "COLUMN_NAME HIDDEN_COLUMN USER_GENERATED VIRTUAL_COLUMN DATA_TYPE DEFAULT_LENGTH DATA_DEFAULT", "COLUMN_NAME", "d.VIRTUAL_COLUMN = 'YES'"}, nil
	case StructureAuxiliaryTables:
		return structureView{"DBA_TABLES", "OWNER", "TABLE_NAME", "IOT_TYPE IOT_NAME NESTED SECONDARY", "", "d.IOT_TYPE IS NOT NULL OR d.NESTED = 'YES' OR d.SECONDARY = 'Y'"}, nil
	case StructureNestedStorage:
		return structureView{"DBA_NESTED_TABLES", "OWNER", "TABLE_NAME", "PARENT_TABLE_NAME PARENT_TABLE_COLUMN", "", ""}, nil
	case StructureMaterializedViewLogs:
		return structureView{"DBA_MVIEW_LOGS", "LOG_OWNER", "LOG_TABLE", "MASTER", "", ""}, nil
	case StructureSecondaryObjects:
		return structureView{"DBA_SECONDARY_OBJECTS", "SECONDARY_OBJECT_OWNER", "SECONDARY_OBJECT_NAME", "INDEX_OWNER INDEX_NAME SECONDARY_OBJDATA_TYPE", "INDEX_OWNER INDEX_NAME", ""}, nil
	}
	return structureView{}, ErrInvalidRequest
}

func structureInteger(name string) bool {
	switch name {
	case "SOURCE_CON_ID", "PARTITION_POSITION", "SUBPARTITION_POSITION", "COLUMN_POSITION", "POSITION", "PARTITION_COUNT", "SUBPARTITION_COUNT", "HIGH_VALUE_LENGTH", "DEFAULT_LENGTH", "PARTITIONING_KEY_COUNT", "SUBPARTITIONING_KEY_COUNT":
		return true
	}
	return false
}

func objectStructurePlan(o ObjectStructureOptions) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(o.OracleVersion)
	if !ok || datasetMajor(major) != nil {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	if _, err := QuoteIdentifier(o.Owner); err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	v, err := structuralView(o.Scope)
	if err != nil {
		return datasetSelection{}, err
	}
	p := datasetSelection{
		args:       []any{o.Owner},
		provenance: DatasetProvenance{Source: v.source, Scope: "connected_dictionary_exact_owner", Owner: o.Owner, OracleMajor: major},
	}
	var expressions []string
	add := func(expr, name string) {
		kind := rowset.Text
		if structureInteger(name) {
			kind = rowset.Integer
		}
		p.schema = append(p.schema, rowset.Column{Name: name, Kind: kind})
		expressions = append(expressions, expr+" AS "+name)
	}
	add("d."+v.owner, "OWNER")
	add("d."+v.object, "OBJECT_NAME")
	add("TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))", "SOURCE_CON_ID")
	for _, field := range strings.Fields(v.fields) {
		if field == "HIGH_VALUE" || field == "DATA_DEFAULT" {
			unit := "HIGH_VALUE_LENGTH_UNIT"
			if field == "DATA_DEFAULT" {
				unit = "DEFAULT_LENGTH_UNIT"
			}
			add("CASE WHEN SUBSTR(SYS_CONTEXT('USERENV', 'LANGUAGE'), -9) = '.AL32UTF8' THEN 'AL32UTF8_BYTES' ELSE 'UNVERIFIED' END", unit)
		}
		add("d."+field, field)
	}
	p.sql = "SELECT " + strings.Join(expressions, ", ") + " FROM SYS." + v.source + " d WHERE " + binaryStorageKey("d."+v.owner) + " = " + binaryStorageKey(":1")
	if v.predicate != "" {
		p.sql += " AND (" + v.predicate + ")"
	}
	order := []string{binaryStorageKey("d." + v.object)}
	for _, field := range strings.Fields(v.ordering) {
		expr := "d." + field
		if !structureInteger(field) {
			expr = binaryStorageKey(expr)
		}
		order = append(order, expr)
	}
	p.sql += " ORDER BY " + strings.Join(order, ", ")
	return p, nil
}

// ObjectStructureStatement returns read-only SQL and a bound schema name.
func ObjectStructureStatement(o ObjectStructureOptions) (string, []any, error) {
	p, err := objectStructurePlan(o)
	return p.sql, p.args, err
}

func decodeObjectStructure(data session.Result, p datasetSelection, scope StructureScope) (ObjectStructureResult, error) {
	var integers []string
	for _, c := range p.schema {
		if c.Kind == rowset.Integer {
			integers = append(integers, c.Name)
		}
	}
	idx, err := datasetColumns(data, p, integers...)
	if err != nil {
		return ObjectStructureResult{}, err
	}
	rows := make([]ObjectStructure, len(data.Rows))
	for i, cols := range data.Rows {
		field := func(k string) *session.Value {
			return optionalDictionaryValue(cols, idx, k)
		}
		row := ObjectStructure{
			Scope: scope, Owner: cols[idx["OWNER"]], Object: cols[idx["OBJECT_NAME"]], SourceContainerID: cols[idx["SOURCE_CON_ID"]],
			ObjectType:          field("OBJECT_TYPE"),
			SubobjectName:       field("SUBOBJECT_NAME"),
			Generated:           field("GENERATED"),
			Secondary:           field("SECONDARY"),
			EditionName:         field("EDITION_NAME"),
			PartitioningType:    field("PARTITIONING_TYPE"),
			SubpartitioningType: field("SUBPARTITIONING_TYPE"),
			PartitionCount:      field("PARTITION_COUNT"), SubpartitionCount: field("SUBPARTITION_COUNT"),
			PartitioningKeyCount:    field("PARTITIONING_KEY_COUNT"),
			SubpartitioningKeyCount: field("SUBPARTITIONING_KEY_COUNT"),
			PartitionConstraint:     field("REF_PTN_CONSTRAINT_NAME"),
			Interval:                field("INTERVAL"),
			AutoList:                field("AUTOLIST"),
			PartitionName:           field("PARTITION_NAME"),
			PartitionPosition:       field("PARTITION_POSITION"),
			Composite:               field("COMPOSITE"),
			HighValueLength:         field("HIGH_VALUE_LENGTH"),
			HighValueLengthUnit:     field("HIGH_VALUE_LENGTH_UNIT"),
			HighValue:               field("HIGH_VALUE"),
			SubpartitionName:        field("SUBPARTITION_NAME"),
			SubpartitionPosition:    field("SUBPARTITION_POSITION"),
			ColumnName:              field("COLUMN_NAME"),
			ColumnPosition:          field("COLUMN_POSITION"),
			TableName:               field("TABLE_NAME"),
			Locality:                field("LOCALITY"),
			Alignment:               field("ALIGNMENT"),
			TableOwner:              field("TABLE_OWNER"),
			Descend:                 field("DESCEND"),
			ColumnExpression:        field("COLUMN_EXPRESSION"),
			Position:                field("POSITION"),
			ConstraintType:          field("CONSTRAINT_TYPE"),
			ReferencedOwner:         field("R_OWNER"),
			ReferencedConstraint:    field("R_CONSTRAINT_NAME"),
			DeleteRule:              field("DELETE_RULE"),
			Deferrable:              field("DEFERRABLE"),
			Deferred:                field("DEFERRED"),
			IndexOwner:              field("INDEX_OWNER"),
			IndexName:               field("INDEX_NAME"),
			OriginContainerID:       field("ORIGIN_CON_ID"),
			SearchCondition:         field("SEARCH_CONDITION"),
			GenerationType:          field("GENERATION_TYPE"),
			SequenceName:            field("SEQUENCE_NAME"),
			HiddenColumn:            field("HIDDEN_COLUMN"),
			UserGenerated:           field("USER_GENERATED"),
			VirtualColumn:           field("VIRTUAL_COLUMN"),
			DataType:                field("DATA_TYPE"),
			DefaultLength:           field("DEFAULT_LENGTH"),
			DefaultLengthUnit:       field("DEFAULT_LENGTH_UNIT"),
			DataDefault:             field("DATA_DEFAULT"),
			IOTType:                 field("IOT_TYPE"),
			IOTName:                 field("IOT_NAME"),
			Nested:                  field("NESTED"),
			ParentTableName:         field("PARENT_TABLE_NAME"),
			ParentTableColumn:       field("PARENT_TABLE_COLUMN"),
			Master:                  field("MASTER"),
			SecondaryObjectDataType: field("SECONDARY_OBJDATA_TYPE"),
		}
		if i > 0 && row.SourceContainerID.Text != rows[0].SourceContainerID.Text {
			return ObjectStructureResult{}, ErrInvalidEvidence
		}
		if row.Owner.Null || row.Owner.Text != p.provenance.Owner || !dictionaryIdentity(row.Object) || row.SourceContainerID.Null {
			return ObjectStructureResult{}, ErrInvalidEvidence
		}
		// Both LONG projections carry a dictionary byte length when selected.
		if !validDictionaryLong(row.HighValue, row.HighValueLength, row.HighValueLengthUnit) || !validDictionaryLong(row.DataDefault, row.DefaultLength, row.DefaultLengthUnit) {
			return ObjectStructureResult{}, ErrInvalidEvidence
		}
		// Attribute paths are dictionary values, not identifiers to quote or bind.
		if col := row.ColumnName; col != nil && (col.Null || col.Text == "" || len(col.Text) > 4000 || !utf8.ValidString(col.Text) || strings.ContainsRune(col.Text, 0)) {
			return ObjectStructureResult{}, ErrInvalidEvidence
		}
		for _, key := range []*session.Value{row.PartitionName, row.SubpartitionName, row.TableOwner, row.TableName, row.ParentTableName, row.Master, row.ObjectType} {
			if key != nil && !dictionaryIdentity(*key) {
				return ObjectStructureResult{}, ErrInvalidEvidence
			}
		}
		for _, pos := range []*session.Value{row.PartitionPosition, row.SubpartitionPosition, row.ColumnPosition} {
			if pos != nil && (pos.Null || strings.Trim(pos.Text, "0") == "") {
				return ObjectStructureResult{}, ErrInvalidEvidence
			}
		}
		rows[i] = row
	}
	return ObjectStructureResult{Provenance: p.provenance, Rows: rows}, nil
}

// DecodeObjectStructure validates all rows without asserting cursor completion.
func DecodeObjectStructure(data session.Result, o ObjectStructureOptions) (ObjectStructureResult, error) {
	p, err := objectStructurePlan(o)
	if err != nil {
		return ObjectStructureResult{}, err
	}
	return decodeObjectStructure(data, p, o.Scope)
}

// ReadObjectStructure reads one bounded observation. No rows are returned on
// invalid evidence, capacity failure, cancellation or a transport error.
func ReadObjectStructure(ctx context.Context, reader Reader, request ObjectStructureRequest) (ObjectStructureResult, error) {
	p, err := objectStructurePlan(request.Options)
	if err != nil {
		return ObjectStructureResult{}, err
	}
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
		return ObjectStructureResult{}, ErrInvalidRequest
	}
	limits, err := rowset.Resolve(request.Limits)
	if err != nil {
		return ObjectStructureResult{}, err
	}
	if err := datasetReadError(ctx, p, nil); err != nil {
		return ObjectStructureResult{}, err
	}
	data, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return ObjectStructureResult{}, err
	}
	if !projection.FitsBufferedLimits(data, limits) {
		return ObjectStructureResult{}, datasetReadError(ctx, p, rowset.ErrCapacity)
	}
	result, err := decodeObjectStructure(data, p, request.Options.Scope)
	if err = datasetReadError(ctx, p, err); err != nil {
		return ObjectStructureResult{}, err
	}
	result.Provenance.Complete = true
	return result, nil
}

// ObjectStructureRows returns the caller's own native cursor. The caller must
// check iteration and close errors before relying on the observations.
func ObjectStructureRows(ctx context.Context, q rowset.Queryer, o ObjectStructureOptions) (*sql.Rows, error) {
	p, err := objectStructurePlan(o)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// ObjectStructureJSON publishes a complete, validated owner-scoped envelope.
func ObjectStructureJSON(ctx context.Context, q rowset.Queryer, o ObjectStructureOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := objectStructurePlan(o)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(data session.Result) error {
		_, err := decodeObjectStructure(data, p, o.Scope)
		return err
	})
}
