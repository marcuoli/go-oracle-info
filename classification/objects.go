package classification

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"

	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// Object preserves raw dictionary evidence. A nil flag denotes an omitted
// column; a selected SQL NULL has a non-nil pointer and Null set.
type Object struct {
	Owner, Name, ObjectType, SubobjectName session.Value
	OracleMaintained                       *session.Value
}

type ObjectsResult struct {
	Provenance Provenance
	Rows       []Object
}

func objectsPlan(o Options) (plan, error) {
	_, _, flag, err := o.Context.Release()
	if err != nil {
		return plan{}, err
	}
	if len(o.Owners) == 0 {
		return plan{}, ErrInvalidRequest
	}
	p := plan{provenance: Provenance{Source: "DBA_OBJECTS", Scope: "current_container_visible_objects", OracleVersion: o.Context.OracleVersion, Names: slices.Clone(o.Names), Owners: slices.Clone(o.Owners)}}
	where, err := p.filter("OWNER", o.Owners)
	if err != nil {
		return plan{}, err
	}
	names, err := p.filter("OBJECT_NAME", o.Names)
	if err != nil {
		return plan{}, err
	}
	if names != "" {
		where += " AND " + names
	}
	p.selectColumns([]string{"OWNER", "OBJECT_NAME", "OBJECT_TYPE", "SUBOBJECT_NAME"}, flag, where, "OWNER,OBJECT_NAME,OBJECT_TYPE,SUBOBJECT_NAME")
	return p, nil
}

// ObjectsStatement returns the admitted SQL and exact bound names.
func ObjectsStatement(o Options) (string, []any, error) {
	p, err := objectsPlan(o)
	return p.query, p.args, err
}

// DecodeObjects validates the complete supplied shape, without attesting transport.
func DecodeObjects(r session.Result, o Options) (ObjectsResult, error) {
	p, err := objectsPlan(o)
	if err != nil {
		return ObjectsResult{}, err
	}
	return decodeObjects(r, p)
}

func decodeObjects(r session.Result, p plan) (ObjectsResult, error) {
	idx, ok := projection.TypedColumns(r, p.schema)
	if !ok {
		return ObjectsResult{}, ErrInvalidEvidence
	}
	rows := make([]Object, len(r.Rows))
	for i, row := range r.Rows {
		v := Object{Owner: row[idx["OWNER"]], Name: row[idx["OBJECT_NAME"]], ObjectType: row[idx["OBJECT_TYPE"]], SubobjectName: row[idx["SUBOBJECT_NAME"]], OracleMaintained: flagValue(idx, row)}
		if !accepts(v.Owner, p.provenance.Owners) || !accepts(v.Name, p.provenance.Names) || !accepts(v.ObjectType, nil) {
			return ObjectsResult{}, ErrInvalidEvidence
		}
		rows[i] = v
	}
	return ObjectsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadObjects returns no prefix on query, budget, validation or terminal failures.
func ReadObjects(ctx context.Context, r Reader, req Request) (ObjectsResult, error) {
	p, err := objectsPlan(req.Options)
	if err != nil {
		return ObjectsResult{}, err
	}
	return read(ctx, r, req, p, decodeObjects)
}

// ObjectsRows returns the actual cursor. The caller owns iteration, limits, Err and Close.
func ObjectsRows(ctx context.Context, q rowset.Queryer, o Options) (*sql.Rows, error) {
	p, err := objectsPlan(o)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.query, p.args...)
}

// ObjectsJSON consumes its own cursor and publishes only complete valid evidence.
func ObjectsJSON(ctx context.Context, q rowset.Queryer, o Options, limits rowset.Limits) (json.RawMessage, error) {
	p, err := objectsPlan(o)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, decodeObjects)
}
