package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"strconv"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

const (
	standardCharacterBytes = 4000
	standardRawBytes       = 2000
)

// ColumnLengthsOptions selects one exact dictionary owner and, optionally, one
// exact table. AboveStandardOnly retains built-in VARCHAR2, NVARCHAR2 and RAW
// declarations with byte capacity above their respective STANDARD limits.
type ColumnLengthsOptions struct {
	OracleVersion     string
	Owner, Table      string
	AboveStandardOnly bool
}

// ColumnLengthsRequest supplies caller admission, a reference and read bounds.
type ColumnLengthsRequest struct {
	Options   ColumnLengthsOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// ColumnLength preserves Oracle's declaration metadata. DataLength is in bytes.
// DataTypeOwner, CharLength and CharUsed contain the raw dictionary values.
// SourceContainerID is unprojected on pre-multitenant releases.
type ColumnLength struct {
	Owner, TableName, ColumnName, DataType, DataTypeOwner session.Value
	DataLength, CharLength, CharUsed                      session.Value
	SourceContainerID                                     *session.Value
}

// ColumnLengthsResult retains declarations visible in the connected dictionary.
type ColumnLengthsResult struct {
	Provenance DatasetProvenance
	Rows       []ColumnLength
}

func columnLengthsPlan(options ColumnLengthsOptions) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	if _, err := QuoteIdentifier(options.Owner); err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	p := datasetSelection{
		sql:  "SELECT c.OWNER AS OWNER, c.TABLE_NAME AS TABLE_NAME, c.COLUMN_NAME AS COLUMN_NAME, c.DATA_TYPE AS DATA_TYPE, c.DATA_TYPE_OWNER AS DATA_TYPE_OWNER, c.DATA_LENGTH AS DATA_LENGTH, c.CHAR_LENGTH AS CHAR_LENGTH, c.CHAR_USED AS CHAR_USED",
		args: []any{options.Owner},
		schema: []rowset.Column{
			{Name: "OWNER", Kind: rowset.Text}, {Name: "TABLE_NAME", Kind: rowset.Text},
			{Name: "COLUMN_NAME", Kind: rowset.Text}, {Name: "DATA_TYPE", Kind: rowset.Text},
			{Name: "DATA_TYPE_OWNER", Kind: rowset.Text}, {Name: "DATA_LENGTH", Kind: rowset.Integer},
			{Name: "CHAR_LENGTH", Kind: rowset.Integer}, {Name: "CHAR_USED", Kind: rowset.Text},
		},
		provenance: DatasetProvenance{
			Source: "DBA_TAB_COLUMNS/DBA_TABLES", OracleMajor: major, Owner: options.Owner, Table: options.Table,
			Scope: "connected_dictionary_table_column_lengths",
		},
	}
	if major >= 12 {
		p.sql += ", TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID')) AS SOURCE_CON_ID"
		p.schema = append(p.schema, rowset.Column{Name: "SOURCE_CON_ID", Kind: rowset.Integer})
	}
	// DBA_TAB_COLUMNS also describes views and clusters. Match a visible
	// DBA_TABLES row so an owner-level result contains table columns only.
	p.sql += " FROM SYS.DBA_TAB_COLUMNS c WHERE NLSSORT(c.OWNER, 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY')" +
		" AND EXISTS (SELECT 1 FROM SYS.DBA_TABLES t WHERE NLSSORT(t.OWNER, 'NLS_SORT=BINARY') = NLSSORT(c.OWNER, 'NLS_SORT=BINARY')" +
		" AND NLSSORT(t.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(c.TABLE_NAME, 'NLS_SORT=BINARY'))"
	if options.Table != "" {
		if _, err := QuoteIdentifier(options.Table); err != nil {
			return datasetSelection{}, ErrInvalidRequest
		}
		p.sql += " AND NLSSORT(c.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(:2, 'NLS_SORT=BINARY')"
		p.args = append(p.args, options.Table)
	}
	if options.AboveStandardOnly {
		p.provenance.Scope = "connected_dictionary_table_columns_above_standard"
		p.sql += fmt.Sprintf(" AND c.DATA_TYPE_OWNER IS NULL AND ((c.DATA_TYPE IN ('VARCHAR2', 'NVARCHAR2') AND c.DATA_LENGTH > %d) OR (c.DATA_TYPE = 'RAW' AND c.DATA_LENGTH > %d))", standardCharacterBytes, standardRawBytes)
	}
	p.sql += " ORDER BY NLSSORT(c.TABLE_NAME, 'NLS_SORT=BINARY'), NLSSORT(c.COLUMN_NAME, 'NLS_SORT=BINARY')"
	return p, nil
}

