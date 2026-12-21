// Package objects selects dictionary object inventories and exact table counts.
// Callers retain schema authorization, collection budgets and comparison policy.
package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-info/classification"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// InvalidObjectsRow preserves source values and SQL NULL without application policy.
type InvalidObjectsRow struct {
	Owner  session.Value
	Type   session.Value
	Name   session.Value
	Status session.Value
}

// InvalidObjectsOptions admits the independently reviewed source selection.
// New projections admit numeric majors 19, 21 and 23. Oracle 26ai uses its
// observed numeric version. Older compatibility selectors remain unchanged.
type InvalidObjectsOptions struct {
	OracleMajor int
	Owners      []string
}

// InvalidObjectsRequest supplies admitted options and a caller-owned SQL reference.
type InvalidObjectsRequest struct {
	Options   InvalidObjectsOptions
	Reference reference.Reference
}

// InvalidObjectsResult retains source order and duplicates. Pure Decode does not
// establish transport completion; successful owned Read/JSON does.
type InvalidObjectsResult struct {
	Provenance DatasetProvenance
	Rows       []InvalidObjectsRow
}

// InvalidObjectsStatement selects reviewed SQL with bound values, owning no connection.
func InvalidObjectsStatement(options InvalidObjectsOptions) (string, []any, error) {
	return InvalidObjectsStatementForRelease(options, "")
}

// InvalidObjectsStatementForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains InvalidObjectsStatement admission.
func InvalidObjectsStatementForRelease(options InvalidObjectsOptions, version string) (string, []any, error) {
	p, err := invalidObjectsDatasetPlanForRelease(options, version)
	return p.sql, p.args, err
}

func invalidObjectsDatasetPlan(options InvalidObjectsOptions) (datasetSelection, error) {
	return invalidObjectsDatasetPlanForRelease(options, "")
}

