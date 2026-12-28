package parameters

import (
	"context"
	"database/sql"
	"errors"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// DecodeHidden validates a complete visible-underscore result in effective shape.
// Missing requested names are left absent; NULL/default flags are not fabricated.
func DecodeHidden(result session.Result, selectionOptions SourceOptions) (EffectiveResult, error) {
	plan, err := hiddenPlan(selectionOptions.OracleMajor, selectionOptions.Filter)
	if err != nil {
		return EffectiveResult{}, err
	}
	return decodeEffective(result, plan)
}

// ReadHidden independently reads visible underscore instance facts. Report
// nondefault/explicit-name unions belong to callers, including peer comparison.
func ReadHidden(ctx context.Context, reader Reader, request Request) (EffectiveResult, error) {
	plan, err := hiddenPlan(request.OracleMajor, request.Filter)
	if err != nil {
		return EffectiveResult{}, err
	}
	return readHiddenVisible(ctx, reader, request.Reference, plan)
}
func readHiddenVisible(ctx context.Context, reader Reader, ref reference.Reference, plan selection) (EffectiveResult, error) {
	result, err := queryParameters(ctx, reader, ref, plan)
	if err != nil {
		return EffectiveResult{}, err
	}
	facts, decodeErr := decodeEffective(result, plan)
	if err := errors.Join(decodeErr, ctx.Err()); err != nil {
		return EffectiveResult{}, &Error{Source: plan.provenance.Source, cause: err}
	}
	return facts, nil
}

// HiddenRows returns the actual caller-owned cursor for visible underscore
// instance parameters. It does not scan X$ or filter out default-state facts.
//
//oracleinfo:json HiddenJSON execute readJSON plan
func HiddenRows(ctx context.Context, q rowset.Queryer, selectionOptions SourceOptions) (*sql.Rows, error) {
	plan, err := hiddenPlan(selectionOptions.OracleMajor, selectionOptions.Filter)
	if err != nil {
		return nil, err
	}
	return open(ctx, q, plan)
}

// HiddenStatement selects only leading-underscore names visible in the same
// instance-effective source and shape as EffectiveStatement. It is not the
// complete internal/default parameter catalog. Report selection stays with callers.
func HiddenStatement(selectionOptions SourceOptions) (string, []any, error) {
	plan, err := hiddenPlan(selectionOptions.OracleMajor, selectionOptions.Filter)
	return plan.sql, plan.args, err
}

func hiddenPlan(major int, filter Filter) (selection, error) {
	plan, err := effectivePlan(major, filter)
	if err != nil {
		return selection{}, err
	}
	plan.provenance.NameClass = "leading_underscore_only"
	return build(major, plan.provenance, plan.schema, nil), nil
}
