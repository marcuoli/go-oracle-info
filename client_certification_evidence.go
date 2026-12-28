package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/audit"
	"github.com/marcuoli/go-oracle-info/metadata"
	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-info/users"
)

// ApplicationDDL returns the caller-native cursor for one selected application definition.
//
//oracleinfo:json ApplicationDDLJSON client
func (c *Client) ApplicationDDL(ctx context.Context, options metadata.ApplicationOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return metadata.ApplicationDDLRows(ctx, c.native(), options)
}

// ProfileLimits returns the caller-native exact-account or exact-profile limits cursor.
//
//oracleinfo:json ProfileLimitsJSON client
func (c *Client) ProfileLimits(ctx context.Context, options users.ProfileLimitsOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return users.ProfileLimitsRows(ctx, c.native(), options)
}

// AuditConfiguration returns the caller-native cursor for one visible audit configuration source.
//
//oracleinfo:json AuditConfigurationJSON client
func (c *Client) AuditConfiguration(ctx context.Context, options audit.Options) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return audit.ConfigurationRows(ctx, c.native(), options)
}

// TableMetric checks the admitted handle and returns the selected native aggregate cursor.
//
//oracleinfo:json TableMetricJSON client
func (c *Client) TableMetric(ctx context.Context, options objects.TableMetricOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.TableMetricRows(ctx, c.native(), options)
}

// TableSnapshot returns a caller-native local SCN and connected scope cursor.
//
//oracleinfo:json TableSnapshotJSON client
func (c *Client) TableSnapshot(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options := objects.TableSnapshotOptions{OracleVersion: version}
	return objects.TableSnapshotRows(ctx, c.native(), options)
}
