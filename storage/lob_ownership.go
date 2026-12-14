package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// LOBOwnershipLevel identifies the dictionary row's granularity.
type LOBOwnershipLevel string

const (
	LOBColumn       LOBOwnershipLevel = "COLUMN"
	LOBPartition    LOBOwnershipLevel = "PARTITION"
	LOBSubpartition LOBOwnershipLevel = "SUBPARTITION"
)

// LOBOwnershipOptions admits one exact table in the connected container.
type LOBOwnershipOptions struct {
	OracleVersion string
	Owner         string
	Table         string
}

// LOBOwnershipRequest carries the admitted scope and caller's statement reference.
type LOBOwnershipRequest struct {
	Options   LOBOwnershipOptions
	Reference reference.Reference
}

// LOBOwnership ties the logical table and column to the separate physical data
// and index names. Member names are distinct from their base segment names.
// A subpartition can lack a resolved parent; duplicate possible mappings are
// retained. A COLUMN row on a partitioned LOB describes its base identity and
// does not prove an allocated standalone segment. Partitioned is nil when the
// release does not project the column.
type LOBOwnership struct {
	Level                             LOBOwnershipLevel
	Owner, Table, Column              session.Value
	Partitioned                       *session.Value
	TablePartition, TableSubpartition session.Value
	DataSegment, IndexSegment         session.Value
	DataMember, IndexMember           session.Value
	SourceContainer                   *session.Value
}

// LOBOwnershipResult retains dictionary relationships and observation provenance.
type LOBOwnershipResult struct {
	Provenance Provenance
	Rows       []LOBOwnership
}

