package objects

import (
	"context"
	"database/sql"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"slices"

	"github.com/marcuoli/go-oracle-info/classification"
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
	return decodeDatasetObjectStatusDetails(result, p)
}

func decodeDatasetObjectStatusDetails(result session.Result, p datasetSelection) (ObjectStatusDetailsResult, error) {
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
		if slices.Contains(p.excludedOwners, detail.Owner.Text) || detail.Owner.Null || detail.Owner.Text != p.provenance.Owner ||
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
	return readObjectStatusDetails(ctx, reader, request.Reference, p)
}

func readObjectStatusDetails(ctx context.Context, reader Reader, ref reference.Reference, p datasetSelection) (ObjectStatusDetailsResult, error) {
	var err error
	if !projection.ValidReader(reader) || ref.Validate() != nil {
		return ObjectStatusDetailsResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return ObjectStatusDetailsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: ref})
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
//
//oracleinfo:json ObjectStatusDetailsJSON validate readDatasetJSON p decodeObjectStatusDetails p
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

// ClassifiedObjectStatusDetailsOptions restricts the admitted selection before aggregation
// or sampling. Preserve the context with the observation for later replay.
type ClassifiedObjectStatusDetailsOptions struct {
	Context classification.Context
	Owner   string
}

type ClassifiedObjectStatusDetailsRequest struct {
	Options   ClassifiedObjectStatusDetailsOptions
	Reference reference.Reference
}

func classifiedObjectStatusDetailsPlan(o ClassifiedObjectStatusDetailsOptions) (datasetSelection, error) {
	c, err := classifiedObjectSelection(o.Context)
	if err != nil {
		return datasetSelection{}, err
	}
	p, err := objectStatusDetailsPlan(ObjectStatusDetailsOptions{OracleVersion: o.Context.OracleVersion, Owner: o.Owner})
	if err != nil {
		return datasetSelection{}, err
	}
	return c.narrowObjects(p, " ORDER BY ")
}

// ClassifiedObjectStatusDetailsStatement returns the narrowed SQL and bound values.
func ClassifiedObjectStatusDetailsStatement(o ClassifiedObjectStatusDetailsOptions) (string, []any, error) {
	p, err := classifiedObjectStatusDetailsPlan(o)
	return p.sql, p.args, err
}

// DecodeClassifiedObjectStatusDetails validates a supplied result without asserting completion.
func DecodeClassifiedObjectStatusDetails(r session.Result, o ClassifiedObjectStatusDetailsOptions) (ObjectStatusDetailsResult, error) {
	p, err := classifiedObjectStatusDetailsPlan(o)
	if err != nil {
		return ObjectStatusDetailsResult{}, err
	}
	return decodeDatasetObjectStatusDetails(r, p)
}

// ReadClassifiedObjectStatusDetails reads the selected scope on the caller's admitted reader.
func ReadClassifiedObjectStatusDetails(ctx context.Context, r Reader, req ClassifiedObjectStatusDetailsRequest) (ObjectStatusDetailsResult, error) {
	p, err := classifiedObjectStatusDetailsPlan(req.Options)
	if err != nil {
		return ObjectStatusDetailsResult{}, err
	}
	return readObjectStatusDetails(ctx, r, req.Reference, p)
}

// ClassifiedObjectStatusDetailsRows returns a native cursor; caller owns iteration, budgets, Err and Close.
//
//oracleinfo:json ClassifiedObjectStatusDetailsJSON validate readDatasetJSON p decodeDatasetObjectStatusDetails p
func ClassifiedObjectStatusDetailsRows(ctx context.Context, q rowset.Queryer, o ClassifiedObjectStatusDetailsOptions) (*sql.Rows, error) {
	p, err := classifiedObjectStatusDetailsPlan(o)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// ReadSelectedObjectStatusDetails applies both maintenance flags when available.
// On legacy releases the caller's exact owner list defines coverage.
// Check OracleMaintainedFilter before claiming dictionary classification.
func ReadSelectedObjectStatusDetails(ctx context.Context, r Reader, req ClassifiedObjectStatusDetailsRequest) (ObjectStatusDetailsResult, error) {
	o := req.Options
	plan, err := selectedOwners(o.Context, o.Owner)
	if err != nil {
		return ObjectStatusDetailsResult{}, err
	}
	if plan.userFlag && plan.objectFlag {
		return ReadClassifiedObjectStatusDetails(ctx, r, req)
	}
	return ReadObjectStatusDetails(ctx, r, ObjectStatusDetailsRequest{Options: ObjectStatusDetailsOptions{OracleVersion: o.Context.OracleVersion, Owner: o.Owner}, Reference: req.Reference})
}
