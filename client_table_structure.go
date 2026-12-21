package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-info/storage"
)

// TablePartitionDefinitions returns the caller-native cursor for one table partition level.
func (c *Client) TablePartitionDefinitions(ctx context.Context, options objects.TablePartitionOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.TablePartitionDefinitionsRows(ctx, c.native(), options)
}

// TablePartitionDefinitionsJSON publishes one complete bounded observation.
func (c *Client) TablePartitionDefinitionsJSON(ctx context.Context, options objects.TablePartitionOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.TablePartitionDefinitionsJSON(ctx, c.native(), options, resolved)
}

// TablePartitionKeys returns the caller-native cursor for one table partition level's ordered keys.
func (c *Client) TablePartitionKeys(ctx context.Context, options objects.TablePartitionOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.TablePartitionKeysRows(ctx, c.native(), options)
}

// TablePartitionKeysJSON publishes one complete bounded observation.
func (c *Client) TablePartitionKeysJSON(ctx context.Context, options objects.TablePartitionOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.TablePartitionKeysJSON(ctx, c.native(), options, resolved)
}

// LOBOwnership returns the caller-native cursor for one table's logical LOB ownership.
func (c *Client) LOBOwnership(ctx context.Context, options storage.LOBOwnershipOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return storage.LOBOwnershipRows(ctx, c.native(), options)
}

// LOBOwnershipJSON publishes one complete bounded observation.
func (c *Client) LOBOwnershipJSON(ctx context.Context, options storage.LOBOwnershipOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return storage.LOBOwnershipJSON(ctx, c.native(), options, resolved)
}

// LOBOwnershipBatch returns the caller-native cursor for logical LOB ownership across selected tables.
func (c *Client) LOBOwnershipBatch(ctx context.Context, options storage.LOBOwnershipBatchOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return storage.LOBOwnershipBatchRows(ctx, c.native(), options)
}

// LOBOwnershipBatchJSON publishes one complete bounded observation.
func (c *Client) LOBOwnershipBatchJSON(ctx context.Context, options storage.LOBOwnershipBatchOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return storage.LOBOwnershipBatchJSON(ctx, c.native(), options, resolved)
}

// ExactCount returns the native cursor for an admitted table or member count.
func (c *Client) ExactCount(ctx context.Context, options objects.ExactCountOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.ExactCountRows(ctx, c.native(), options)
}

// ExactCountJSON publishes one complete bounded observation.
func (c *Client) ExactCountJSON(ctx context.Context, options objects.ExactCountOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.ExactCountJSON(ctx, c.native(), options, resolved)
}