// ColumnLengthsStatement returns the admitted read-only projection and binds.
func ColumnLengthsStatement(options ColumnLengthsOptions) (string, []any, error) {
	p, err := columnLengthsPlan(options)
	return p.sql, p.args, err
}

// DecodeColumnLengths validates the entire result without asserting completion.
func DecodeColumnLengths(result session.Result, options ColumnLengthsOptions) (ColumnLengthsResult, error) {
	p, err := columnLengthsPlan(options)
	if err != nil {
		return ColumnLengthsResult{}, err
	}
	return decodeColumnLengths(result, p, options.AboveStandardOnly)
}

func decodeColumnLengths(result session.Result, p datasetSelection, aboveStandardOnly bool) (ColumnLengthsResult, error) {
	index, err := datasetColumns(result, p, "DATA_LENGTH", "CHAR_LENGTH")
	if err != nil {
		return ColumnLengthsResult{}, err
	}
	rows := make([]ColumnLength, len(result.Rows))
	for i, row := range result.Rows {
		item := ColumnLength{
			Owner: row[index["OWNER"]], TableName: row[index["TABLE_NAME"]], ColumnName: row[index["COLUMN_NAME"]],
			DataType: row[index["DATA_TYPE"]], DataTypeOwner: row[index["DATA_TYPE_OWNER"]],
			DataLength: row[index["DATA_LENGTH"]], CharLength: row[index["CHAR_LENGTH"]], CharUsed: row[index["CHAR_USED"]],
		}
		if item.Owner.Null || item.Owner.Text != p.provenance.Owner ||
			!objectStatusDetailIdentifier(item.TableName) || !objectStatusDetailIdentifier(item.ColumnName) ||
			(p.provenance.Table != "" && item.TableName.Text != p.provenance.Table) ||
			item.DataType.Text == "" || item.DataLength.Null {
			return ColumnLengthsResult{}, ErrInvalidEvidence
		}
		if aboveStandardOnly && !columnLengthAboveStandard(item) {
			return ColumnLengthsResult{}, ErrInvalidEvidence
		}
		if pos, ok := index["SOURCE_CON_ID"]; ok {
			value := row[pos]
			if _, err := strconv.ParseUint(value.Text, 10, 64); value.Null || err != nil {
				return ColumnLengthsResult{}, ErrInvalidEvidence
			}
			item.SourceContainerID = &value
		}
		rows[i] = item
	}
	return ColumnLengthsResult{Provenance: p.provenance, Rows: rows}, nil
}

func columnLengthAboveStandard(item ColumnLength) bool {
	length, err := strconv.ParseUint(item.DataLength.Text, 10, 64)
	if err != nil || !item.DataTypeOwner.Null {
		return false
	}
	switch item.DataType.Text {
	case "VARCHAR2", "NVARCHAR2":
		return length > standardCharacterBytes
	case "RAW":
		return length > standardRawBytes
	}
	return false
}

// ReadColumnLengths reads the scoped declarations through an admitted reader.
func ReadColumnLengths(ctx context.Context, reader Reader, request ColumnLengthsRequest) (ColumnLengthsResult, error) {
	p, err := columnLengthsPlan(request.Options)
	if err != nil {
		return ColumnLengthsResult{}, err
	}
	if err := validateFactRequest(reader, request.Reference); err != nil {
		return ColumnLengthsResult{}, err
	}
	limits, err := rowset.Resolve(request.Limits)
	if err != nil {
		return ColumnLengthsResult{}, err
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return ColumnLengthsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return ColumnLengthsResult{}, err
	}
	if !projection.FitsBufferedLimits(result, limits) {
		return ColumnLengthsResult{}, datasetReadError(ctx, p, rowset.ErrCapacity)
	}
	facts, decodeErr := decodeColumnLengths(result, p, request.Options.AboveStandardOnly)
	if err = datasetReadError(ctx, p, decodeErr); err != nil {
		return ColumnLengthsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ColumnLengthsRows returns the actual caller-owned native cursor.
func ColumnLengthsRows(ctx context.Context, q rowset.Queryer, options ColumnLengthsOptions) (*sql.Rows, error) {
	p, err := columnLengthsPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return rows, nil
}

// ColumnLengthsJSON independently collects and validates a complete bounded result.
func ColumnLengthsJSON(ctx context.Context, q rowset.Queryer, options ColumnLengthsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := columnLengthsPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeColumnLengths(result, p, options.AboveStandardOnly)
		return err
	})
}
