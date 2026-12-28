package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/storage"
)

func (c *Client) physicalFileOptions(ctx context.Context, scope storage.PhysicalFileScope) (storage.PhysicalFileOptions, error) {
	if scope != storage.PhysicalFileNonCDB && scope != storage.PhysicalFileRoot {
		return storage.PhysicalFileOptions{}, storage.ErrUnsupportedScope
	}
	version, err := c.observedNumericVersion(ctx)
	return storage.PhysicalFileOptions{OracleVersion: version, Scope: scope}, err
}

// ControlFileMembers returns a caller-native cursor over actual control-file members.
//
//oracleinfo:json ControlFileMembersJSON client
func (c *Client) ControlFileMembers(ctx context.Context, scope storage.PhysicalFileScope) (*sql.Rows, error) {
	options, err := c.physicalFileOptions(ctx, scope)
	if err != nil {
		return nil, err
	}
	return storage.ControlFileMembersRows(ctx, c.native(), options)
}

// BlockChangeTracking returns a caller-native cursor over block change tracking file metadata.
//
//oracleinfo:json BlockChangeTrackingJSON client
func (c *Client) BlockChangeTracking(ctx context.Context, scope storage.PhysicalFileScope) (*sql.Rows, error) {
	options, err := c.physicalFileOptions(ctx, scope)
	if err != nil {
		return nil, err
	}
	return storage.BlockChangeTrackingRows(ctx, c.native(), options)
}

// FlashbackLogFiles returns a caller-native cursor over visible flashback log files.
//
//oracleinfo:json FlashbackLogFilesJSON client
func (c *Client) FlashbackLogFiles(ctx context.Context, scope storage.PhysicalFileScope) (*sql.Rows, error) {
	options, err := c.physicalFileOptions(ctx, scope)
	if err != nil {
		return nil, err
	}
	return storage.FlashbackLogFilesRows(ctx, c.native(), options)
}
