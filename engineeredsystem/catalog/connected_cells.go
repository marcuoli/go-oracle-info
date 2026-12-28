package catalog

import (
	"context"
	"database/sql"
	"errors"
	"strconv"

	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
	sqltemplate "github.com/marcuoli/go-sqltemplate/render"
)

// ConnectedCells selects a V$CELL projection for the admitted connected
// instance, without metadata discovery or switching to GV$ views. Callers may
// omit CELL_TYPE only after establishing that the source lacks that column.
// rowset.UnlimitedRows removes only the SQL row cap. For finite samples,
// reserve a sentinel row in maxRows when truncation must be detected; a full
// returned limit must not be assumed to describe a complete inventory.
func ConnectedCells(maxRows int, includeType bool) (Command, error) {
	if maxRows != rowset.UnlimitedRows && (maxRows < 1 || maxRows > 10000) {
		return Command{}, errors.New("row limit must be between 1 and 10000 or rowset.UnlimitedRows")
	}
	original := connectedCellsBase
	if !includeType {
		original = connectedCellsLegacyBase
	}
	if maxRows == rowset.UnlimitedRows {
		return Command{ID: "connected-cells", Text: original, View: "V$CELL", Original: original}, nil
	}
	original += " WHERE ROWNUM<={{.Limit}}"
	text, err := sqltemplate.Render("connected-cells", original,
		struct{ Limit sqltemplate.Fragment }{sqltemplate.Fragment(strconv.Itoa(maxRows))})
	return Command{ID: "connected-cells", Text: text, View: "V$CELL", Original: original}, err
}

// Keep aliases on inner and outer projections to preserve named-column contracts.
const connectedCellsBase = `SELECT TO_CHAR(CELL_HASHVAL, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS CELL_HASHVAL, CELL_PATH AS CELL_PATH, CELL_TYPE AS CELL_TYPE FROM (SELECT CELL_HASHVAL AS CELL_HASHVAL, CELL_PATH AS CELL_PATH, CELL_TYPE AS CELL_TYPE FROM V$CELL ORDER BY CELL_HASHVAL,CELL_PATH)`

const connectedCellsLegacyBase = `SELECT TO_CHAR(CELL_HASHVAL, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS CELL_HASHVAL, CELL_PATH AS CELL_PATH FROM (SELECT CELL_HASHVAL AS CELL_HASHVAL, CELL_PATH AS CELL_PATH FROM V$CELL ORDER BY CELL_HASHVAL,CELL_PATH)`

// ConnectedCellRow retains exact raw facts. A nil optional pointer means its source
// column/layout was not admitted; a nonnil Null value is selected SQL NULL.
// XML remains raw evidence, not acceptance, normalization or health policy.
type ConnectedCellRow struct {
	Hash session.Value
	Path session.Value
	Type *session.Value
}

// ConnectedCellsOptions supplies an observed numeric major and admitted source capability.
// The caller owns dictionary visibility, state, container and reporter coverage.
// No metadata query or recovery is performed by the selector.
type ConnectedCellsOptions struct {
	OracleMajor         int
	Limit               int
	IncludeType         bool
	CellTypeKnownAbsent bool
}

// ConnectedCellsRequest supplies caller admission and a stable caller-owned reference.
type ConnectedCellsRequest struct {
	Options   ConnectedCellsOptions
	Reference reference.Reference
}

// ConnectedCellsResult preserves row order/duplicates and selected-transport provenance.
// A completed bounded sample is not a complete source or physical inventory.
type ConnectedCellsResult struct {
	Provenance DatasetProvenance
	Rows       []ConnectedCellRow
}

// ConnectedCellsStatement delegates to the reviewed fixed capability-selected catalog.
func ConnectedCellsStatement(options ConnectedCellsOptions) (string, []any, error) {
	p, err := connectedCellsDatasetPlan(options)
	return p.sql, p.args, err
}

func connectedCellsDatasetPlan(options ConnectedCellsOptions) (datasetSelection, error) {
	if err := datasetMajor(options.OracleMajor); err != nil {
		return datasetSelection{}, err
	}
	return buildConnectedCellsPlan(options)
}

func buildConnectedCellsPlan(options ConnectedCellsOptions) (datasetSelection, error) {
	if options.IncludeType == options.CellTypeKnownAbsent {
		return datasetSelection{}, ErrInvalidRequest
	}
	command, err := ConnectedCells(options.Limit, options.IncludeType)
	if err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	schema := []rowset.Column{{Name: "CELL_HASHVAL", Kind: rowset.Text}, {Name: "CELL_PATH", Kind: rowset.Text}}
	var optional []string
	if options.IncludeType {
		schema = append(schema, rowset.Column{Name: "CELL_TYPE", Kind: rowset.Text})
		optional = []string{"CELL_TYPE"}
	}
	scope, limit := "connected_instance_bounded_cell_sample", options.Limit
	if limit == rowset.UnlimitedRows {
		scope, limit = "connected_instance_visible_cells", 0
	}
	return datasetSelection{sql: command.Text, schema: schema, provenance: DatasetProvenance{Source: command.View, OracleMajor: options.OracleMajor, Scope: scope, Limit: limit, OptionalColumns: optional}}, nil
}

