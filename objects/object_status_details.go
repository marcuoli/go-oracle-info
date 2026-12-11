package objects

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

const objectStatusDetailsSQL = "SELECT OWNER AS OWNER, OBJECT_TYPE AS OBJECT_TYPE, " +
	"OBJECT_NAME AS OBJECT_NAME, SUBOBJECT_NAME AS SUBOBJECT_NAME, STATUS AS STATUS, " +
	"TO_CHAR(CREATED,'YYYY-MM-DD\"T\"HH24:MI:SS') AS CREATED, " +
	"TO_CHAR(LAST_DDL_TIME,'YYYY-MM-DD\"T\"HH24:MI:SS') AS LAST_DDL_TIME FROM DBA_OBJECTS " +
	"WHERE NLSSORT(OWNER, 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY') " +
	"AND NLSSORT(STATUS, 'NLS_SORT=BINARY') IN (NLSSORT('INVALID', 'NLS_SORT=BINARY'), NLSSORT('N/A', 'NLS_SORT=BINARY')) " +
	"ORDER BY NLSSORT(OBJECT_TYPE, 'NLS_SORT=BINARY'), NLSSORT(OBJECT_NAME, 'NLS_SORT=BINARY'), " +
	"NLSSORT(SUBOBJECT_NAME, 'NLS_SORT=BINARY') NULLS FIRST, STATUS"

// ObjectStatusDetail retains one object or subobject with literal INVALID or N/A
// status. SubobjectName and the Oracle civil-date labels preserve SQL NULL.
type ObjectStatusDetail struct {
	Owner         session.Value
	ObjectType    session.Value
	ObjectName    session.Value
	SubobjectName session.Value
	Status        session.Value
	Created       session.Value
	LastDDLTime   session.Value
}

// ObjectStatusDetailsOptions supplies the observed numeric release and one
// exact owner in the connected dictionary.
type ObjectStatusDetailsOptions struct {
	OracleVersion string
	Owner         string
}

// ObjectStatusDetailsRequest supplies the admitted scope and caller reference.
type ObjectStatusDetailsRequest struct {
	Options   ObjectStatusDetailsOptions
	Reference reference.Reference
}

// ObjectStatusDetailsResult retains the selected rows, order, and provenance.
type ObjectStatusDetailsResult struct {
	Provenance DatasetProvenance
	Rows       []ObjectStatusDetail
}

func objectStatusDetailsPlan(options ObjectStatusDetailsOptions) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	if _, err := QuoteIdentifier(options.Owner); err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	return datasetSelection{
		sql: objectStatusDetailsSQL, args: []any{options.Owner},
		schema: []rowset.Column{
			{Name: "OWNER", Kind: rowset.Text},
			{Name: "OBJECT_TYPE", Kind: rowset.Text},
			{Name: "OBJECT_NAME", Kind: rowset.Text},
			{Name: "SUBOBJECT_NAME", Kind: rowset.Text},
			{Name: "STATUS", Kind: rowset.Text},
			{Name: "CREATED", Kind: rowset.Text},
			{Name: "LAST_DDL_TIME", Kind: rowset.Text},
		},
		provenance: DatasetProvenance{
			Source: "DBA_OBJECTS", OracleMajor: major, Owner: options.Owner,
			Scope: "connected_container_exact_owner_invalid_and_na_object_details",
		},
	}, nil
}

// ObjectStatusDetailsStatement selects the two exact statuses with a bound owner.
func ObjectStatusDetailsStatement(options ObjectStatusDetailsOptions) (string, []any, error) {
	p, err := objectStatusDetailsPlan(options)
	return p.sql, p.args, err
}

// DecodeObjectStatusDetails validates every row without asserting completion.
func DecodeObjectStatusDetails(result session.Result, options ObjectStatusDetailsOptions) (ObjectStatusDetailsResult, error) {
	p, err := objectStatusDetailsPlan(options)
	if err != nil {
		return ObjectStatusDetailsResult{}, err
	}
	rows, err := decodeObjectStatusDetails(result, p)
	if err != nil {
		return ObjectStatusDetailsResult{}, err
	}
	return ObjectStatusDetailsResult{Provenance: p.provenance, Rows: rows}, nil
}

func decodeObjectStatusDetails(result session.Result, p datasetSelection) ([]ObjectStatusDetail, error) {
	index, err := datasetColumns(result, p)
	if err != nil {
		return nil, err
	}
	rows := make([]ObjectStatusDetail, len(result.Rows))
	for i, row := range result.Rows {
		detail := ObjectStatusDetail{
			Owner: row[index["OWNER"]], ObjectType: row[index["OBJECT_TYPE"]], ObjectName: row[index["OBJECT_NAME"]],
			SubobjectName: row[index["SUBOBJECT_NAME"]], Status: row[index["STATUS"]],
			Created: row[index["CREATED"]], LastDDLTime: row[index["LAST_DDL_TIME"]],
		}
		if detail.Owner.Null || detail.Owner.Text != p.provenance.Owner ||
			!objectStatusDetailIdentifier(detail.ObjectType) || !objectStatusDetailIdentifier(detail.ObjectName) ||
			(!detail.SubobjectName.Null && !objectStatusDetailIdentifier(detail.SubobjectName)) ||
			detail.Status.Null || (detail.Status.Text != "INVALID" && detail.Status.Text != "N/A") {
			return nil, ErrInvalidEvidence
		}
		rows[i] = detail
	}
	return rows, nil
}

func objectStatusDetailIdentifier(value session.Value) bool {
	_, err := QuoteIdentifier(value.Text)
	return !value.Null && err == nil
}

// ReadObjectStatusDetails executes once through an admitted complete reader.
func ReadObjectStatusDetails(ctx context.Context, reader Reader, request ObjectStatusDetailsRequest) (ObjectStatusDetailsResult, error) {
	p, err := objectStatusDetailsPlan(request.Options)
	if err != nil {
		return ObjectStatusDetailsResult{}, err
	}
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
		return ObjectStatusDetailsResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return ObjectStatusDetailsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return ObjectStatusDetailsResult{}, err
	}
	rows, err := decodeObjectStatusDetails(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return ObjectStatusDetailsResult{}, err
	}
	p.provenance.Complete = true
	return ObjectStatusDetailsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ObjectStatusDetailsRows returns the caller's actual native cursor.
func ObjectStatusDetailsRows(ctx context.Context, q rowset.Queryer, options ObjectStatusDetailsOptions) (*sql.Rows, error) {
	p, err := objectStatusDetailsPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return rows, nil
}

// ObjectStatusDetailsJSON finalizes a separate bounded cursor before encoding.
func ObjectStatusDetailsJSON(ctx context.Context, q rowset.Queryer, options ObjectStatusDetailsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := objectStatusDetailsPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeObjectStatusDetails(result, p)
		return err
	})
}
