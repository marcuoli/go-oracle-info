package objects

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// Constraint retains constraint enforcement and validation flags from the connected DBA dictionary.
type Constraint struct {
	Owner     session.Value
	Table     session.Value
	Name      session.Value
	Type      session.Value
	Status    session.Value
	Validated session.Value
}

// ConstraintsOptions supplies the observed numeric release and exact DBA dictionary owner. An empty Table admits all visible tables for the owner.
type ConstraintsOptions struct {
	OracleVersion string
	Owner         string
	Table         string
}

// ConstraintsRequest supplies the admitted scope and caller-owned statement reference.
type ConstraintsRequest struct {
	Options   ConstraintsOptions
	Reference reference.Reference
}

// ConstraintsResult retains scoped source rows and transport provenance.
type ConstraintsResult struct {
	Provenance DatasetProvenance
	Rows       []Constraint
}

// ConstraintsStatement selects the reviewed dictionary columns with bound scope.
func ConstraintsStatement(options ConstraintsOptions) (string, []any, error) {
	p, err := constraintsPlan(options)
	return p.sql, p.args, err
}

func constraintsPlan(options ConstraintsOptions) (datasetSelection, error) {
	return scopedDictionaryPlan(options.OracleVersion, "DBA_CONSTRAINTS", options.Owner, options.Table,
		[]string{"OWNER", "TABLE_NAME", "CONSTRAINT_NAME", "CONSTRAINT_TYPE", "STATUS", "VALIDATED"},
		[]string{"TABLE_NAME", "CONSTRAINT_NAME"})
}

// DecodeConstraints validates every selected row without asserting transport completion.
func DecodeConstraints(result session.Result, options ConstraintsOptions) (ConstraintsResult, error) {
	p, err := constraintsPlan(options)
	if err != nil {
		return ConstraintsResult{}, err
	}
	rows, err := decodeConstraints(result, p)
	if err != nil {
		return ConstraintsResult{}, err
	}
	return ConstraintsResult{Provenance: p.provenance, Rows: rows}, nil
}

func decodeConstraints(result session.Result, p datasetSelection) ([]Constraint, error) {
	return decodeScopedDictionary(result, p, func(r []session.Value, col map[string]int) (Constraint, bool) {
		return constraintDictionaryRow(r, col, p.provenance.Table)
	})
}

func constraintDictionaryRow(r []session.Value, col map[string]int, table string) (Constraint, bool) {
	row := Constraint{
		Owner: r[col["OWNER"]], Table: r[col["TABLE_NAME"]], Name: r[col["CONSTRAINT_NAME"]],
		Type: r[col["CONSTRAINT_TYPE"]], Status: r[col["STATUS"]], Validated: r[col["VALIDATED"]],
	}
	return row, dictionaryIdentity(row.Table) && dictionaryIdentity(row.Name) &&
		(table == "" || row.Table.Text == table)
}

// ReadConstraints executes one complete read on the caller's admitted handle.
func ReadConstraints(ctx context.Context, reader Reader, request ConstraintsRequest) (ConstraintsResult, error) {
	p, err := constraintsPlan(request.Options)
	if err != nil {
		return ConstraintsResult{}, err
	}
	rows, err := readScopedDictionary(ctx, reader, request.Reference, p, decodeConstraints)
	if err != nil {
		return ConstraintsResult{}, err
	}
	p.provenance.Complete = true
	return ConstraintsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ConstraintsRows returns the caller's actual native cursor.
func ConstraintsRows(ctx context.Context, q rowset.Queryer, options ConstraintsOptions) (*sql.Rows, error) {
	p, err := constraintsPlan(options)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// ConstraintsJSON owns a separate bounded cursor and publishes only complete results.
func ConstraintsJSON(ctx context.Context, q rowset.Queryer, options ConstraintsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := constraintsPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeConstraints(result, p)
		return err
	})
}