// DecodeConnectedCells validates all selected rows before returning any source facts.
func DecodeConnectedCells(result session.Result, options ConnectedCellsOptions) (ConnectedCellsResult, error) {
	p, err := connectedCellsDatasetPlan(options)
	if err != nil {
		return ConnectedCellsResult{}, err
	}
	return decodeDatasetConnectedCells(result, p)
}

func decodeDatasetConnectedCells(result session.Result, p datasetSelection) (ConnectedCellsResult, error) {
	index, err := datasetColumns(result, p)
	if err != nil {
		return ConnectedCellsResult{}, err
	}
	if p.provenance.Limit > 0 && len(result.Rows) > p.provenance.Limit {
		return ConnectedCellsResult{}, ErrInvalidEvidence
	}
	rows := make([]ConnectedCellRow, len(result.Rows))
	for i, r := range result.Rows {
		rows[i] = ConnectedCellRow{Hash: r[index["CELL_HASHVAL"]], Path: r[index["CELL_PATH"]], Type: optionalDatasetValue(r, index, "CELL_TYPE", true)}
	}
	return ConnectedCellsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadConnectedCells reads once through a complete caller-admitted reader. Its frozen
// selection is shared by decoding even if caller capability maps later change.
func ReadConnectedCells(ctx context.Context, reader Reader, request ConnectedCellsRequest) (ConnectedCellsResult, error) {
	p, err := connectedCellsDatasetPlan(request.Options)
	if err != nil {
		return ConnectedCellsResult{}, err
	}
	return readConnectedCells(ctx, reader, request.Reference, p)
}
func readConnectedCells(ctx context.Context, reader Reader, ref reference.Reference, p datasetSelection) (ConnectedCellsResult, error) {
	var err error
	if !projection.ValidReader(reader) || ref.Validate() != nil {
		return ConnectedCellsResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return ConnectedCellsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: ref})
	if err = datasetReadError(ctx, p, err); err != nil {
		return ConnectedCellsResult{}, err
	}
	facts, err := decodeDatasetConnectedCells(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return ConnectedCellsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ConnectedCellsRows returns the actual native cursor. Caller owns Next/Scan/Err/Close,
// affinity, scope, complete LOB/length checks, cancellation and finite budgets.
//
//oracleinfo:json ConnectedCellsJSON validate readDatasetJSON p decodeDatasetConnectedCells p
func ConnectedCellsRows(ctx context.Context, q rowset.Queryer, options ConnectedCellsOptions) (*sql.Rows, error) {
	p, err := connectedCellsDatasetPlan(options)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// CellInventoryRequest admits one reporting instance. Both shapes use the same limit.
type CellInventoryRequest struct {
	OracleMajor, Limit int
	// LegacyColumnsVerified requires independent V$CELL hash/path capability on 11g.
	LegacyColumnsVerified bool
	Primary, Legacy       reference.Reference
}

// CellInventory retains the invalid-column diagnostic separately from the selected rows.
type CellInventory struct {
	ConnectedCellsResult
	PrimaryFailure error `json:"-"`
}

// ReadCellInventory tries the two-column projection only after a typed
// invalid-column failure. An empty or NULL-bearing modern result is final.
func ReadCellInventory(ctx context.Context, r Reader, req CellInventoryRequest) (CellInventory, error) {
	if req.OracleMajor == 11 && req.LegacyColumnsVerified {
		plan, err := buildConnectedCellsPlan(ConnectedCellsOptions{OracleMajor: 11, Limit: req.Limit, CellTypeKnownAbsent: true})
		if err != nil {
			return CellInventory{}, err
		}
		legacy, err := readConnectedCells(ctx, r, req.Legacy, plan)
		return CellInventory{ConnectedCellsResult: legacy}, err
	}
	if !projection.DistinctReferences(req.Primary, req.Legacy) {
		return CellInventory{}, ErrInvalidRequest
	}
	opts := ConnectedCellsOptions{OracleMajor: req.OracleMajor, Limit: req.Limit, IncludeType: true}
	first, err := ReadConnectedCells(ctx, r, ConnectedCellsRequest{Options: opts, Reference: req.Primary})
	if ctx.Err() != nil || !projection.OnlyDiagnostic(err, "ORA-00904") {
		return CellInventory{ConnectedCellsResult: first}, err
	}
	opts.IncludeType, opts.CellTypeKnownAbsent = false, true
	second, altErr := ReadConnectedCells(ctx, r, ConnectedCellsRequest{Options: opts, Reference: req.Legacy})
	return CellInventory{ConnectedCellsResult: second, PrimaryFailure: err}, altErr
}
