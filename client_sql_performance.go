package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/sqlplan"
)

// SQLCache returns a caller-native cursor for cached SQL children and cumulative counters.
func (c *Client) SQLCache(ctx context.Context, options sqlplan.SQLCacheOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return sqlplan.SQLCacheRows(ctx, c.native(), options)
}

// SQLCacheJSON returns a complete, bounded observation of cached SQL children and cumulative counters.
func (c *Client) SQLCacheJSON(ctx context.Context, options sqlplan.SQLCacheOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return sqlplan.SQLCacheJSON(ctx, c.native(), options, resolved)
}

// SQLHistory returns a caller-native cursor for AWR plan and SQL-statistics deltas.
func (c *Client) SQLHistory(ctx context.Context, options sqlplan.SQLHistoryOptions) (*sql.Rows, error) {
	if !options.DiagnosticsPackAuthorized {
		return nil, sqlplan.ErrDiagnosticsPackRequired
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return sqlplan.SQLHistoryRows(ctx, c.native(), options)
}

// SQLHistoryJSON returns a complete, bounded observation of AWR plan and SQL-statistics deltas.
func (c *Client) SQLHistoryJSON(ctx context.Context, options sqlplan.SQLHistoryOptions, limits ...JSONLimits) (json.RawMessage, error) {
	if !options.DiagnosticsPackAuthorized {
		return nil, sqlplan.ErrDiagnosticsPackRequired
	}
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return sqlplan.SQLHistoryJSON(ctx, c.native(), options, resolved)
}

// SQLPlanLines returns a caller-native cursor for Oracle-rendered SQL plan lines.
func (c *Client) SQLPlanLines(ctx context.Context, options sqlplan.PlanLinesOptions) (*sql.Rows, error) {
	if options.Target.Source == sqlplan.PlanAWR && !options.DiagnosticsPackAuthorized {
		return nil, sqlplan.ErrDiagnosticsPackRequired
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return sqlplan.PlanLinesRows(ctx, c.native(), options)
}

// SQLPlanLinesJSON returns a complete, bounded observation of Oracle-rendered SQL plan lines.
func (c *Client) SQLPlanLinesJSON(ctx context.Context, options sqlplan.PlanLinesOptions, limits ...JSONLimits) (json.RawMessage, error) {
	if options.Target.Source == sqlplan.PlanAWR && !options.DiagnosticsPackAuthorized {
		return nil, sqlplan.ErrDiagnosticsPackRequired
	}
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return sqlplan.PlanLinesJSON(ctx, c.native(), options, resolved)
}
