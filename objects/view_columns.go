package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ViewColumnsRequest selects ordered visible columns for one admitted view.
type ViewColumnsRequest struct {
	Options   DefinitionOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// ViewColumn retains the declared name and visible-column ordinal. A view body
// alone can omit these names when they were supplied in its declaration.
type ViewColumn struct {
	Identity                  DefinitionIdentity
	ColumnID, Name, Collation session.Value
}

// ViewColumnsResult retains the complete selected visible-column observation.
type ViewColumnsResult struct {
	Provenance DatasetProvenance
	Rows       []ViewColumn
}

func viewColumnsPlan(o DefinitionOptions) (datasetSelection, error) {
	p, err := definitionPlan(o, 2, "DBA_TAB_COLUMNS+DBA_VIEWS+DBA_OBJECTS", "COLUMN_ID", "COLUMN_NAME", "COLLATION", "VISIBLE_COLUMN_COUNT")
	if err != nil {
		return datasetSelection{}, err
	}
	p.provenance.Scope = "selected_view_visible_columns_current_edition_container"
	p.sql = "SELECT " + definitionColumns + `v.ORIGIN_CON_ID AS ORIGIN_CON_ID,
 TO_CHAR(c.COLUMN_ID, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS COLUMN_ID, c.COLUMN_NAME AS COLUMN_NAME,
 c.COLLATION AS COLLATION, TO_CHAR(COUNT(*) OVER (), 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS VISIBLE_COLUMN_COUNT
 FROM SYS.DBA_VIEWS v JOIN SYS.DBA_OBJECTS o
 ON NLSSORT(v.OWNER, 'NLS_SORT=BINARY') = NLSSORT(o.OWNER, 'NLS_SORT=BINARY')
 AND NLSSORT(v.VIEW_NAME, 'NLS_SORT=BINARY') = NLSSORT(o.OBJECT_NAME, 'NLS_SORT=BINARY')
 JOIN SYS.DBA_TAB_COLUMNS c
 ON NLSSORT(c.OWNER, 'NLS_SORT=BINARY') = NLSSORT(v.OWNER, 'NLS_SORT=BINARY')
 AND NLSSORT(c.TABLE_NAME, 'NLS_SORT=BINARY') = NLSSORT(v.VIEW_NAME, 'NLS_SORT=BINARY')
 WHERE ` + definitionOwnerBind + " AND o.OBJECT_TYPE = 'VIEW' AND c.COLUMN_ID IS NOT NULL ORDER BY c.COLUMN_ID"
	return p, nil
}

// ViewColumnsStatement selects exact visible columns in dictionary ordinal order.
func ViewColumnsStatement(o DefinitionOptions) (string, []any, error) {
	p, err := viewColumnsPlan(o)
	return p.sql, p.args, err
}

func decodeViewColumns(result session.Result, p datasetSelection, o DefinitionOptions) ([]ViewColumn, error) {
	i, err := datasetColumns(result, p, "COLUMN_ID", "VISIBLE_COLUMN_COUNT")
	if err != nil {
		return nil, err
	}
	rows := make([]ViewColumn, len(result.Rows))
	names := make(map[string]bool, len(rows))
	var previous uint64
	for n, row := range result.Rows {
		id, err := decodeDefinitionIdentity(row, i, o, "VIEW")
		if err != nil {
			return nil, err
		}
		column, name, count := row[i["COLUMN_ID"]], row[i["COLUMN_NAME"]], row[i["VISIBLE_COLUMN_COUNT"]]
		ordinal, err := strconv.ParseUint(column.Text, 10, 64)
		if err != nil || column.Null || ordinal <= previous || name.Null || name.Text == "" || names[name.Text] ||
			count.Null || count.Text != strconv.Itoa(len(rows)) || (n > 0 && rows[0].Identity != id) {
			return nil, ErrInvalidEvidence
		}
		names[name.Text], previous = true, ordinal
		rows[n] = ViewColumn{Identity: id, ColumnID: column, Name: name, Collation: row[i["COLLATION"]]}
	}
	return rows, nil
}

// DecodeViewColumns validates the ordered projection without asserting EOF.
func DecodeViewColumns(result session.Result, o DefinitionOptions) (ViewColumnsResult, error) {
	p, err := viewColumnsPlan(o)
	if err != nil {
		return ViewColumnsResult{}, err
	}
	rows, err := decodeViewColumns(result, p, o)
	if err != nil {
		return ViewColumnsResult{}, err
	}
	return ViewColumnsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadViewColumns publishes only a complete, bounded view column observation.
func ReadViewColumns(ctx context.Context, reader Reader, request ViewColumnsRequest) (ViewColumnsResult, error) {
	p, err := viewColumnsPlan(request.Options)
	if err != nil {
		return ViewColumnsResult{}, err
	}
	rows, err := readDefinitionRows(ctx, reader, request.Reference, request.Limits, p, func(r session.Result) ([]ViewColumn, error) {
		return decodeViewColumns(r, p, request.Options)
	})
	if err != nil {
		return ViewColumnsResult{}, err
	}
	p.provenance.Complete = true
	return ViewColumnsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ViewColumnsRows returns the actual native cursor for the caller to close.
func ViewColumnsRows(ctx context.Context, q rowset.Queryer, o DefinitionOptions) (*sql.Rows, error) {
	p, err := viewColumnsPlan(o)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// ViewColumnsJSON publishes a complete checked view column envelope.
func ViewColumnsJSON(ctx context.Context, q rowset.Queryer, o DefinitionOptions, budget rowset.Limits) (json.RawMessage, error) {
	p, err := viewColumnsPlan(o)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, budget, func(r session.Result) error {
		_, err := decodeViewColumns(r, p, o)
		return err
	})
}
