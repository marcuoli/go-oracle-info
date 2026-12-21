package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"

	"github.com/marcuoli/go-oracle-info/classification"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ObjectTotalsRow preserves source values and SQL NULL without application policy.
type ObjectTotalsRow struct {
	Type    session.Value
	Total   session.Value
	Valid   session.Value
	Invalid session.Value
	Other   session.Value
}

// ObjectTotalsOptions admits the independently reviewed source selection.
// New projections admit numeric majors 19, 21 and 23. Oracle 26ai uses its
// observed numeric version. Older compatibility selectors remain unchanged.
type ObjectTotalsOptions struct {
	OracleMajor int
	Owner       string
}

// ObjectTotalsRequest supplies admitted options and a caller-owned SQL reference.
type ObjectTotalsRequest struct {
	Options   ObjectTotalsOptions
	Reference reference.Reference
}

// ObjectTotalsResult retains source order and duplicates. Pure Decode does not
// establish transport completion; successful owned Read/JSON does.
type ObjectTotalsResult struct {
	Provenance DatasetProvenance
	Rows       []ObjectTotalsRow
}

// ObjectTotalsStatement selects reviewed SQL with bound values, owning no connection.
func ObjectTotalsStatement(options ObjectTotalsOptions) (string, []any, error) {
	return ObjectTotalsStatementForRelease(options, "")
}

// ObjectTotalsStatementForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ObjectTotalsStatement admission.
func ObjectTotalsStatementForRelease(options ObjectTotalsOptions, version string) (string, []any, error) {
	p, err := objectTotalsDatasetPlanForRelease(options, version)
	return p.sql, p.args, err
}

func objectTotalsDatasetPlan(options ObjectTotalsOptions) (datasetSelection, error) {
	return objectTotalsDatasetPlanForRelease(options, "")
}

