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

// ObjectInventoryRow preserves source values and SQL NULL without application policy.
type ObjectInventoryRow struct {
	Owner  session.Value
	Type   session.Value
	Status session.Value
	Count  session.Value
}

// ObjectInventoryOptions admits the independently reviewed source selection.
// New projections admit numeric majors 19, 21 and 23. Oracle 26ai uses its
// observed numeric version. Older compatibility selectors remain unchanged.
type ObjectInventoryOptions struct {
	OracleMajor int
	Owners      []string
}

// ObjectInventoryRequest supplies admitted options and a caller-owned SQL reference.
type ObjectInventoryRequest struct {
	Options   ObjectInventoryOptions
	Reference reference.Reference
}

// ObjectInventoryResult retains source order and duplicates. Pure Decode does not
// establish transport completion; successful owned Read/JSON does.
type ObjectInventoryResult struct {
	Provenance DatasetProvenance
	Rows       []ObjectInventoryRow
}

// ObjectInventoryStatement selects reviewed SQL with bound values, owning no connection.
func ObjectInventoryStatement(options ObjectInventoryOptions) (string, []any, error) {
	return ObjectInventoryStatementForRelease(options, "")
}

// ObjectInventoryStatementForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ObjectInventoryStatement admission.
func ObjectInventoryStatementForRelease(options ObjectInventoryOptions, version string) (string, []any, error) {
	p, err := objectInventoryDatasetPlanForRelease(options, version)
	return p.sql, p.args, err
}

func objectInventoryDatasetPlan(options ObjectInventoryOptions) (datasetSelection, error) {
	return objectInventoryDatasetPlanForRelease(options, "")
}

