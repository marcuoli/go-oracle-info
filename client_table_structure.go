package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-info/storage"
)

// TablePartitionDefinitions returns the caller-native cursor for one table partition level.
//
//oracleinfo:json TablePartitionDefinitionsJSON client
func (c *Client) TablePartitionDefinitions(ctx context.Context, options objects.TablePartitionOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.TablePartitionDefinitionsRows(ctx, c.native(), options)
}

// TablePartitionKeys returns the caller-native cursor for one table partition level's ordered keys.
//
//oracleinfo:json TablePartitionKeysJSON client
func (c *Client) TablePartitionKeys(ctx context.Context, options objects.TablePartitionOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.TablePartitionKeysRows(ctx, c.native(), options)
}

// LOBOwnership returns the caller-native cursor for one table's logical LOB ownership.
//
//oracleinfo:json LOBOwnershipJSON client
func (c *Client) LOBOwnership(ctx context.Context, options storage.LOBOwnershipOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return storage.LOBOwnershipRows(ctx, c.native(), options)
}

// LOBOwnershipBatch returns the caller-native cursor for logical LOB ownership across selected tables.
//
//oracleinfo:json LOBOwnershipBatchJSON client
func (c *Client) LOBOwnershipBatch(ctx context.Context, options storage.LOBOwnershipBatchOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return storage.LOBOwnershipBatchRows(ctx, c.native(), options)
}

// ExactCount returns the native cursor for an admitted table or member count.
//
//oracleinfo:json ExactCountJSON client
func (c *Client) ExactCount(ctx context.Context, options objects.ExactCountOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return objects.ExactCountRows(ctx, c.native(), options)
}
