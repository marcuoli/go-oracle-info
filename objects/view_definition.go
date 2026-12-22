package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ViewDefinitionRequest supplies the caller's query reference and budgets.
type ViewDefinitionRequest struct {
	Options   DefinitionOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// ViewDefinition carries the full LONG body and separately exposed view
// attributes. It is dictionary evidence, not an executable CREATE statement.
type ViewDefinition struct {
	Identity                                             DefinitionIdentity
	Text, TextLength, Charset                            session.Value
	EditioningView, ReadOnly, Bequeath, DefaultCollation session.Value
	ContainerData, ContainersDefault, ContainerMap       session.Value
}

// ViewDefinitionResult contains zero or one exact current-origin view.
type ViewDefinitionResult struct {
	Provenance DatasetProvenance
	Rows       []ViewDefinition
}

func viewDefinitionPlan(o DefinitionOptions) (datasetSelection, error) {
	p, err := definitionPlan(o, 2, "DBA_VIEWS+DBA_OBJECTS",
		"TEXT_LENGTH", "DATABASE_CHARSET", "EDITIONING_VIEW", "READ_ONLY", "BEQUEATH", "DEFAULT_COLLATION",
		"CONTAINER_DATA", "CONTAINERS_DEFAULT", "CONTAINER_MAP",
		"VIEW_TYPE_OWNER", "VIEW_TYPE", "SUPERVIEW_NAME", "TYPE_TEXT_LENGTH", "OID_TEXT_LENGTH", "TEXT")
	if err != nil {
		return datasetSelection{}, err
	}
	p.sql = "SELECT " + definitionColumns + `v.ORIGIN_CON_ID AS ORIGIN_CON_ID,
 TO_CHAR(v.TEXT_LENGTH, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS TEXT_LENGTH,
 SUBSTR(SYS_CONTEXT('USERENV', 'LANGUAGE'), INSTR(SYS_CONTEXT('USERENV', 'LANGUAGE'), '.', -1) + 1) AS DATABASE_CHARSET,
 v.EDITIONING_VIEW AS EDITIONING_VIEW, v.READ_ONLY AS READ_ONLY, v.BEQUEATH AS BEQUEATH,
 v.DEFAULT_COLLATION AS DEFAULT_COLLATION, v.CONTAINER_DATA AS CONTAINER_DATA,
 v.CONTAINERS_DEFAULT AS CONTAINERS_DEFAULT, v.CONTAINER_MAP AS CONTAINER_MAP,
 v.VIEW_TYPE_OWNER AS VIEW_TYPE_OWNER, v.VIEW_TYPE AS VIEW_TYPE, v.SUPERVIEW_NAME AS SUPERVIEW_NAME,
 TO_CHAR(v.TYPE_TEXT_LENGTH, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS TYPE_TEXT_LENGTH,
 TO_CHAR(v.OID_TEXT_LENGTH, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS OID_TEXT_LENGTH, v.TEXT AS TEXT
 FROM SYS.DBA_VIEWS v JOIN SYS.DBA_OBJECTS o
 ON NLSSORT(v.OWNER, 'NLS_SORT=BINARY') = NLSSORT(o.OWNER, 'NLS_SORT=BINARY')
 AND NLSSORT(v.VIEW_NAME, 'NLS_SORT=BINARY') = NLSSORT(o.OBJECT_NAME, 'NLS_SORT=BINARY')
 WHERE ` + definitionOwnerBind + " AND o.OBJECT_TYPE = 'VIEW'"
	return p, nil
}

// ViewDefinitionStatement selects the native LONG last, without a VARCHAR2
// conversion or a dictionary procedure. The reader must transport the full LONG.
func ViewDefinitionStatement(o DefinitionOptions) (string, []any, error) {
	p, err := viewDefinitionPlan(o)
	return p.sql, p.args, err
}

func decodeViewDefinition(result session.Result, p datasetSelection, o DefinitionOptions) ([]ViewDefinition, error) {
	i, err := datasetColumns(result, p, "TEXT_LENGTH", "TYPE_TEXT_LENGTH", "OID_TEXT_LENGTH")
	if err != nil {
		return nil, err
	}
	if len(result.Rows) == 0 {
		return []ViewDefinition{}, nil
	}
	if len(result.Rows) != 1 {
		return nil, ErrInvalidEvidence
	}
	row := result.Rows[0]
	id, err := decodeDefinitionIdentity(row, i, o, "VIEW")
	if err != nil {
		return nil, err
	}
	if !row[i["VIEW_TYPE_OWNER"]].Null || !row[i["VIEW_TYPE"]].Null || !row[i["SUPERVIEW_NAME"]].Null {
		return nil, ErrDefinitionKind
	}
	for _, name := range []string{"TYPE_TEXT_LENGTH", "OID_TEXT_LENGTH"} {
		v := row[i[name]]
		if !v.Null && v.Text != "0" {
			return nil, ErrDefinitionKind
		}
	}
	text, length, charset := row[i["TEXT"]], row[i["TEXT_LENGTH"]], row[i["DATABASE_CHARSET"]]
	// Compare the dictionary's stored length with the transport's byte count
	// where the database and Go text encodings coincide.
	if charset.Null || (charset.Text != "AL32UTF8" && charset.Text != "US7ASCII") ||
		(charset.Text == "US7ASCII" && strings.IndexFunc(text.Text, func(r rune) bool { return r > 127 }) >= 0) {
		return nil, ErrDefinitionEncoding
	}
	if text.Null {
		if !length.Null && length.Text != "0" {
			return nil, ErrInvalidEvidence
		}
	} else if length.Null || text.Text == "" || length.Text != strconv.Itoa(len(text.Text)) {
		return nil, ErrInvalidEvidence
	}
	return []ViewDefinition{{
		Identity: id, Text: text, TextLength: length, Charset: charset,
		EditioningView: row[i["EDITIONING_VIEW"]], ReadOnly: row[i["READ_ONLY"]],
		Bequeath: row[i["BEQUEATH"]], DefaultCollation: row[i["DEFAULT_COLLATION"]],
		ContainerData: row[i["CONTAINER_DATA"]], ContainersDefault: row[i["CONTAINERS_DEFAULT"]],
		ContainerMap: row[i["CONTAINER_MAP"]],
	}}, nil
}

// DecodeViewDefinition validates identity, origin and exact length without
// asserting that the cursor completed.
func DecodeViewDefinition(result session.Result, o DefinitionOptions) (ViewDefinitionResult, error) {
	p, err := viewDefinitionPlan(o)
	if err != nil {
		return ViewDefinitionResult{}, err
	}
	rows, err := decodeViewDefinition(result, p, o)
	if err != nil {
		return ViewDefinitionResult{}, err
	}
	return ViewDefinitionResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadViewDefinition returns no successful prefix on transport or validation failure.
func ReadViewDefinition(ctx context.Context, reader Reader, request ViewDefinitionRequest) (ViewDefinitionResult, error) {
	p, err := viewDefinitionPlan(request.Options)
	if err != nil {
		return ViewDefinitionResult{}, err
	}
	rows, err := readDefinitionRows(ctx, reader, request.Reference, request.Limits, p, func(r session.Result) ([]ViewDefinition, error) {
		return decodeViewDefinition(r, p, request.Options)
	})
	if err != nil {
		return ViewDefinitionResult{}, err
	}
	p.provenance.Complete = true
	return ViewDefinitionResult{Provenance: p.provenance, Rows: rows}, nil
}

// ViewDefinitionRows returns the actual native cursor. Callers own full
// LONG transport, length validation, terminal errors, and closure.
func ViewDefinitionRows(ctx context.Context, q rowset.Queryer, o DefinitionOptions) (*sql.Rows, error) {
	p, err := viewDefinitionPlan(o)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// ViewDefinitionJSON withholds the payload unless the full definition validates.
func ViewDefinitionJSON(ctx context.Context, q rowset.Queryer, o DefinitionOptions, budget rowset.Limits) (json.RawMessage, error) {
	p, err := viewDefinitionPlan(o)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, budget, func(r session.Result) error {
		_, err := decodeViewDefinition(r, p, o)
		return err
	})
}