func invalidObjectsDatasetPlanForRelease(options InvalidObjectsOptions, version string) (datasetSelection, error) {
	if version == "" {
		if err := datasetMajor(options.OracleMajor); err != nil {
			return datasetSelection{}, err
		}
	} else if !oracleversion.MatchesFamily(version, options.OracleMajor, 9, 2) {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	return buildInvalidObjectsPlan(options)
}

// Call only after the raw or classified selector has admitted the release.
func buildInvalidObjectsPlan(options InvalidObjectsOptions) (datasetSelection, error) {
	if len(options.Owners) > 1000 {
		return datasetSelection{}, ErrInvalidRequest
	}
	for _, o := range options.Owners {
		if _, err := QuoteIdentifier(o); err != nil {
			return datasetSelection{}, ErrInvalidRequest
		}
	}
	args := make([]any, len(options.Owners))
	where := ""
	if len(options.Owners) > 0 {
		binds := make([]string, len(options.Owners))
		for i, o := range options.Owners {
			args[i] = o
			binds[i] = "NLSSORT(:" + strconv.Itoa(i+1) + ", 'NLS_SORT=BINARY')"
		}
		where = " WHERE NLSSORT(OWNER, 'NLS_SORT=BINARY') IN (" + strings.Join(binds, ",") + ")"
	}
	if where == "" {
		where = " WHERE STATUS='INVALID'"
	} else {
		where += " AND STATUS='INVALID'"
	}
	query := "SELECT OWNER AS OWNER, OBJECT_TYPE AS OBJECT_TYPE, OBJECT_NAME AS OBJECT_NAME, STATUS AS STATUS FROM DBA_OBJECTS" + where + " ORDER BY OWNER,OBJECT_TYPE,OBJECT_NAME"
	return datasetSelection{sql: query, args: args, schema: []rowset.Column{{Name: "OWNER", Kind: rowset.Text}, {Name: "OBJECT_TYPE", Kind: rowset.Text}, {Name: "OBJECT_NAME", Kind: rowset.Text}, {Name: "STATUS", Kind: rowset.Text}}, provenance: DatasetProvenance{Source: "DBA_OBJECTS", OracleMajor: options.OracleMajor, Scope: "dictionary_visible_invalid_objects_admitted_owners", Owners: append([]string(nil), options.Owners...)}}, nil
}

// DecodeInvalidObjects validates the entire shape and every row before returning facts.
func DecodeInvalidObjects(result session.Result, options InvalidObjectsOptions) (InvalidObjectsResult, error) {
	return DecodeInvalidObjectsForRelease(result, options, "")
}

// DecodeInvalidObjectsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains DecodeInvalidObjects admission.
func DecodeInvalidObjectsForRelease(result session.Result, options InvalidObjectsOptions, version string) (InvalidObjectsResult, error) {
	p, err := invalidObjectsDatasetPlanForRelease(options, version)
	if err != nil {
		return InvalidObjectsResult{}, err
	}
	return decodeDatasetInvalidObjects(result, p)
}

func decodeDatasetInvalidObjects(result session.Result, p datasetSelection) (InvalidObjectsResult, error) {
	index, err := datasetColumns(result, p)
	if err != nil {
		return InvalidObjectsResult{}, err
	}
	for _, r := range result.Rows {
		if len(p.provenance.Owners) > 0 {
			v := r[index["OWNER"]]
			if slices.Contains(p.excludedOwners, v.Text) {
				return InvalidObjectsResult{}, ErrInvalidEvidence
			}
			ok := false
			for _, o := range p.provenance.Owners {
				ok = ok || (!v.Null && v.Text == o)
			}
			if !ok {
				return InvalidObjectsResult{}, ErrInvalidEvidence
			}
		}
	}
	for _, r := range result.Rows {
		v := r[index["STATUS"]]
		if v.Null || v.Text != "INVALID" {
			return InvalidObjectsResult{}, ErrInvalidEvidence
		}
	}
	rows := make([]InvalidObjectsRow, len(result.Rows))
	for i, r := range result.Rows {
		rows[i] = InvalidObjectsRow{Owner: r[index["OWNER"]], Type: r[index["OBJECT_TYPE"]], Name: r[index["OBJECT_NAME"]], Status: r[index["STATUS"]]}
	}
	return InvalidObjectsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadInvalidObjects executes once through an admitted complete bounded reader.
// Query/terminal/close/cancellation/domain failures publish no successful prefix.
func ReadInvalidObjects(ctx context.Context, reader Reader, request InvalidObjectsRequest) (InvalidObjectsResult, error) {
	return ReadInvalidObjectsForRelease(ctx, reader, request, "")
}

// ReadInvalidObjectsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ReadInvalidObjects admission.
func ReadInvalidObjectsForRelease(ctx context.Context, reader Reader, request InvalidObjectsRequest, version string) (InvalidObjectsResult, error) {
	p, err := invalidObjectsDatasetPlanForRelease(request.Options, version)
	if err != nil {
		return InvalidObjectsResult{}, err
	}
	return readInvalidObjects(ctx, reader, request.Reference, p)
}

func readInvalidObjects(ctx context.Context, reader Reader, ref reference.Reference, p datasetSelection) (InvalidObjectsResult, error) {
	var err error
	if !validDatasetReader(reader) || ref.Validate() != nil {
		return InvalidObjectsResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return InvalidObjectsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: ref})
	if err = datasetReadError(ctx, p, err); err != nil {
		return InvalidObjectsResult{}, err
	}
	facts, err := decodeDatasetInvalidObjects(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return InvalidObjectsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// InvalidObjectsRows returns the actual caller-native cursor; its caller owns
// Next/Scan/Err/Close, affinity, cancellation and finite stream budgets.
func InvalidObjectsRows(ctx context.Context, q rowset.Queryer, options InvalidObjectsOptions) (*sql.Rows, error) {
	return InvalidObjectsRowsForRelease(ctx, q, options, "")
}

// InvalidObjectsRowsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains InvalidObjectsRows admission.
func InvalidObjectsRowsForRelease(ctx context.Context, q rowset.Queryer, options InvalidObjectsOptions, version string) (*sql.Rows, error) {
	p, err := invalidObjectsDatasetPlanForRelease(options, version)
	if err != nil {
		return nil, err
	}
	r, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return r, nil
}

// InvalidObjectsJSON consumes an independent complete cursor through shared rowset,
// validates domain facts and publishes nothing on any failure or budget overflow.
func InvalidObjectsJSON(ctx context.Context, q rowset.Queryer, options InvalidObjectsOptions, limits rowset.Limits) (json.RawMessage, error) {
	return InvalidObjectsJSONForRelease(ctx, q, options, limits, "")
}

// InvalidObjectsJSONForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains InvalidObjectsJSON admission.
func InvalidObjectsJSONForRelease(ctx context.Context, q rowset.Queryer, options InvalidObjectsOptions, limits rowset.Limits, version string) (json.RawMessage, error) {
	p, err := invalidObjectsDatasetPlanForRelease(options, version)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeDatasetInvalidObjects(r, p); return err })
}

// InvalidStatement reads invalid objects in the bound owner list. An empty list
// means all dictionary-visible owners; it does not infer application schemas.
func InvalidStatement(owners ...string) (string, []any) {
	filter, args := ownerFilter(owners)
	if filter == "" {
		filter = " WHERE STATUS='INVALID'"
	} else {
		filter += " AND STATUS='INVALID'"
	}
	return "SELECT OWNER, OBJECT_TYPE, OBJECT_NAME, STATUS FROM DBA_OBJECTS" + filter + " ORDER BY OWNER,OBJECT_TYPE,OBJECT_NAME", args
}

// ClassifiedInvalidObjectsOptions restricts the admitted selection before aggregation
// or sampling. Preserve the context with the observation for later replay.
type ClassifiedInvalidObjectsOptions struct {
	Context classification.Context
	Owners  []string
}

type ClassifiedInvalidObjectsRequest struct {
	Options   ClassifiedInvalidObjectsOptions
	Reference reference.Reference
}

func classifiedInvalidObjectsPlan(o ClassifiedInvalidObjectsOptions) (datasetSelection, error) {
	c, err := classifiedObjectSelection(o.Context)
	if err != nil {
		return datasetSelection{}, err
	}
	if len(o.Owners) == 0 {
		return datasetSelection{}, ErrInvalidRequest
	}
	p, err := buildInvalidObjectsPlan(InvalidObjectsOptions{OracleMajor: c.major, Owners: o.Owners})
	if err != nil {
		return datasetSelection{}, err
	}
	return c.narrowObjects(p, " ORDER BY ")
}

// ClassifiedInvalidObjectsStatement returns the narrowed SQL and bound values.
func ClassifiedInvalidObjectsStatement(o ClassifiedInvalidObjectsOptions) (string, []any, error) {
	p, err := classifiedInvalidObjectsPlan(o)
	return p.sql, p.args, err
}

// DecodeClassifiedInvalidObjects validates a supplied result without asserting completion.
func DecodeClassifiedInvalidObjects(r session.Result, o ClassifiedInvalidObjectsOptions) (InvalidObjectsResult, error) {
	p, err := classifiedInvalidObjectsPlan(o)
	if err != nil {
		return InvalidObjectsResult{}, err
	}
	return decodeDatasetInvalidObjects(r, p)
}

// ReadClassifiedInvalidObjects reads the selected scope on the caller's admitted reader.
func ReadClassifiedInvalidObjects(ctx context.Context, r Reader, req ClassifiedInvalidObjectsRequest) (InvalidObjectsResult, error) {
	p, err := classifiedInvalidObjectsPlan(req.Options)
	if err != nil {
		return InvalidObjectsResult{}, err
	}
	return readInvalidObjects(ctx, r, req.Reference, p)
}

// ClassifiedInvalidObjectsRows returns a native cursor; caller owns iteration, budgets, Err and Close.
func ClassifiedInvalidObjectsRows(ctx context.Context, q rowset.Queryer, o ClassifiedInvalidObjectsOptions) (*sql.Rows, error) {
	p, err := classifiedInvalidObjectsPlan(o)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// ClassifiedInvalidObjectsJSON uses a separate cursor and publishes only a complete result.
func ClassifiedInvalidObjectsJSON(ctx context.Context, q rowset.Queryer, o ClassifiedInvalidObjectsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := classifiedInvalidObjectsPlan(o)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeDatasetInvalidObjects(r, p); return err })
}
