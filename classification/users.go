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

// User preserves raw dictionary evidence. A nil flag denotes an omitted
// column; a selected SQL NULL has a non-nil pointer and Null set.
type User struct {
	Username         session.Value
	OracleMaintained *session.Value
}

type UsersResult struct {
	Provenance Provenance
	Rows       []User
}

func usersPlan(o Options) (plan, error) {
	_, flag, _, err := o.Context.Release()
	if err != nil {
		return plan{}, err
	}
	if len(o.Owners) != 0 {
		return plan{}, ErrInvalidRequest
	}
	p := plan{provenance: Provenance{Source: "DBA_USERS", Scope: "current_container_visible_users", OracleVersion: o.Context.OracleVersion, Names: slices.Clone(o.Names), Owners: slices.Clone(o.Owners)}}
	where, err := p.filter("USERNAME", o.Names)
	if err != nil {
		return plan{}, err
	}
	p.selectColumns([]string{"USERNAME"}, flag, where, "USERNAME")
	return p, nil
}

// UsersStatement returns the admitted SQL and exact bound names.
func UsersStatement(o Options) (string, []any, error) {
	p, err := usersPlan(o)
	return p.query, p.args, err
}

// DecodeUsers validates the complete supplied shape, without attesting transport.
func DecodeUsers(r session.Result, o Options) (UsersResult, error) {
	p, err := usersPlan(o)
	if err != nil {
		return UsersResult{}, err
	}
	return decodeUsers(r, p)
}

func decodeUsers(r session.Result, p plan) (UsersResult, error) {
	idx, ok := projection.TypedColumns(r, p.schema)
	if !ok {
		return UsersResult{}, ErrInvalidEvidence
	}
	rows := make([]User, len(r.Rows))
	for i, row := range r.Rows {
		v := User{Username: row[idx["USERNAME"]], OracleMaintained: flagValue(idx, row)}
		if !accepts(v.Username, p.provenance.Names) {
			return UsersResult{}, ErrInvalidEvidence
		}
		rows[i] = v
	}
	return UsersResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadUsers returns no prefix on query, budget, validation or terminal failures.
func ReadUsers(ctx context.Context, r Reader, req Request) (UsersResult, error) {
	p, err := usersPlan(req.Options)
	if err != nil {
		return UsersResult{}, err
	}
	return read(ctx, r, req, p, decodeUsers)
}

// UsersRows returns the actual cursor. The caller owns iteration, limits, Err and Close.
func UsersRows(ctx context.Context, q rowset.Queryer, o Options) (*sql.Rows, error) {
	p, err := usersPlan(o)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.query, p.args...)
}

// UsersJSON consumes its own cursor and publishes only complete valid evidence.
func UsersJSON(ctx context.Context, q rowset.Queryer, o Options, limits rowset.Limits) (json.RawMessage, error) {
	p, err := usersPlan(o)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, decodeUsers)
}
