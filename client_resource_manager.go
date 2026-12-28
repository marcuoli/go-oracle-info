package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/containers"
)

// ResourceCPUSamples returns the native cursor for observed Resource Manager CPU sample intervals.
//
//oracleinfo:json ResourceCPUSamplesJSON client
func (c *Client) ResourceCPUSamples(ctx context.Context, scope containers.Scope) (*sql.Rows, error) {
	options, err := c.resourceManagerOptions(ctx, scope, false)
	if err != nil {
		return nil, err
	}
	return containers.ResourceCPUSamplesRows(ctx, c.native(), options)
}

// ResourcePlanCagingHistory returns the native cursor for visible Resource Manager plan history.
//
//oracleinfo:json ResourcePlanCagingHistoryJSON client
func (c *Client) ResourcePlanCagingHistory(ctx context.Context, scope containers.Scope) (*sql.Rows, error) {
	options, err := c.resourceManagerOptions(ctx, scope, true)
	if err != nil {
		return nil, err
	}
	return containers.ResourcePlanCagingHistoryRows(ctx, c.native(), options)
}

func (c *Client) resourceManagerOptions(ctx context.Context, scope containers.Scope, nonCDB bool) (containers.ResourceOptions, error) {
	if scope != containers.Root && scope != containers.CurrentContainer && (!nonCDB || scope != containers.NonCDB) {
		return containers.ResourceOptions{}, containers.ErrUnsupportedScope
	}
	version, err := c.observedNumericVersion(ctx)
	return containers.ResourceOptions{OracleVersion: version, Scope: scope}, err
}
