package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/sqlplan"
)

// SQLCache returns a caller-native cursor for cached SQL children and cumulative counters.
//
//oracleinfo:json SQLCacheJSON client
func (c *Client) SQLCache(ctx context.Context, options sqlplan.SQLCacheOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return sqlplan.SQLCacheRows(ctx, c.native(), options)
}

// SQLHistory returns a caller-native cursor for AWR plan and SQL-statistics deltas.
//
//oracleinfo:json SQLHistoryJSON client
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

// SQLPlanLines returns a caller-native cursor for Oracle-rendered SQL plan lines.
//
//oracleinfo:json SQLPlanLinesJSON client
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
