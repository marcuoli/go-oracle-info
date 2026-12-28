package objects

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"slices"
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-info/classification"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// InvalidObject adds source-local creation and last-DDL labels to invalid-object
// identity/status. It neither changes the published InvalidStatement nor treats
// these timezone-free civil labels as UTC instants.
type InvalidObject struct{ Owner, ObjectType, ObjectName, Status, Created, LastDDLTime session.Value }

// InvalidDetailsResult preserves complete selected order, duplicates and NULLs.
type InvalidDetailsResult struct {
	Provenance Provenance
	Rows       []InvalidObject
}

// InvalidDetailsRequest admits an exact owner list, release and execution reference.
// Empty Owners selects every dictionary-visible owner, not application schemas.
type InvalidDetailsRequest struct {
	OracleMajor int
	Owners      []string
	Reference   reference.Reference
}

// InvalidDetailsStatement extends the invalid-object responsibility with dates.
// Bound owners retain exact spelling; no internal-schema blacklist is inferred.
func InvalidDetailsStatement(selectionOptions InvalidDetailsOptions) (string, []any, error) {
	if selectionOptions.OracleMajor < 11 {
		return "", nil, ErrUnsupportedVersion
	}
	var filter string
	var args []any
	if len(selectionOptions.Owners) > 0 {
		binds := make([]string, len(selectionOptions.Owners))
		for i, owner := range selectionOptions.Owners {
			args = append(args, owner)
			binds[i] = "NLSSORT(:" + strconv.Itoa(i+1) + ", 'NLS_SORT=BINARY')"
		}
		// Caller collation must not broaden an exact quoted-owner selection.
		filter = " WHERE NLSSORT(OWNER, 'NLS_SORT=BINARY') IN (" + strings.Join(binds, ",") + ")"
	}
	if filter == "" {
		filter = " WHERE STATUS='INVALID'"
	} else {
		filter += " AND STATUS='INVALID'"
	}
	return `SELECT OWNER AS OWNER, OBJECT_TYPE AS OBJECT_TYPE, OBJECT_NAME AS OBJECT_NAME, STATUS AS STATUS, TO_CHAR(CREATED,'YYYY-MM-DD"T"HH24:MI:SS') AS CREATED, TO_CHAR(LAST_DDL_TIME,'YYYY-MM-DD"T"HH24:MI:SS') AS LAST_DDL_TIME FROM DBA_OBJECTS` + filter + " ORDER BY OWNER,OBJECT_TYPE,OBJECT_NAME", args, nil
}

func invalidDetailsSchema() []rowset.Column {
	return []rowset.Column{{Name: "OWNER", Kind: rowset.Text}, {Name: "OBJECT_TYPE", Kind: rowset.Text}, {Name: "OBJECT_NAME", Kind: rowset.Text}, {Name: "STATUS", Kind: rowset.Text}, {Name: "CREATED", Kind: rowset.Text}, {Name: "LAST_DDL_TIME", Kind: rowset.Text}}
}

func invalidDetailsProvenance(major int, owners []string) Provenance {
	return Provenance{Source: "DBA_OBJECTS", Scope: "current_container_invalid_objects", OracleMajor: major, Owners: append([]string(nil), owners...)}
}

// DecodeInvalidDetails validates every projected row before returning facts.
// It refuses out-of-selection owners/statuses rather than blessing wrong evidence.
func DecodeInvalidDetails(result session.Result, selectionOptions InvalidDetailsOptions) (InvalidDetailsResult, error) {
	if _, _, err := InvalidDetailsStatement(selectionOptions); err != nil {
		return InvalidDetailsResult{}, err
	}
	index, err := factColumns(result, invalidDetailsSchema())
	if err != nil {
		return InvalidDetailsResult{}, err
	}
	facts := make([]InvalidObject, 0, len(result.Rows))
	for _, row := range result.Rows {
		fact := InvalidObject{Owner: row[index["OWNER"]], ObjectType: row[index["OBJECT_TYPE"]], ObjectName: row[index["OBJECT_NAME"]], Status: row[index["STATUS"]], Created: row[index["CREATED"]], LastDDLTime: row[index["LAST_DDL_TIME"]]}
		if fact.Status.Null || fact.Status.Text != "INVALID" {
			return InvalidDetailsResult{}, ErrInvalidEvidence
		}
		if len(selectionOptions.Owners) > 0 {
			matched := false
			for _, owner := range selectionOptions.Owners {
				matched = matched || (!fact.Owner.Null && fact.Owner.Text == owner)
			}
			if !matched {
				return InvalidDetailsResult{}, ErrInvalidEvidence
			}
		}
		facts = append(facts, fact)
	}
	return InvalidDetailsResult{Provenance: invalidDetailsProvenance(selectionOptions.OracleMajor, selectionOptions.Owners), Rows: facts}, nil
}

