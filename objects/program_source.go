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

// ProgramSourceOptions selects one dictionary object type. A package/type
// specification and its body are separate selections.
type ProgramSourceOptions struct {
	DefinitionOptions
	ObjectType string
}

// ProgramSourceRequest supplies the caller's query reference and row/byte budgets.
type ProgramSourceRequest struct {
	Options   ProgramSourceOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// ProgramSourceLine preserves dictionary line numbering, text and SQL NULL.
type ProgramSourceLine struct {
	Identity   DefinitionIdentity
	Line, Text session.Value
}

// ProgramSourceResult contains the ordered source of one selected unit.
// Wrapped source remains opaque text. Callers decide how to compare it.
type ProgramSourceResult struct {
	Provenance DatasetProvenance
	Rows       []ProgramSourceLine
}

func programSourcePlan(o ProgramSourceOptions) (datasetSelection, error) {
	switch o.ObjectType {
	case "PROCEDURE", "FUNCTION", "PACKAGE", "PACKAGE BODY", "TYPE", "TYPE BODY", "TRIGGER":
	default:
		return datasetSelection{}, ErrInvalidRequest
	}
	p, err := definitionPlan(o.DefinitionOptions, 1, "DBA_SOURCE+DBA_OBJECTS", "LINE", "SOURCE_LINE_COUNT", "TEXT_CODE_POINTS", "TEXT")
	if err != nil {
		return datasetSelection{}, err
	}
	p.args = append(p.args, o.ObjectType)
	p.sql = "SELECT " + definitionColumns + `s.ORIGIN_CON_ID AS ORIGIN_CON_ID,
 TO_CHAR(s.LINE, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS LINE,
 TO_CHAR(COUNT(*) OVER (), 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS SOURCE_LINE_COUNT,
 TO_CHAR(LENGTH4(s.TEXT), 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS TEXT_CODE_POINTS, s.TEXT AS TEXT
 FROM SYS.DBA_SOURCE s JOIN SYS.DBA_OBJECTS o
 ON NLSSORT(s.OWNER, 'NLS_SORT=BINARY') = NLSSORT(o.OWNER, 'NLS_SORT=BINARY')
 AND NLSSORT(s.NAME, 'NLS_SORT=BINARY') = NLSSORT(o.OBJECT_NAME, 'NLS_SORT=BINARY')
 AND s.TYPE = o.OBJECT_TYPE
 WHERE ` + definitionOwnerBind + " AND o.OBJECT_TYPE = :3 ORDER BY s.LINE"
	return p, nil
}

// ProgramSourceStatement selects exact ordered source with a server row count
// and UCS4 character lengths. It executes no stored code.
func ProgramSourceStatement(o ProgramSourceOptions) (string, []any, error) {
	p, err := programSourcePlan(o)
	return p.sql, p.args, err
}

func decodeProgramSource(result session.Result, p datasetSelection, o ProgramSourceOptions) ([]ProgramSourceLine, error) {
	i, err := datasetColumns(result, p, "LINE", "SOURCE_LINE_COUNT", "TEXT_CODE_POINTS")
	if err != nil {
		return nil, err
	}
	rows := make([]ProgramSourceLine, len(result.Rows))
	count := strconv.Itoa(len(rows))
	for n, row := range result.Rows {
		id, err := decodeDefinitionIdentity(row, i, o.DefinitionOptions, o.ObjectType)
		if err != nil {
			return nil, err
		}
		line, expected, length, text := row[i["LINE"]], row[i["SOURCE_LINE_COUNT"]], row[i["TEXT_CODE_POINTS"]], row[i["TEXT"]]
		if line.Null || line.Text != strconv.Itoa(n+1) || expected.Null || expected.Text != count ||
			(n > 0 && rows[0].Identity != id) || text.Null != length.Null ||
			(!text.Null && length.Text != strconv.Itoa(utf8.RuneCountInString(text.Text))) {
			return nil, ErrInvalidEvidence
		}
		rows[n] = ProgramSourceLine{Identity: id, Line: line, Text: text}
	}
	return rows, nil
}

// DecodeProgramSource checks the complete projection without asserting EOF.
func DecodeProgramSource(result session.Result, o ProgramSourceOptions) (ProgramSourceResult, error) {
	p, err := programSourcePlan(o)
	if err != nil {
		return ProgramSourceResult{}, err
	}
	rows, err := decodeProgramSource(result, p, o)
	if err != nil {
		return ProgramSourceResult{}, err
	}
	return ProgramSourceResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadProgramSource materializes only a complete bounded source observation.
func ReadProgramSource(ctx context.Context, reader Reader, request ProgramSourceRequest) (ProgramSourceResult, error) {
	p, err := programSourcePlan(request.Options)
	if err != nil {
		return ProgramSourceResult{}, err
	}
	rows, err := readDefinitionRows(ctx, reader, request.Reference, request.Limits, p, func(r session.Result) ([]ProgramSourceLine, error) {
		return decodeProgramSource(r, p, request.Options)
	})
	if err != nil {
		return ProgramSourceResult{}, err
	}
	p.provenance.Complete = true
	return ProgramSourceResult{Provenance: p.provenance, Rows: rows}, nil
}

// ProgramSourceRows returns the native cursor. The caller must validate and close it.
func ProgramSourceRows(ctx context.Context, q rowset.Queryer, o ProgramSourceOptions) (*sql.Rows, error) {
	p, err := programSourcePlan(o)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// ProgramSourceJSON consumes and validates the complete projection before encoding.
func ProgramSourceJSON(ctx context.Context, q rowset.Queryer, o ProgramSourceOptions, budget rowset.Limits) (json.RawMessage, error) {
	p, err := programSourcePlan(o)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, budget, func(r session.Result) error {
		_, err := decodeProgramSource(r, p, o)
		return err
	})
}
