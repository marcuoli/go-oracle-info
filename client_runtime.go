package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-info/performance"
	"github.com/marcuoli/go-oracle-info/scheduler"
)

// InDoubtTransactions observes the release and transfers the actual native cursor.
//
//oracleinfo:json InDoubtTransactionsJSON client
func (c *Client) InDoubtTransactions(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return performance.InDoubtTransactionsRows(ctx, c.native(), performance.InDoubtTransactionsOptions{OracleVersion: version})
}

// RunningJobs observes the release and transfers the actual native cursor.
//
//oracleinfo:json RunningJobsJSON client
func (c *Client) RunningJobs(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return scheduler.RunningJobsRows(ctx, c.native(), scheduler.RunningJobsOptions{OracleVersion: version})
}

// MaterializedViews observes the release and transfers the actual native cursor.
//
//oracleinfo:json MaterializedViewsJSON client
func (c *Client) MaterializedViews(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return objects.MaterializedViewsRows(ctx, c.native(), objects.MaterializedViewsOptions{OracleVersion: version})
}

// RecycleBinCounts observes the release and transfers the actual native cursor.
//
//oracleinfo:json RecycleBinCountsJSON client
func (c *Client) RecycleBinCounts(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return objects.RecycleBinCountsRows(ctx, c.native(), objects.RecycleBinCountsOptions{OracleVersion: version})
}