func objectTotalsDatasetPlanForRelease(options ObjectTotalsOptions, version string) (datasetSelection, error) {
	if version == "" {
		if err := datasetMajor(options.OracleMajor); err != nil {
			return datasetSelection{}, err
		}
	} else if !oracleversion.MatchesFamily(version, options.OracleMajor, 9, 2) {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	return buildObjectTotalsPlan(options)
}

// Call only after the raw or classified selector has admitted the release.
func buildObjectTotalsPlan(options ObjectTotalsOptions) (datasetSelection, error) {
	if _, err := QuoteIdentifier(options.Owner); err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	query := strings.Replace(TotalsSQL, "SELECT OBJECT_TYPE,", "SELECT OBJECT_TYPE AS OBJECT_TYPE,", 1)
	query = strings.NewReplacer("OWNER=:1", "NLSSORT(OWNER, 'NLS_SORT=BINARY')=NLSSORT(:1, 'NLS_SORT=BINARY')").Replace(query)
	return datasetSelection{sql: query, args: []any{options.Owner}, schema: []rowset.Column{{Name: "OBJECT_TYPE", Kind: rowset.Text}, {Name: "TOTAL", Kind: rowset.Text}, {Name: "VALID_COUNT", Kind: rowset.Text}, {Name: "INVALID_COUNT", Kind: rowset.Text}, {Name: "OTHER_COUNT", Kind: rowset.Text}}, provenance: DatasetProvenance{Source: "DBA_OBJECTS", OracleMajor: options.OracleMajor, Scope: "current_container_exact_owner_status_totals", Owner: options.Owner}}, nil
}

// DecodeObjectTotals validates the entire shape and every row before returning facts.
func DecodeObjectTotals(result session.Result, options ObjectTotalsOptions) (ObjectTotalsResult, error) {
	return DecodeObjectTotalsForRelease(result, options, "")
}

// DecodeObjectTotalsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains DecodeObjectTotals admission.
func DecodeObjectTotalsForRelease(result session.Result, options ObjectTotalsOptions, version string) (ObjectTotalsResult, error) {
	p, err := objectTotalsDatasetPlanForRelease(options, version)
	if err != nil {
		return ObjectTotalsResult{}, err
	}
	return decodeDatasetObjectTotals(result, p)
}

func decodeDatasetObjectTotals(result session.Result, p datasetSelection) (ObjectTotalsResult, error) {
	index, err := datasetColumns(result, p, "TOTAL", "VALID_COUNT", "INVALID_COUNT", "OTHER_COUNT")
	if err != nil {
		return ObjectTotalsResult{}, err
	}
	if len(result.Rows) > 0 && slices.Contains(p.excludedOwners, p.provenance.Owner) {
		return ObjectTotalsResult{}, ErrInvalidEvidence
	}
	rows := make([]ObjectTotalsRow, len(result.Rows))
	for i, r := range result.Rows {
		rows[i] = ObjectTotalsRow{Type: r[index["OBJECT_TYPE"]], Total: r[index["TOTAL"]], Valid: r[index["VALID_COUNT"]], Invalid: r[index["INVALID_COUNT"]], Other: r[index["OTHER_COUNT"]]}
	}
	return ObjectTotalsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadObjectTotals executes once through an admitted complete bounded reader.
// Query/terminal/close/cancellation/domain failures publish no successful prefix.
func ReadObjectTotals(ctx context.Context, reader Reader, request ObjectTotalsRequest) (ObjectTotalsResult, error) {
	return ReadObjectTotalsForRelease(ctx, reader, request, "")
}

// ReadObjectTotalsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ReadObjectTotals admission.
func ReadObjectTotalsForRelease(ctx context.Context, reader Reader, request ObjectTotalsRequest, version string) (ObjectTotalsResult, error) {
	p, err := objectTotalsDatasetPlanForRelease(request.Options, version)
	if err != nil {
		return ObjectTotalsResult{}, err
	}
	return readObjectTotals(ctx, reader, request.Reference, p)
}

func readObjectTotals(ctx context.Context, reader Reader, ref reference.Reference, p datasetSelection) (ObjectTotalsResult, error) {
	var err error
	if !validDatasetReader(reader) || ref.Validate() != nil {
		return ObjectTotalsResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return ObjectTotalsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: ref})
	if err = datasetReadError(ctx, p, err); err != nil {
		return ObjectTotalsResult{}, err
	}
	facts, err := decodeDatasetObjectTotals(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return ObjectTotalsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ObjectTotalsRows returns the actual caller-native cursor; its caller owns
// Next/Scan/Err/Close, affinity, cancellation and finite stream budgets.
func ObjectTotalsRows(ctx context.Context, q rowset.Queryer, options ObjectTotalsOptions) (*sql.Rows, error) {
	return ObjectTotalsRowsForRelease(ctx, q, options, "")
}

// ObjectTotalsRowsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ObjectTotalsRows admission.
func ObjectTotalsRowsForRelease(ctx context.Context, q rowset.Queryer, options ObjectTotalsOptions, version string) (*sql.Rows, error) {
	p, err := objectTotalsDatasetPlanForRelease(options, version)
	if err != nil {
		return nil, err
	}
	r, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return r, nil
}

// ObjectTotalsJSON consumes an independent complete cursor through shared rowset,
// validates domain facts and publishes nothing on any failure or budget overflow.
func ObjectTotalsJSON(ctx context.Context, q rowset.Queryer, options ObjectTotalsOptions, limits rowset.Limits) (json.RawMessage, error) {
	return ObjectTotalsJSONForRelease(ctx, q, options, limits, "")
}

// ObjectTotalsJSONForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ObjectTotalsJSON admission.
func ObjectTotalsJSONForRelease(ctx context.Context, q rowset.Queryer, options ObjectTotalsOptions, limits rowset.Limits, version string) (json.RawMessage, error) {
	p, err := objectTotalsDatasetPlanForRelease(options, version)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeDatasetObjectTotals(r, p); return err })
}

// TotalsSQL counts each object status class for the bound owner (:1).
const TotalsSQL = `SELECT OBJECT_TYPE, TO_CHAR(COUNT(*), 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS TOTAL, TO_CHAR(SUM(CASE WHEN STATUS='VALID' THEN 1 ELSE 0 END), 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS VALID_COUNT, TO_CHAR(SUM(CASE WHEN STATUS='INVALID' THEN 1 ELSE 0 END), 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS INVALID_COUNT, TO_CHAR(SUM(CASE WHEN STATUS NOT IN ('VALID','INVALID') OR STATUS IS NULL THEN 1 ELSE 0 END), 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS OTHER_COUNT FROM DBA_OBJECTS WHERE OWNER=:1 GROUP BY OBJECT_TYPE ORDER BY OBJECT_TYPE`

// ClassifiedObjectTotalsOptions restricts the admitted selection before aggregation
// or sampling. Preserve the context with the observation for later replay.
type ClassifiedObjectTotalsOptions struct {
	Context classification.Context
	Owner   string
}

type ClassifiedObjectTotalsRequest struct {
	Options   ClassifiedObjectTotalsOptions
	Reference reference.Reference
}

func classifiedObjectTotalsPlan(o ClassifiedObjectTotalsOptions) (datasetSelection, error) {
	c, err := classifiedObjectSelection(o.Context)
	if err != nil {
		return datasetSelection{}, err
	}
	p, err := buildObjectTotalsPlan(ObjectTotalsOptions{OracleMajor: c.major, Owner: o.Owner})
	if err != nil {
		return datasetSelection{}, err
	}
	return c.narrowObjects(p, " GROUP BY ")
}

// ClassifiedObjectTotalsStatement returns the narrowed SQL and bound values.
func ClassifiedObjectTotalsStatement(o ClassifiedObjectTotalsOptions) (string, []any, error) {
	p, err := classifiedObjectTotalsPlan(o)
	return p.sql, p.args, err
}

// DecodeClassifiedObjectTotals validates a supplied result without asserting completion.
func DecodeClassifiedObjectTotals(r session.Result, o ClassifiedObjectTotalsOptions) (ObjectTotalsResult, error) {
	p, err := classifiedObjectTotalsPlan(o)
	if err != nil {
		return ObjectTotalsResult{}, err
	}
	return decodeDatasetObjectTotals(r, p)
}

// ReadClassifiedObjectTotals reads the selected scope on the caller's admitted reader.
func ReadClassifiedObjectTotals(ctx context.Context, r Reader, req ClassifiedObjectTotalsRequest) (ObjectTotalsResult, error) {
	p, err := classifiedObjectTotalsPlan(req.Options)
	if err != nil {
		return ObjectTotalsResult{}, err
	}
	return readObjectTotals(ctx, r, req.Reference, p)
}

// ClassifiedObjectTotalsRows returns a native cursor; caller owns iteration, budgets, Err and Close.
func ClassifiedObjectTotalsRows(ctx context.Context, q rowset.Queryer, o ClassifiedObjectTotalsOptions) (*sql.Rows, error) {
	p, err := classifiedObjectTotalsPlan(o)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// ClassifiedObjectTotalsJSON uses a separate cursor and publishes only a complete result.
func ClassifiedObjectTotalsJSON(ctx context.Context, q rowset.Queryer, o ClassifiedObjectTotalsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := classifiedObjectTotalsPlan(o)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeDatasetObjectTotals(r, p); return err })
}
