package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/containers"
)

// ResourceCPUSamples returns the native cursor for observed Resource Manager CPU sample intervals.
func (c *Client) ResourceCPUSamples(ctx context.Context, scope containers.Scope) (*sql.Rows, error) {
	options, err := c.resourceManagerOptions(ctx, scope, false)
	if err != nil {
		return nil, err
	}
	return containers.ResourceCPUSamplesRows(ctx, c.native(), options)
}

// ResourceCPUSamplesJSON returns a complete bounded Resource Manager CPU observation.
func (c *Client) ResourceCPUSamplesJSON(ctx context.Context, scope containers.Scope, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	options, err := c.resourceManagerOptions(ctx, scope, false)
	if err != nil {
		return nil, err
	}
	return containers.ResourceCPUSamplesJSON(ctx, c.native(), options, resolved)
}

// ResourcePlanCagingHistory returns the native cursor for visible Resource Manager plan history.
func (c *Client) ResourcePlanCagingHistory(ctx context.Context, scope containers.Scope) (*sql.Rows, error) {
	options, err := c.resourceManagerOptions(ctx, scope, true)
	if err != nil {
		return nil, err
	}
	return containers.ResourcePlanCagingHistoryRows(ctx, c.native(), options)
}

// ResourcePlanCagingHistoryJSON returns a complete bounded plan history observation.
func (c *Client) ResourcePlanCagingHistoryJSON(ctx context.Context, scope containers.Scope, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	options, err := c.resourceManagerOptions(ctx, scope, true)
	if err != nil {
		return nil, err
	}
	return containers.ResourcePlanCagingHistoryJSON(ctx, c.native(), options, resolved)
}

func (c *Client) resourceManagerOptions(ctx context.Context, scope containers.Scope, nonCDB bool) (containers.ResourceOptions, error) {
	if scope != containers.Root && scope != containers.CurrentContainer && (!nonCDB || scope != containers.NonCDB) {
		return containers.ResourceOptions{}, containers.ErrUnsupportedScope
	}
	version, err := c.observedNumericVersion(ctx)
	return containers.ResourceOptions{OracleVersion: version, Scope: scope}, err
}
