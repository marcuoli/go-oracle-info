package objects

import (
	"context"
	"database/sql"
	"encoding/json"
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
func InvalidDetailsStatement(major int, owners ...string) (string, []any, error) {
	if major < 11 {
		return "", nil, ErrUnsupportedVersion
	}
	var filter string
	var args []any
	if len(owners) > 0 {
		binds := make([]string, len(owners))
		for i, owner := range owners {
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
func DecodeInvalidDetails(result session.Result, major int, owners ...string) (InvalidDetailsResult, error) {
	if _, _, err := InvalidDetailsStatement(major, owners...); err != nil {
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
		if len(owners) > 0 {
			matched := false
			for _, owner := range owners {
				matched = matched || (!fact.Owner.Null && fact.Owner.Text == owner)
			}
			if !matched {
				return InvalidDetailsResult{}, ErrInvalidEvidence
			}
		}
		facts = append(facts, fact)
	}
	return InvalidDetailsResult{Provenance: invalidDetailsProvenance(major, owners), Rows: facts}, nil
}

// ReadInvalidDetails queries once and retains no failed/cancelled/malformed prefix.
func ReadInvalidDetails(ctx context.Context, reader Reader, request InvalidDetailsRequest) (InvalidDetailsResult, error) {
	if err := validateFactRequest(reader, request.Reference); err != nil {
		return InvalidDetailsResult{}, err
	}
	statement, args, err := InvalidDetailsStatement(request.OracleMajor, request.Owners...)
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
	facts, err := DecodeInvalidDetails(result, request.OracleMajor, request.Owners...)
	if err = factReadError(ctx, err); err != nil {
		return InvalidDetailsResult{}, err
	}
	return facts, nil
}

// InvalidDetailsRows returns the caller's actual native cursor with bound owners.
// Callers own iteration/Err/Close and their declared complete-read budgets.
func InvalidDetailsRows(ctx context.Context, q rowset.Queryer, major int, owners ...string) (*sql.Rows, error) {
	statement, args, err := InvalidDetailsStatement(major, owners...)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, statement, args...)
}

// InvalidDetailsJSON independently finalizes its cursor before publishing bounded
// JSON. Native numeric/date meaning is not inferred from object-name strings.
func InvalidDetailsJSON(ctx context.Context, q rowset.Queryer, major int, owners []string, limits rowset.Limits) (json.RawMessage, error) {
	payload, err := rowset.QueryEnvelopeJSON(ctx, func(ctx context.Context) (rowset.Cursor, error) {
		return InvalidDetailsRows(ctx, q, major, owners...)
	}, invalidDetailsSchema(), limits, rowset.EnvelopeOptions{
		Provenance: invalidDetailsProvenance(major, owners),
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(result session.Result) error {
			_, err := DecodeInvalidDetails(result, major, owners...)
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

// InvalidDetailsStatementWithOptions selects the same source as InvalidDetailsStatement using one options value.
func InvalidDetailsStatementWithOptions(options InvalidDetailsOptions) (string, []any, error) {
	return InvalidDetailsStatement(options.OracleMajor, options.Owners...)
}

// DecodeInvalidDetailsWithOptions selects the same source as DecodeInvalidDetails using one options value.
func DecodeInvalidDetailsWithOptions(result session.Result, options InvalidDetailsOptions) (InvalidDetailsResult, error) {
	return DecodeInvalidDetails(result, options.OracleMajor, options.Owners...)
}

// InvalidDetailsRowsWithOptions selects the same source as InvalidDetailsRows using one options value.
func InvalidDetailsRowsWithOptions(ctx context.Context, q rowset.Queryer, options InvalidDetailsOptions) (*sql.Rows, error) {
	return InvalidDetailsRows(ctx, q, options.OracleMajor, options.Owners...)
}

// InvalidDetailsJSONWithOptions selects the same source as InvalidDetailsJSON using one options value.
func InvalidDetailsJSONWithOptions(ctx context.Context, q rowset.Queryer, options InvalidDetailsOptions, limits rowset.Limits) (json.RawMessage, error) {
	return InvalidDetailsJSON(ctx, q, options.OracleMajor, options.Owners, limits)
}

// ClassifiedInvalidDetailsResult has the same timestamp rows as the raw
// reader with explicit filter and transport provenance for this selection.
type ClassifiedInvalidDetailsResult struct {
	Provenance DatasetProvenance
	Rows       []InvalidObject
}

func decodeDatasetInvalidDetails(result session.Result, p datasetSelection) (ClassifiedInvalidDetailsResult, error) {
	facts, err := DecodeInvalidDetails(result, p.provenance.OracleMajor, p.provenance.Owners...)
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
	sql, args, err := InvalidDetailsStatement(c.major, o.Owners...)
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
func ClassifiedInvalidDetailsRows(ctx context.Context, q rowset.Queryer, o ClassifiedInvalidDetailsOptions) (*sql.Rows, error) {
	p, err := classifiedInvalidDetailsPlan(o)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// ClassifiedInvalidDetailsJSON uses a separate cursor and publishes only a complete result.
func ClassifiedInvalidDetailsJSON(ctx context.Context, q rowset.Queryer, o ClassifiedInvalidDetailsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := classifiedInvalidDetailsPlan(o)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeDatasetInvalidDetails(r, p); return err })
}
