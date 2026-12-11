package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/audit"
	"github.com/marcuoli/go-oracle-info/metadata"
	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-info/users"
)

// ApplicationDDL returns the caller-native cursor for one selected application definition.
func (c *Client) ApplicationDDL(ctx context.Context, options metadata.ApplicationOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return metadata.ApplicationDDLRows(ctx, c.native(), options)
}

// ApplicationDDLJSON publishes a complete bounded observation on the admitted handle.
func (c *Client) ApplicationDDLJSON(ctx context.Context, options metadata.ApplicationOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return metadata.ApplicationDDLJSON(ctx, c.native(), options, resolved)
}

// ProfileLimits returns the caller-native exact-account or exact-profile limits cursor.
func (c *Client) ProfileLimits(ctx context.Context, options users.ProfileLimitsOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return users.ProfileLimitsRows(ctx, c.native(), options)
}

// ProfileLimitsJSON publishes a complete bounded observation on the admitted handle.
func (c *Client) ProfileLimitsJSON(ctx context.Context, options users.ProfileLimitsOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return users.ProfileLimitsJSON(ctx, c.native(), options, resolved)
}

// AuditConfiguration returns the caller-native cursor for one visible audit configuration source.
func (c *Client) AuditConfiguration(ctx context.Context, options audit.Options) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return audit.ConfigurationRows(ctx, c.native(), options)
}

// AuditConfigurationJSON publishes a complete bounded observation on the admitted handle.
func (c *Client) AuditConfigurationJSON(ctx context.Context, options audit.Options, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return audit.ConfigurationJSON(ctx, c.native(), options, resolved)
}

// TableMetric checks the admitted handle and returns the selected native aggregate cursor.
func (c *Client) TableMetric(ctx context.Context, options objects.TableMetricOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.TableMetricRows(ctx, c.native(), options)
}

// TableMetricJSON publishes a complete bounded observation on the admitted handle.
func (c *Client) TableMetricJSON(ctx context.Context, options objects.TableMetricOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.TableMetricJSON(ctx, c.native(), options, resolved)
}

// TableSnapshot returns a caller-native local SCN and connected scope cursor.
func (c *Client) TableSnapshot(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options := objects.TableSnapshotOptions{OracleVersion: version}
	return objects.TableSnapshotRows(ctx, c.native(), options)
}

// TableSnapshotJSON publishes a complete bounded observation on the admitted handle.
func (c *Client) TableSnapshotJSON(ctx context.Context, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options := objects.TableSnapshotOptions{OracleVersion: version}
	return objects.TableSnapshotJSON(ctx, c.native(), options, resolved)
}