func objectInventoryDatasetPlanForRelease(options ObjectInventoryOptions, version string) (datasetSelection, error) {
	if version == "" {
		if err := datasetMajor(options.OracleMajor); err != nil {
			return datasetSelection{}, err
		}
	} else if !oracleversion.MatchesFamily(version, options.OracleMajor, 9, 2) {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	return buildObjectInventoryPlan(options)
}

// Call only after the raw or classified selector has admitted the release.
func buildObjectInventoryPlan(options ObjectInventoryOptions) (datasetSelection, error) {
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
	query := "SELECT OWNER AS OWNER, OBJECT_TYPE AS OBJECT_TYPE, STATUS AS STATUS, TO_CHAR(COUNT(*),'TM9','NLS_NUMERIC_CHARACTERS=''.,''') AS OBJECT_COUNT FROM DBA_OBJECTS" + where + " GROUP BY OWNER,OBJECT_TYPE,STATUS ORDER BY OWNER,OBJECT_TYPE,STATUS"
	return datasetSelection{sql: query, args: args, schema: []rowset.Column{{Name: "OWNER", Kind: rowset.Text}, {Name: "OBJECT_TYPE", Kind: rowset.Text}, {Name: "STATUS", Kind: rowset.Text}, {Name: "OBJECT_COUNT", Kind: rowset.Text}}, provenance: DatasetProvenance{Source: "DBA_OBJECTS", OracleMajor: options.OracleMajor, Scope: "dictionary_visible_owner_type_status_groups", Owners: append([]string(nil), options.Owners...)}}, nil
}

// DecodeObjectInventory validates the entire shape and every row before returning facts.
func DecodeObjectInventory(result session.Result, options ObjectInventoryOptions) (ObjectInventoryResult, error) {
	return DecodeObjectInventoryForRelease(result, options, "")
}

// DecodeObjectInventoryForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains DecodeObjectInventory admission.
func DecodeObjectInventoryForRelease(result session.Result, options ObjectInventoryOptions, version string) (ObjectInventoryResult, error) {
	p, err := objectInventoryDatasetPlanForRelease(options, version)
	if err != nil {
		return ObjectInventoryResult{}, err
	}
	return decodeDatasetObjectInventory(result, p)
}

func decodeDatasetObjectInventory(result session.Result, p datasetSelection) (ObjectInventoryResult, error) {
	index, err := datasetColumns(result, p, "OBJECT_COUNT")
	if err != nil {
		return ObjectInventoryResult{}, err
	}
	for _, r := range result.Rows {
		if len(p.provenance.Owners) > 0 {
			v := r[index["OWNER"]]
			if slices.Contains(p.excludedOwners, v.Text) {
				return ObjectInventoryResult{}, ErrInvalidEvidence
			}
			ok := false
			for _, o := range p.provenance.Owners {
				ok = ok || (!v.Null && v.Text == o)
			}
			if !ok {
				return ObjectInventoryResult{}, ErrInvalidEvidence
			}
		}
	}
	rows := make([]ObjectInventoryRow, len(result.Rows))
	for i, r := range result.Rows {
		rows[i] = ObjectInventoryRow{Owner: r[index["OWNER"]], Type: r[index["OBJECT_TYPE"]], Status: r[index["STATUS"]], Count: r[index["OBJECT_COUNT"]]}
	}
	return ObjectInventoryResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadObjectInventory executes once through an admitted complete bounded reader.
// Query/terminal/close/cancellation/domain failures publish no successful prefix.
func ReadObjectInventory(ctx context.Context, reader Reader, request ObjectInventoryRequest) (ObjectInventoryResult, error) {
	return ReadObjectInventoryForRelease(ctx, reader, request, "")
}

// ReadObjectInventoryForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ReadObjectInventory admission.
func ReadObjectInventoryForRelease(ctx context.Context, reader Reader, request ObjectInventoryRequest, version string) (ObjectInventoryResult, error) {
	p, err := objectInventoryDatasetPlanForRelease(request.Options, version)
	if err != nil {
		return ObjectInventoryResult{}, err
	}
	return readObjectInventory(ctx, reader, request.Reference, p)
}

func readObjectInventory(ctx context.Context, reader Reader, ref reference.Reference, p datasetSelection) (ObjectInventoryResult, error) {
	var err error
	if !validDatasetReader(reader) || ref.Validate() != nil {
		return ObjectInventoryResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return ObjectInventoryResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: ref})
	if err = datasetReadError(ctx, p, err); err != nil {
		return ObjectInventoryResult{}, err
	}
	facts, err := decodeDatasetObjectInventory(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return ObjectInventoryResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ObjectInventoryRows returns the actual caller-native cursor; its caller owns
// Next/Scan/Err/Close, affinity, cancellation and finite stream budgets.
func ObjectInventoryRows(ctx context.Context, q rowset.Queryer, options ObjectInventoryOptions) (*sql.Rows, error) {
	return ObjectInventoryRowsForRelease(ctx, q, options, "")
}

// ObjectInventoryRowsForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ObjectInventoryRows admission.
func ObjectInventoryRowsForRelease(ctx context.Context, q rowset.Queryer, options ObjectInventoryOptions, version string) (*sql.Rows, error) {
	p, err := objectInventoryDatasetPlanForRelease(options, version)
	if err != nil {
		return nil, err
	}
	r, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return r, nil
}

// ObjectInventoryJSON consumes an independent complete cursor through shared rowset,
// validates domain facts and publishes nothing on any failure or budget overflow.
func ObjectInventoryJSON(ctx context.Context, q rowset.Queryer, options ObjectInventoryOptions, limits rowset.Limits) (json.RawMessage, error) {
	return ObjectInventoryJSONForRelease(ctx, q, options, limits, "")
}

// ObjectInventoryJSONForRelease admits the documented 9.2 and later families
// with matching numeric version and major. Empty version retains ObjectInventoryJSON admission.
func ObjectInventoryJSONForRelease(ctx context.Context, q rowset.Queryer, options ObjectInventoryOptions, limits rowset.Limits, version string) (json.RawMessage, error) {
	p, err := objectInventoryDatasetPlanForRelease(options, version)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeDatasetObjectInventory(r, p); return err })
}

// InventoryStatement groups object counts by owner, type and status. Counts are
// exact decimal text; empty sources remain empty rather than synthesized zeros.
func InventoryStatement(owners ...string) (string, []any) {
	filter, args := ownerFilter(owners)
	return "SELECT OWNER, OBJECT_TYPE, STATUS, TO_CHAR(COUNT(*), 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS OBJECT_COUNT FROM DBA_OBJECTS" + filter + " GROUP BY OWNER,OBJECT_TYPE,STATUS ORDER BY OWNER,OBJECT_TYPE,STATUS", args
}

// ClassifiedObjectInventoryOptions restricts the admitted selection before aggregation
// or sampling. Preserve the context with the observation for later replay.
type ClassifiedObjectInventoryOptions struct {
	Context classification.Context
	Owners  []string
}

type ClassifiedObjectInventoryRequest struct {
	Options   ClassifiedObjectInventoryOptions
	Reference reference.Reference
}

func classifiedObjectInventoryPlan(o ClassifiedObjectInventoryOptions) (datasetSelection, error) {
	c, err := classifiedObjectSelection(o.Context)
	if err != nil {
		return datasetSelection{}, err
	}
	if len(o.Owners) == 0 {
		return datasetSelection{}, ErrInvalidRequest
	}
	p, err := buildObjectInventoryPlan(ObjectInventoryOptions{OracleMajor: c.major, Owners: o.Owners})
	if err != nil {
		return datasetSelection{}, err
	}
	return c.narrowObjects(p, " GROUP BY ")
}

// ClassifiedObjectInventoryStatement returns the narrowed SQL and bound values.
func ClassifiedObjectInventoryStatement(o ClassifiedObjectInventoryOptions) (string, []any, error) {
	p, err := classifiedObjectInventoryPlan(o)
	return p.sql, p.args, err
}

// DecodeClassifiedObjectInventory validates a supplied result without asserting completion.
func DecodeClassifiedObjectInventory(r session.Result, o ClassifiedObjectInventoryOptions) (ObjectInventoryResult, error) {
	p, err := classifiedObjectInventoryPlan(o)
	if err != nil {
		return ObjectInventoryResult{}, err
	}
	return decodeDatasetObjectInventory(r, p)
}

// ReadClassifiedObjectInventory reads the selected scope on the caller's admitted reader.
func ReadClassifiedObjectInventory(ctx context.Context, r Reader, req ClassifiedObjectInventoryRequest) (ObjectInventoryResult, error) {
	p, err := classifiedObjectInventoryPlan(req.Options)
	if err != nil {
		return ObjectInventoryResult{}, err
	}
	return readObjectInventory(ctx, r, req.Reference, p)
}

// ClassifiedObjectInventoryRows returns a native cursor; caller owns iteration, budgets, Err and Close.
func ClassifiedObjectInventoryRows(ctx context.Context, q rowset.Queryer, o ClassifiedObjectInventoryOptions) (*sql.Rows, error) {
	p, err := classifiedObjectInventoryPlan(o)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// ClassifiedObjectInventoryJSON uses a separate cursor and publishes only a complete result.
func ClassifiedObjectInventoryJSON(ctx context.Context, q rowset.Queryer, o ClassifiedObjectInventoryOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := classifiedObjectInventoryPlan(o)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeDatasetObjectInventory(r, p); return err })
}