func lobOwnershipPlan(options LOBOwnershipOptions) (selection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return selection{}, ErrUnsupportedVersion
	}
	for _, name := range []string{options.Owner, options.Table} {
		if name == "" || len(name) > 128 || !utf8.ValidString(name) || strings.ContainsRune(name, 0) {
			return selection{}, ErrInvalidRequest
		}
	}
	// Resolve generated names using dictionary relationships. The left join
	// keeps subpartition evidence even when its parent cannot be resolved.
	// DBA_LOBS documents PARTITIONED starting with 10g. The 9i member
	// sources can still establish partition and subpartition relationships.
	lobFlag, resultFlag := "CAST(NULL AS VARCHAR2(3))", ""
	if major >= 10 {
		lobFlag, resultFlag = "PARTITIONED", "PARTITIONED AS PARTITIONED, "
	}
	query := `WITH selected_lobs AS (
 SELECT OWNER AS OWNER, TABLE_NAME AS TABLE_NAME, COLUMN_NAME AS COLUMN_NAME,
        ` + lobFlag + ` AS PARTITIONED, SEGMENT_NAME AS SEGMENT_NAME, INDEX_NAME AS INDEX_NAME
 FROM DBA_LOBS
 WHERE NLSSORT(OWNER, 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY')
   AND NLSSORT(TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(:2, 'NLS_SORT=BINARY')
), selected_partitions AS (
 SELECT l.OWNER AS OWNER, l.TABLE_NAME AS TABLE_NAME, l.COLUMN_NAME AS COLUMN_NAME,
        l.PARTITIONED AS PARTITIONED, l.SEGMENT_NAME AS DATA_SEGMENT_NAME, l.INDEX_NAME AS INDEX_SEGMENT_NAME,
        p.PARTITION_NAME AS TABLE_PARTITION_NAME, p.LOB_PARTITION_NAME AS DATA_MEMBER_NAME,
        p.LOB_INDPART_NAME AS INDEX_MEMBER_NAME
 FROM selected_lobs l JOIN DBA_LOB_PARTITIONS p
   ON NLSSORT(p.TABLE_OWNER, 'NLS_SORT=BINARY') = NLSSORT(l.OWNER, 'NLS_SORT=BINARY')
  AND NLSSORT(p.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(l.TABLE_NAME, 'NLS_SORT=BINARY')
  AND NLSSORT(p.COLUMN_NAME, 'NLS_SORT=BINARY') = NLSSORT(l.COLUMN_NAME, 'NLS_SORT=BINARY')
  AND NLSSORT(p.LOB_NAME, 'NLS_SORT=BINARY') = NLSSORT(l.SEGMENT_NAME, 'NLS_SORT=BINARY')
), ownership AS (
 SELECT 'COLUMN' AS MAPPING_LEVEL, l.OWNER, l.TABLE_NAME, l.COLUMN_NAME, l.PARTITIONED,
        CAST(NULL AS VARCHAR2(128)) AS TABLE_PARTITION_NAME, CAST(NULL AS VARCHAR2(128)) AS TABLE_SUBPARTITION_NAME,
        l.SEGMENT_NAME AS DATA_SEGMENT_NAME, l.INDEX_NAME AS INDEX_SEGMENT_NAME,
        CAST(NULL AS VARCHAR2(128)) AS DATA_MEMBER_NAME, CAST(NULL AS VARCHAR2(128)) AS INDEX_MEMBER_NAME
 FROM selected_lobs l
 UNION ALL
 SELECT 'PARTITION', p.OWNER, p.TABLE_NAME, p.COLUMN_NAME, p.PARTITIONED,
        p.TABLE_PARTITION_NAME, NULL, p.DATA_SEGMENT_NAME, p.INDEX_SEGMENT_NAME, p.DATA_MEMBER_NAME, p.INDEX_MEMBER_NAME
 FROM selected_partitions p
 UNION ALL
 SELECT 'SUBPARTITION', l.OWNER, l.TABLE_NAME, l.COLUMN_NAME, l.PARTITIONED,
        p.TABLE_PARTITION_NAME, s.SUBPARTITION_NAME, l.SEGMENT_NAME, l.INDEX_NAME, s.LOB_SUBPARTITION_NAME, s.LOB_INDSUBPART_NAME
 FROM selected_lobs l JOIN DBA_LOB_SUBPARTITIONS s
   ON NLSSORT(s.TABLE_OWNER, 'NLS_SORT=BINARY') = NLSSORT(l.OWNER, 'NLS_SORT=BINARY')
  AND NLSSORT(s.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(l.TABLE_NAME, 'NLS_SORT=BINARY')
  AND NLSSORT(s.COLUMN_NAME, 'NLS_SORT=BINARY') = NLSSORT(l.COLUMN_NAME, 'NLS_SORT=BINARY')
  AND NLSSORT(s.LOB_NAME, 'NLS_SORT=BINARY') = NLSSORT(l.SEGMENT_NAME, 'NLS_SORT=BINARY')
 LEFT JOIN selected_partitions p
   ON NLSSORT(p.OWNER, 'NLS_SORT=BINARY') = NLSSORT(l.OWNER, 'NLS_SORT=BINARY')
  AND NLSSORT(p.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(l.TABLE_NAME, 'NLS_SORT=BINARY')
  AND NLSSORT(p.COLUMN_NAME, 'NLS_SORT=BINARY') = NLSSORT(l.COLUMN_NAME, 'NLS_SORT=BINARY')
  AND NLSSORT(p.DATA_SEGMENT_NAME, 'NLS_SORT=BINARY') = NLSSORT(l.SEGMENT_NAME, 'NLS_SORT=BINARY')
  AND NLSSORT(p.DATA_MEMBER_NAME, 'NLS_SORT=BINARY') = NLSSORT(s.LOB_PARTITION_NAME, 'NLS_SORT=BINARY')
)
SELECT MAPPING_LEVEL AS MAPPING_LEVEL, OWNER AS OWNER, TABLE_NAME AS TABLE_NAME, COLUMN_NAME AS COLUMN_NAME,
       ` + resultFlag + `TABLE_PARTITION_NAME AS TABLE_PARTITION_NAME, TABLE_SUBPARTITION_NAME AS TABLE_SUBPARTITION_NAME,
       DATA_SEGMENT_NAME AS DATA_SEGMENT_NAME, INDEX_SEGMENT_NAME AS INDEX_SEGMENT_NAME,
       DATA_MEMBER_NAME AS DATA_MEMBER_NAME, INDEX_MEMBER_NAME AS INDEX_MEMBER_NAME`
	schema := []rowset.Column{
		{Name: "MAPPING_LEVEL", Kind: rowset.Text}, {Name: "OWNER", Kind: rowset.Text},
		{Name: "TABLE_NAME", Kind: rowset.Text}, {Name: "COLUMN_NAME", Kind: rowset.Text},
	}
	if major >= 10 {
		schema = append(schema, rowset.Column{Name: "PARTITIONED", Kind: rowset.Text})
	}
	schema = append(schema,
		rowset.Column{Name: "TABLE_PARTITION_NAME", Kind: rowset.Text},
		rowset.Column{Name: "TABLE_SUBPARTITION_NAME", Kind: rowset.Text}, rowset.Column{Name: "DATA_SEGMENT_NAME", Kind: rowset.Text},
		rowset.Column{Name: "INDEX_SEGMENT_NAME", Kind: rowset.Text}, rowset.Column{Name: "DATA_MEMBER_NAME", Kind: rowset.Text},
		rowset.Column{Name: "INDEX_MEMBER_NAME", Kind: rowset.Text},
	)
	provenance := Provenance{Source: "DBA_LOBS+DBA_LOB_PARTITIONS+DBA_LOB_SUBPARTITIONS", OracleMajor: major, Scope: "connected_container_exact_table_lob_dictionary"}
	if major >= 10 {
		provenance.OptionalColumns = append(provenance.OptionalColumns, "PARTITIONED")
	}
	if major >= 12 {
		query += ", TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID')) AS SOURCE_CON_ID"
		schema = append(schema, rowset.Column{Name: "SOURCE_CON_ID", Kind: rowset.Integer})
		provenance.OptionalColumns = append(provenance.OptionalColumns, "SOURCE_CON_ID")
	}
	query += " FROM ownership ORDER BY NLSSORT(COLUMN_NAME, 'NLS_SORT=BINARY'), MAPPING_LEVEL, " +
		"NLSSORT(TABLE_PARTITION_NAME, 'NLS_SORT=BINARY'), NLSSORT(TABLE_SUBPARTITION_NAME, 'NLS_SORT=BINARY')"
	return selection{sql: query, args: []any{options.Owner, options.Table}, schema: schema, provenance: provenance}, nil
}

