package dblinks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// ErrValidityUnsupportedVersion marks releases without the reviewed VALID column.
var ErrValidityUnsupportedVersion = errors.New("unsupported Oracle database-link VALID column")

// DeclaredValidity retains one dictionary flag. A value of YES gives only the
// database dictionary's assessment. This observation opens no link.
type DeclaredValidity struct {
	Owner session.Value
	Name  session.Value
	Valid session.Value
}

// DeclaredValidityResult contains the selected dictionary rows and their scope.
type DeclaredValidityResult struct {
	Provenance Provenance
	Records    []DeclaredValidity
}

// DeclaredValidityStatement selects only dictionary identity and the raw VALID flag.
func DeclaredValidityStatement(options Options) (string, []any, error) {
	plan, err := declaredValidityPlan(options)
	return plan.sql, plan.args, err
}

func declaredValidityPlan(options Options) (selection, error) {
	switch options.OracleMajor {
	case 18, 19, 21, 23:
	default:
		return selection{}, ErrValidityUnsupportedVersion
	}
	if err := validate(options); err != nil {
		return selection{}, err
	}
	const sql = "SELECT t.OWNER AS OWNER, t.DB_LINK AS DB_LINK, t.VALID AS VALID FROM DBA_DB_LINKS t"
	statement, args := scopeFilter(sql, nil, "t.OWNER", options.Owners)
	statement, args = scopeFilter(statement, args, "t.DB_LINK", options.Names)
	return selection{
		nameColumn: "DB_LINK", ownerColumn: "OWNER",
		sql: statement + " ORDER BY t.OWNER,t.DB_LINK", args: args,
		schema: []rowset.Column{
			{Name: "OWNER", Kind: rowset.Text},
			{Name: "DB_LINK", Kind: rowset.Text},
			{Name: "VALID", Kind: rowset.Text},
		},
		provenance: Provenance{Source: "DBA_DB_LINKS", OracleMajor: options.OracleMajor,
			Scope: "connected_container_dba_dictionary", Owners: append([]string(nil), options.Owners...), Names: append([]string(nil), options.Names...)},
	}, nil
}

// DecodeDeclaredValidity validates the entire selected result.
func DecodeDeclaredValidity(result session.Result, options Options) (DeclaredValidityResult, error) {
	plan, err := declaredValidityPlan(options)
	if err != nil {
		return DeclaredValidityResult{}, err
	}
	return decodeDeclaredValidity(result, plan)
}

func decodeDeclaredValidity(result session.Result, plan selection) (DeclaredValidityResult, error) {
	index, err := columns(result, plan)
	if err != nil {
		return DeclaredValidityResult{}, &Error{Operation: "decode", cause: err}
	}
	records := make([]DeclaredValidity, len(result.Rows))
	for i, r := range result.Rows {
		row := DeclaredValidity{Owner: r[index["OWNER"]], Name: r[index["DB_LINK"]], Valid: r[index["VALID"]]}
		if row.Owner.Null || row.Owner.Text == "" || row.Name.Null || row.Name.Text == "" {
			return DeclaredValidityResult{}, &Error{Operation: "decode", cause: ErrInvalidEvidence}
		}
		records[i] = row
	}
	return DeclaredValidityResult{Provenance: plan.provenance, Records: records}, nil
}

// ReadDeclaredValidity executes the local dictionary query once.
func ReadDeclaredValidity(ctx context.Context, reader Reader, request Request) (DeclaredValidityResult, error) {
	plan, err := declaredValidityPlan(request.Options)
	if err != nil {
		return DeclaredValidityResult{}, err
	}
	result, err := query(ctx, reader, request, plan)
	if err != nil {
		return DeclaredValidityResult{}, err
	}
	facts, err := decodeDeclaredValidity(result, plan)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return DeclaredValidityResult{}, &Error{Operation: "read", cause: err}
	}
	return facts, nil
}

// DeclaredValidityRows returns the caller's actual native cursor.
func DeclaredValidityRows(ctx context.Context, q rowset.Queryer, options Options) (*sql.Rows, error) {
	plan, err := declaredValidityPlan(options)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, plan.sql, plan.args...)
}

// DeclaredValidityJSON owns a separate bounded cursor and validates all rows.
func DeclaredValidityJSON(ctx context.Context, q rowset.Queryer, options Options, limits rowset.Limits) (json.RawMessage, error) {
	plan, err := declaredValidityPlan(options)
	if err != nil {
		return nil, err
	}
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, plan.sql, plan.args...), plan.schema, limits, rowset.EnvelopeOptions{
		Provenance: plan.provenance,
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(result session.Result) error {
			_, err := decodeDeclaredValidity(result, plan)
			return err
		}),
	})
	return payload, projection.WrapColumnEnvelopeError(err, func(operation string, cause error) error {
		return &Error{Operation: operation, cause: cause}
	})
}