// ReadInvalidDetails queries once and retains no failed/cancelled/malformed prefix.
func ReadInvalidDetails(ctx context.Context, reader Reader, request InvalidDetailsRequest) (InvalidDetailsResult, error) {
	if err := validateFactRequest(reader, request.Reference); err != nil {
		return InvalidDetailsResult{}, err
	}
	statement, args, err := InvalidDetailsStatement(InvalidDetailsOptions{OracleMajor: request.OracleMajor, Owners: request.Owners})
	if err != nil {
		return InvalidDetailsResult{}, err
	}
	if err = factReadError(ctx, nil); err != nil {
		return InvalidDetailsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Reference: request.Reference, Text: statement, Args: args})
	if err = factReadError(ctx, err); err != nil {
		return InvalidDetailsResult{}, err
	}
	facts, err := DecodeInvalidDetails(result, InvalidDetailsOptions{OracleMajor: request.OracleMajor, Owners: request.Owners})
	if err = factReadError(ctx, err); err != nil {
		return InvalidDetailsResult{}, err
	}
	return facts, nil
}

// InvalidDetailsRows returns the caller's actual native cursor with bound owners.
// Callers own iteration/Err/Close and their declared complete-read budgets.
//
//oracleinfo:json InvalidDetailsJSON opener encodeInvalidDetailsJSON
func InvalidDetailsRows(ctx context.Context, q rowset.Queryer, selectionOptions InvalidDetailsOptions) (*sql.Rows, error) {
	statement, args, err := InvalidDetailsStatement(selectionOptions)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, statement, args...)
}

func encodeInvalidDetailsJSON(ctx context.Context, open rowset.CursorOpener, selectionOptions InvalidDetailsOptions, limits rowset.Limits) (jsontext.Value, error) {
	payload, err := rowset.QueryEnvelopeJSON(ctx, open, invalidDetailsSchema(), limits, rowset.EnvelopeOptions{
		Provenance: invalidDetailsProvenance(selectionOptions.OracleMajor, selectionOptions.Owners),
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(result session.Result) error {
			_, err := DecodeInvalidDetails(result, selectionOptions)
			return err
		}),
	})
	return payload, projection.WrapEnvelopeError(err, func(stage string, cause error) error {
		if stage == "encode" {
			return &ReadError{cause: cause}
		}
		return cause
	})
}

// InvalidDetailsOptions carries the source selectors for the options-based fact APIs.
type InvalidDetailsOptions struct {
	OracleMajor int
	Owners      []string
}

// ClassifiedInvalidDetailsResult has the same timestamp rows as the raw
// reader with explicit filter and transport provenance for this selection.
type ClassifiedInvalidDetailsResult struct {
	Provenance DatasetProvenance
	Rows       []InvalidObject
}

func decodeDatasetInvalidDetails(result session.Result, p datasetSelection) (ClassifiedInvalidDetailsResult, error) {
	facts, err := DecodeInvalidDetails(result, InvalidDetailsOptions{OracleMajor: p.provenance.OracleMajor, Owners: p.provenance.Owners})
	if err != nil {
		return ClassifiedInvalidDetailsResult{}, err
	}
	for _, row := range facts.Rows {
		if slices.Contains(p.excludedOwners, row.Owner.Text) {
			return ClassifiedInvalidDetailsResult{}, ErrInvalidEvidence
		}
	}
	return ClassifiedInvalidDetailsResult{Provenance: p.provenance, Rows: facts.Rows}, nil
}

// ClassifiedInvalidDetailsOptions restricts the admitted selection before aggregation
// or sampling. Preserve the context with the observation for later replay.
type ClassifiedInvalidDetailsOptions struct {
	Context classification.Context
	Owners  []string
}

type ClassifiedInvalidDetailsRequest struct {
	Options   ClassifiedInvalidDetailsOptions
	Reference reference.Reference
}

