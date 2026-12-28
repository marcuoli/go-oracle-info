package oracleinfo

import (
	"context"
	"database/sql"
	"github.com/marcuoli/go-oracle-info/instances"
)

// InstanceVersions returns every qualified visible member's native version row.
// It owns no member connections and never falls back to a local-only inventory.
//
//oracleinfo:json InstanceVersionsJSON client
func (c *Client) InstanceVersions(ctx context.Context) (*sql.Rows, error) {
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return instances.VersionsRows(ctx, c.native(), major)
}
