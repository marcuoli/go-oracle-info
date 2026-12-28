package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/instances"
	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-info/users"
)

// MemberStartup transfers the actual caller-native cursor.
//
//oracleinfo:json MemberStartupJSON client
func (c *Client) MemberStartup(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return instances.MemberStartupRows(ctx, c.native(), instances.MemberStartupOptions{OracleVersion: version})
}

// ClusterInterconnects transfers the actual caller-native RAC interconnect cursor.
//
//oracleinfo:json ClusterInterconnectsJSON client
func (c *Client) ClusterInterconnects(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return instances.ClusterInterconnectsRows(ctx, c.native(), instances.ClusterInterconnectsOptions{OracleVersion: version})
}

// PasswordVersionCounts transfers the actual caller-native cursor.
//
//oracleinfo:json PasswordVersionCountsJSON client
func (c *Client) PasswordVersionCounts(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return users.PasswordVersionCountsRows(ctx, c.native(), users.PasswordVersionCountsOptions{OracleVersion: version})
}

// EncryptedColumns transfers the actual caller-native cursor.
//
//oracleinfo:json EncryptedColumnsJSON client
func (c *Client) EncryptedColumns(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return objects.EncryptedColumnsRows(ctx, c.native(), objects.EncryptedColumnsOptions{OracleVersion: version})
}