func classifiedInvalidDetailsPlan(o ClassifiedInvalidDetailsOptions) (datasetSelection, error) {
	c, err := classifiedObjectSelection(o.Context)
	if err != nil {
		return datasetSelection{}, err
	}
	if len(o.Owners) == 0 {
		return datasetSelection{}, ErrInvalidRequest
	}
	if len(o.Owners) > 1000 {
		return datasetSelection{}, ErrInvalidRequest
	}
	for _, owner := range o.Owners {
		if _, err := QuoteIdentifier(owner); err != nil {
			return datasetSelection{}, ErrInvalidRequest
		}
	}
	sql, args, err := InvalidDetailsStatement(InvalidDetailsOptions{OracleMajor: c.major, Owners: o.Owners})
	p := datasetSelection{sql: sql, args: args, schema: invalidDetailsSchema(), provenance: DatasetProvenance{Source: "DBA_OBJECTS", Scope: "current_container_invalid_objects", OracleMajor: c.major, Owners: slices.Clone(o.Owners)}}
	if err != nil {
		return datasetSelection{}, err
	}
	return c.narrowObjects(p, " ORDER BY ")
}

// ClassifiedInvalidDetailsStatement returns the narrowed SQL and bound values.
func ClassifiedInvalidDetailsStatement(o ClassifiedInvalidDetailsOptions) (string, []any, error) {
	p, err := classifiedInvalidDetailsPlan(o)
	return p.sql, p.args, err
}

// DecodeClassifiedInvalidDetails validates a supplied result without asserting completion.
func DecodeClassifiedInvalidDetails(r session.Result, o ClassifiedInvalidDetailsOptions) (ClassifiedInvalidDetailsResult, error) {
	p, err := classifiedInvalidDetailsPlan(o)
	if err != nil {
		return ClassifiedInvalidDetailsResult{}, err
	}
	return decodeDatasetInvalidDetails(r, p)
}

// ReadClassifiedInvalidDetails reads the selected scope on the caller's admitted reader.
func ReadClassifiedInvalidDetails(ctx context.Context, r Reader, req ClassifiedInvalidDetailsRequest) (ClassifiedInvalidDetailsResult, error) {
	p, err := classifiedInvalidDetailsPlan(req.Options)
	if err != nil {
		return ClassifiedInvalidDetailsResult{}, err
	}
	if err = validateFactRequest(r, req.Reference); err != nil {
		return ClassifiedInvalidDetailsResult{}, err
	}
	if err = factReadError(ctx, nil); err != nil {
		return ClassifiedInvalidDetailsResult{}, err
	}
	result, err := r.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: req.Reference})
	if err = factReadError(ctx, err); err != nil {
		return ClassifiedInvalidDetailsResult{}, err
	}
	facts, err := decodeDatasetInvalidDetails(result, p)
	if err = factReadError(ctx, err); err != nil {
		return ClassifiedInvalidDetailsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ClassifiedInvalidDetailsRows returns a native cursor; caller owns iteration, budgets, Err and Close.
//
//oracleinfo:json ClassifiedInvalidDetailsJSON validate readDatasetJSON p decodeDatasetInvalidDetails p
func ClassifiedInvalidDetailsRows(ctx context.Context, q rowset.Queryer, o ClassifiedInvalidDetailsOptions) (*sql.Rows, error) {
	p, err := classifiedInvalidDetailsPlan(o)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// ReadSelectedInvalidDetails applies both maintenance flags when available.
// On legacy releases the caller's exact owner list defines coverage.
// Check OracleMaintainedFilter before claiming dictionary classification.
func ReadSelectedInvalidDetails(ctx context.Context, r Reader, req ClassifiedInvalidDetailsRequest) (ClassifiedInvalidDetailsResult, error) {
	o := req.Options
	plan, err := selectedOwners(o.Context, o.Owners...)
	if err != nil {
		return ClassifiedInvalidDetailsResult{}, err
	}
	if plan.userFlag && plan.objectFlag {
		return ReadClassifiedInvalidDetails(ctx, r, req)
	}
	raw, err := ReadInvalidDetails(ctx, r, InvalidDetailsRequest{OracleMajor: plan.major, Owners: o.Owners, Reference: req.Reference})
	if err != nil {
		return ClassifiedInvalidDetailsResult{}, err
	}
	p := raw.Provenance
	return ClassifiedInvalidDetailsResult{Rows: raw.Rows, Provenance: DatasetProvenance{Source: p.Source, Scope: p.Scope, Owners: p.Owners, OracleMajor: p.OracleMajor, Complete: true}}, nil
}
