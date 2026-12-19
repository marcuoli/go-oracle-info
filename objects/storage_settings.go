package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// StorageScope identifies exactly one dictionary granularity. Defaults for
// future partitions are independent of the observed member rows.
type StorageScope string

const (
	TableStorage          StorageScope = "TABLE"
	TableStorageDefault   StorageScope = "TABLE DEFAULT"
	TableStoragePartition StorageScope = "TABLE PARTITION"
	TableStorageSubpart   StorageScope = "TABLE SUBPARTITION"
	IndexStorage          StorageScope = "INDEX"
	IndexStoragePartition StorageScope = "INDEX PARTITION"
	IndexStorageSubpart   StorageScope = "INDEX SUBPARTITION"
	LOBStorage            StorageScope = "LOB COLUMN"
	LOBStorageDefault     StorageScope = "LOB DEFAULT"
	LOBStoragePartition   StorageScope = "LOB PARTITION"
	LOBStorageSubpart     StorageScope = "LOB SUBPARTITION"
)

// StorageSettingsOptions selects a scope in the connected dictionary for one
// exact owner. Object optionally narrows the query to a table or index name.
type StorageSettingsOptions struct {
	OracleVersion string
	Scope         StorageScope
	Owner, Object string
}

// StorageSettingsRequest supplies caller admission, a reference and read bounds.
type StorageSettingsRequest struct {
	Options   StorageSettingsOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// StorageSetting preserves Oracle dictionary values. Partition and
// Subpartition name logical table or index members. LOBPartition retains the
// dictionary name of a LOB partition when available. A nil field denotes an
// unprojected column. A non-nil SQL NULL retains the actual dictionary value.
// Retention is numeric in DBA_LOBS and a mode in the partition views.
type StorageSetting struct {
	Owner, Object                                                  session.Value
	Column, Partition, Subpartition, LOBPartition                  *session.Value
	Partitioned, Composite, Compression, CompressFor, PrefixLength *session.Value
	InRow, SecureFile, Deduplication, Cache, Logging               *session.Value
	Encrypt, Chunk, Retention, PctVersion, Tablespace              *session.Value
	SourceContainerID                                              *session.Value
}

// StorageSettingsResult contains one selected dictionary scope and its rows.
type StorageSettingsResult struct {
	Provenance DatasetProvenance
	Rows       []StorageSetting
}

type storageView struct {
	name, owner, object, join string
	identities, values        []string
}

var lobStorageProperties = []string{
	"IN_ROW", "SECUREFILE", "COMPRESSION", "DEDUPLICATION", "CACHE", "LOGGING",
	"ENCRYPT", "CHUNK", "RETENTION", "PCTVERSION", "TABLESPACE_NAME",
}

func storageSettingsView(scope StorageScope) (storageView, bool) {
	switch scope {
	case TableStorage:
		return storageView{name: "DBA_TABLES", owner: "OWNER", object: "TABLE_NAME", values: []string{"PARTITIONED", "COMPRESSION", "COMPRESS_FOR"}}, true
	case TableStorageDefault:
		return storageView{name: "DBA_PART_TABLES", owner: "OWNER", object: "TABLE_NAME", values: []string{"DEF_COMPRESSION COMPRESSION", "DEF_COMPRESS_FOR COMPRESS_FOR"}}, true
	case TableStoragePartition:
		return storageView{name: "DBA_TAB_PARTITIONS", owner: "TABLE_OWNER", object: "TABLE_NAME", identities: []string{"PARTITION_NAME"}, values: []string{"COMPRESSION", "COMPRESS_FOR", "COMPOSITE"}}, true
	case TableStorageSubpart:
		return storageView{name: "DBA_TAB_SUBPARTITIONS", owner: "TABLE_OWNER", object: "TABLE_NAME", identities: []string{"PARTITION_NAME", "SUBPARTITION_NAME"}, values: []string{"COMPRESSION", "COMPRESS_FOR"}}, true
	case IndexStorage:
		return storageView{name: "DBA_INDEXES", owner: "OWNER", object: "INDEX_NAME", values: []string{"PARTITIONED", "COMPRESSION", "PREFIX_LENGTH"}}, true
	case IndexStoragePartition:
		return storageView{name: "DBA_IND_PARTITIONS", owner: "INDEX_OWNER", object: "INDEX_NAME", identities: []string{"PARTITION_NAME"}, values: []string{"COMPRESSION", "COMPOSITE"}}, true
	case IndexStorageSubpart:
		return storageView{name: "DBA_IND_SUBPARTITIONS", owner: "INDEX_OWNER", object: "INDEX_NAME", identities: []string{"PARTITION_NAME", "SUBPARTITION_NAME"}, values: []string{"COMPRESSION"}}, true
	case LOBStorage:
		return storageView{name: "DBA_LOBS", owner: "OWNER", object: "TABLE_NAME", identities: []string{"COLUMN_NAME"}, values: append(slices.Clone(lobStorageProperties), "PARTITIONED")}, true
	case LOBStorageDefault:
		return storageView{name: "DBA_PART_LOBS", owner: "TABLE_OWNER", object: "TABLE_NAME", identities: []string{"COLUMN_NAME"}, values: []string{
			"DEF_IN_ROW IN_ROW", "DEF_SECUREFILE SECUREFILE", "DEF_COMPRESS COMPRESSION", "DEF_DEDUPLICATE DEDUPLICATION",
			"DEF_CACHE CACHE", "DEF_LOGGING LOGGING", "DEF_ENCRYPT ENCRYPT", "DEF_CHUNK CHUNK",
			"DEF_RETENTION RETENTION", "DEF_PCTVERSION PCTVERSION", "DEF_TABLESPACE_NAME TABLESPACE_NAME",
		}}, true
	case LOBStoragePartition:
		return storageView{name: "DBA_LOB_PARTITIONS", owner: "TABLE_OWNER", object: "TABLE_NAME", identities: []string{"COLUMN_NAME", "PARTITION_NAME"}, values: append(slices.Clone(lobStorageProperties), "LOB_PARTITION_NAME", "COMPOSITE")}, true
	case LOBStorageSubpart:
		// Resolve the logical parent by the table's subpartition name. A
		// generated LOB partition name remains provenance, never the peer key.
		// Keep unresolved and competing matches for the caller to assess.
		join := " LEFT JOIN SYS.DBA_TAB_SUBPARTITIONS p ON " + binaryStorageKey("p.TABLE_OWNER") + " = " + binaryStorageKey("d.TABLE_OWNER") +
			" AND " + binaryStorageKey("p.TABLE_NAME") + " = " + binaryStorageKey("d.TABLE_NAME") +
			" AND " + binaryStorageKey("p.SUBPARTITION_NAME") + " = " + binaryStorageKey("d.SUBPARTITION_NAME")
		return storageView{name: "DBA_LOB_SUBPARTITIONS", owner: "TABLE_OWNER", object: "TABLE_NAME", join: join, identities: []string{"COLUMN_NAME", "p.PARTITION_NAME", "SUBPARTITION_NAME"}, values: append(slices.Clone(lobStorageProperties), "LOB_PARTITION_NAME")}, true
	default:
		return storageView{}, false
	}
}

func binaryStorageKey(expr string) string {
	return "NLSSORT(" + expr + ", 'NLS_SORT=BINARY')"
}

func storageSettingsPlan(options StorageSettingsOptions) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	view, ok := storageSettingsView(options.Scope)
	if !ok {
		return datasetSelection{}, ErrInvalidRequest
	}
	if !storageScopeSupported(major, options.Scope) {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	if _, err := QuoteIdentifier(options.Owner); err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	p := datasetSelection{
		provenance: DatasetProvenance{
			Source: view.name, OracleMajor: major, Owner: options.Owner,
			Scope: "connected_dictionary_exact_owner",
		},
		args: []any{options.Owner},
	}
	if view.object == "INDEX_NAME" {
		p.provenance.Index = options.Object
	} else {
		p.provenance.Table = options.Object
	}
	if view.join != "" {
		p.provenance.Source += "+DBA_TAB_SUBPARTITIONS"
	}

	var selectColumns, order []string
	add := func(expr, alias string, kind rowset.Kind) {
		selectColumns = append(selectColumns, expr+" AS "+alias)
		p.schema = append(p.schema, rowset.Column{Name: alias, Kind: kind})
	}
	add("d."+view.owner, "OWNER", rowset.Text)
	add("d."+view.object, "OBJECT_NAME", rowset.Text)
	order = append(order, binaryStorageKey("d."+view.object))
	for _, identity := range view.identities {
		expr, alias := "d."+identity, identity
		if _, qualified, ok := strings.Cut(identity, "."); ok {
			expr, alias = identity, qualified
		}
		add(expr, alias, rowset.Text)
		order = append(order, binaryStorageKey(expr))
	}
	for _, value := range view.values {
		name, alias, renamed := strings.Cut(value, " ")
		if !renamed {
			alias = name
		}
		if !storageFieldSupported(major, options.Scope, alias) {
			continue
		}
		kind := rowset.Text
		switch alias {
		case "PREFIX_LENGTH", "CHUNK", "PCTVERSION":
			kind = rowset.Integer
		}
		if alias == "RETENTION" && options.Scope == LOBStorage {
			kind = rowset.Integer
		}
		add("d."+name, alias, kind)
	}
	if major >= 12 {
		add("TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))", "SOURCE_CON_ID", rowset.Integer)
	}
	filter := " WHERE " + binaryStorageKey("d."+view.owner) + " = " + binaryStorageKey(":1")
	if options.Object != "" {
		if _, err := QuoteIdentifier(options.Object); err != nil {
			return datasetSelection{}, ErrInvalidRequest
		}
		p.args = append(p.args, options.Object)
		filter += " AND " + binaryStorageKey("d."+view.object) + " = " + binaryStorageKey(":2")
	}
	p.sql = "SELECT " + strings.Join(selectColumns, ", ") + " FROM SYS." + view.name + " d" + view.join + filter + " ORDER BY " + strings.Join(order, ", ")
	return p, nil
}

// The release-specific Reference views expose different fields. Select only
// documented fields and keep older or unprojected evidence distinguishable.
func storageScopeSupported(major int, scope StorageScope) bool {
	switch scope {
	case TableStorage:
		return major >= 10
	case TableStoragePartition, TableStorageSubpart, IndexStorageSubpart:
		return major >= 11
	default:
		return true
	}
}

func storageFieldSupported(major int, scope StorageScope, field string) bool {
	switch field {
	case "COMPRESS_FOR":
		return major >= 11
	case "PARTITIONED", "TABLESPACE_NAME":
		return scope != LOBStorage || major >= 10
	case "COMPRESSION", "ENCRYPT", "SECUREFILE", "DEDUPLICATION", "RETENTION":
		switch scope {
		case LOBStorageDefault, LOBStoragePartition, LOBStorageSubpart:
			return major >= 11
		case LOBStorage:
			return field == "RETENTION" || major >= 11
		}
	}
	return true
}

// StorageSettingsStatement returns the selected read-only SQL and owned binds.
func StorageSettingsStatement(options StorageSettingsOptions) (string, []any, error) {
	p, err := storageSettingsPlan(options)
	return p.sql, p.args, err
}

func decodeStorageSettings(result session.Result, p datasetSelection, scope StorageScope) (StorageSettingsResult, error) {
	var unsigned []string
	for _, column := range p.schema {
		if column.Kind == rowset.Integer {
			unsigned = append(unsigned, column.Name)
		}
	}
	index, err := datasetColumns(result, p, unsigned...)
	if err != nil {
		return StorageSettingsResult{}, err
	}
	wantedObject := p.provenance.Table
	if p.provenance.Index != "" {
		wantedObject = p.provenance.Index
	}
	rows := make([]StorageSetting, len(result.Rows))
	for i, values := range result.Rows {
		field := func(name string) *session.Value {
			pos, ok := index[name]
			if !ok {
				return nil
			}
			value := values[pos]
			return &value
		}
		row := StorageSetting{
			Owner: values[index["OWNER"]], Object: values[index["OBJECT_NAME"]],
			Column: field("COLUMN_NAME"), Partition: field("PARTITION_NAME"), Subpartition: field("SUBPARTITION_NAME"),
			LOBPartition: field("LOB_PARTITION_NAME"), Partitioned: field("PARTITIONED"), Composite: field("COMPOSITE"),
			Compression: field("COMPRESSION"), CompressFor: field("COMPRESS_FOR"), PrefixLength: field("PREFIX_LENGTH"),
			InRow: field("IN_ROW"), SecureFile: field("SECUREFILE"), Deduplication: field("DEDUPLICATION"),
			Cache: field("CACHE"), Logging: field("LOGGING"), Encrypt: field("ENCRYPT"), Chunk: field("CHUNK"),
			Retention: field("RETENTION"), PctVersion: field("PCTVERSION"), Tablespace: field("TABLESPACE_NAME"),
			SourceContainerID: field("SOURCE_CON_ID"),
		}
		if row.Owner.Null || row.Owner.Text != p.provenance.Owner || !dictionaryIdentity(row.Object) ||
			(wantedObject != "" && row.Object.Text != wantedObject) ||
			(row.SourceContainerID != nil && row.SourceContainerID.Null) {
			return StorageSettingsResult{}, ErrInvalidEvidence
		}
		// Oracle can expose an object attribute path up to 4000 bytes in
		// COLUMN_NAME. It is an observed key, never a SQL identifier or bind.
		if row.Column != nil && (row.Column.Null || row.Column.Text == "" || len(row.Column.Text) > 4000 ||
			!utf8.ValidString(row.Column.Text) || strings.ContainsRune(row.Column.Text, 0)) {
			return StorageSettingsResult{}, ErrInvalidEvidence
		}
		if row.Partition != nil && !(scope == LOBStorageSubpart && row.Partition.Null) && !dictionaryIdentity(*row.Partition) ||
			row.Subpartition != nil && !dictionaryIdentity(*row.Subpartition) {
			return StorageSettingsResult{}, ErrInvalidEvidence
		}
		rows[i] = row
	}
	return StorageSettingsResult{Provenance: p.provenance, Rows: rows}, nil
}

// DecodeStorageSettings validates the selected shape without claiming transport completion.
func DecodeStorageSettings(result session.Result, options StorageSettingsOptions) (StorageSettingsResult, error) {
	p, err := storageSettingsPlan(options)
	if err != nil {
		return StorageSettingsResult{}, err
	}
	return decodeStorageSettings(result, p, options.Scope)
}

// ReadStorageSettings collects one complete bounded scope through the admitted reader.
func ReadStorageSettings(ctx context.Context, reader Reader, request StorageSettingsRequest) (StorageSettingsResult, error) {
	p, err := storageSettingsPlan(request.Options)
	if err != nil {
		return StorageSettingsResult{}, err
	}
	if err := validateFactRequest(reader, request.Reference); err != nil {
		return StorageSettingsResult{}, err
	}
	limits, err := rowset.Resolve(request.Limits)
	if err != nil {
		return StorageSettingsResult{}, err
	}
	if err := datasetReadError(ctx, p, nil); err != nil {
		return StorageSettingsResult{}, err
	}
	data, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return StorageSettingsResult{}, err
	}
	if !projection.FitsBufferedLimits(data, limits) {
		return StorageSettingsResult{}, datasetReadError(ctx, p, rowset.ErrCapacity)
	}
	facts, err := decodeStorageSettings(data, p, request.Options.Scope)
	if err = datasetReadError(ctx, p, err); err != nil {
		return StorageSettingsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// StorageSettingsRows returns the actual native cursor. The caller owns its lifetime.
func StorageSettingsRows(ctx context.Context, q rowset.Queryer, options StorageSettingsOptions) (*sql.Rows, error) {
	p, err := storageSettingsPlan(options)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// StorageSettingsJSON publishes an independent complete bounded dictionary observation.
func StorageSettingsJSON(ctx context.Context, q rowset.Queryer, options StorageSettingsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := storageSettingsPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeStorageSettings(result, p, options.Scope)
		return err
	})
}
