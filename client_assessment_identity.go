package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-info/redo"
	"github.com/marcuoli/go-oracle-info/services"
)

// ObjectIdentities returns the actual native cursor for the admitted observation.
//
//oracleinfo:json ObjectIdentitiesJSON client
func (c *Client) ObjectIdentities(ctx context.Context, owners []string) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return objects.ObjectIdentitiesRows(ctx, c.native(), objects.ObjectIdentitiesOptions{OracleVersion: version, Owners: owners})
}

// RedoThreads returns the actual native cursor for the admitted observation.
//
//oracleinfo:json RedoThreadsJSON client
func (c *Client) RedoThreads(ctx context.Context, databaseRole string) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return redo.ThreadsRows(ctx, c.native(), redo.ThreadsOptions{OracleVersion: version, DatabaseRole: databaseRole})
}

// ActiveServices returns the actual native cursor for the admitted observation.
//
//oracleinfo:json ActiveServicesJSON client
func (c *Client) ActiveServices(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return services.ActiveServicesRows(ctx, c.native(), services.ActiveServicesOptions{OracleVersion: version})
}