// LOBOwnershipStatement selects scoped logical and physical LOB identities.
func LOBOwnershipStatement(options LOBOwnershipOptions) (string, []any, error) {
	plan, err := lobOwnershipPlan(options)
	return plan.sql, plan.args, err
}

// DecodeLOBOwnership validates a materialized selection without asserting transport completion.
func DecodeLOBOwnership(result session.Result, options LOBOwnershipOptions) (LOBOwnershipResult, error) {
	plan, err := lobOwnershipPlan(options)
	if err != nil {
		return LOBOwnershipResult{}, err
	}
	return decodeLOBOwnership(result, plan, options)
}

func decodeLOBOwnership(result session.Result, plan selection, options LOBOwnershipOptions) (LOBOwnershipResult, error) {
	index, err := columns(result, plan)
	if err != nil {
		return LOBOwnershipResult{}, err
	}
	rows := make([]LOBOwnership, len(result.Rows))
	for i, values := range result.Rows {
		row := LOBOwnership{
			Level: LOBOwnershipLevel(values[index["MAPPING_LEVEL"]].Text), Owner: values[index["OWNER"]],
			Table: values[index["TABLE_NAME"]], Column: values[index["COLUMN_NAME"]], Partitioned: optional(values, index, "PARTITIONED"),
			TablePartition: values[index["TABLE_PARTITION_NAME"]], TableSubpartition: values[index["TABLE_SUBPARTITION_NAME"]],
			DataSegment: values[index["DATA_SEGMENT_NAME"]], IndexSegment: values[index["INDEX_SEGMENT_NAME"]],
			DataMember: values[index["DATA_MEMBER_NAME"]], IndexMember: values[index["INDEX_MEMBER_NAME"]],
			SourceContainer: optional(values, index, "SOURCE_CON_ID"),
		}
		knownPartitioned := row.Partitioned == nil || row.Partitioned.Text == "YES"
		validFlag := knownPartitioned || row.Partitioned.Text == "NO"
		var validLevel bool
		switch row.Level {
		case LOBColumn:
			validLevel = row.TablePartition.Null && row.TableSubpartition.Null && row.DataMember.Null && row.IndexMember.Null
		case LOBPartition:
			validLevel = row.TablePartition.Text != "" && row.TableSubpartition.Null && knownPartitioned
		case LOBSubpartition:
			validLevel = row.TableSubpartition.Text != "" && knownPartitioned
		}
		if !validLevel || row.Owner.Text != options.Owner || row.Table.Text != options.Table || row.Column.Text == "" ||
			!validFlag ||
			(row.SourceContainer != nil && row.SourceContainer.Null) {
			return LOBOwnershipResult{}, &Error{plan.provenance.Source, ErrInvalidEvidence}
		}
		rows[i] = row
	}
	return LOBOwnershipResult{Provenance: plan.provenance, Rows: rows}, nil
}

// ReadLOBOwnership returns one complete scoped dictionary observation.
func ReadLOBOwnership(ctx context.Context, reader Reader, request LOBOwnershipRequest) (LOBOwnershipResult, error) {
	plan, err := lobOwnershipPlan(request.Options)
	if err != nil {
		return LOBOwnershipResult{}, err
	}
	result, err := query(ctx, reader, request.Reference, plan)
	if err != nil {
		return LOBOwnershipResult{}, err
	}
	facts, err := decodeLOBOwnership(result, plan, request.Options)
	if err != nil {
		return LOBOwnershipResult{}, err
	}
	if err := ctx.Err(); err != nil {
		return LOBOwnershipResult{}, &Error{plan.provenance.Source, err}
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// LOBOwnershipRows returns the caller's actual native cursor.
func LOBOwnershipRows(ctx context.Context, q rowset.Queryer, options LOBOwnershipOptions) (*sql.Rows, error) {
	plan, err := lobOwnershipPlan(options)
	if err != nil {
		return nil, err
	}
	return open(ctx, q, plan)
}

// LOBOwnershipJSON publishes one complete bounded dictionary observation.
func LOBOwnershipJSON(ctx context.Context, q rowset.Queryer, options LOBOwnershipOptions, limits rowset.Limits) (json.RawMessage, error) {
	plan, err := lobOwnershipPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, plan, limits, func(result session.Result) error {
		_, err := decodeLOBOwnership(result, plan, options)
		return err
	})
}
