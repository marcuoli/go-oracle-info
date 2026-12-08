package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json"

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
func (c *Client) ControlFileMembers(ctx context.Context, scope storage.PhysicalFileScope) (*sql.Rows, error) {
	options, err := c.physicalFileOptions(ctx, scope)
	if err != nil {
		return nil, err
	}
	return storage.ControlFileMembersRows(ctx, c.native(), options)
}

// ControlFileMembersJSON reads the same admitted selection through bounded JSON.
func (c *Client) ControlFileMembersJSON(ctx context.Context, scope storage.PhysicalFileScope, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	options, err := c.physicalFileOptions(ctx, scope)
	if err != nil {
		return nil, err
	}
	return storage.ControlFileMembersJSON(ctx, c.native(), options, resolved)
}

// BlockChangeTracking returns a caller-native cursor over block change tracking file metadata.
func (c *Client) BlockChangeTracking(ctx context.Context, scope storage.PhysicalFileScope) (*sql.Rows, error) {
	options, err := c.physicalFileOptions(ctx, scope)
	if err != nil {
		return nil, err
	}
	return storage.BlockChangeTrackingRows(ctx, c.native(), options)
}

// BlockChangeTrackingJSON reads the same admitted selection through bounded JSON.
func (c *Client) BlockChangeTrackingJSON(ctx context.Context, scope storage.PhysicalFileScope, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	options, err := c.physicalFileOptions(ctx, scope)
	if err != nil {
		return nil, err
	}
	return storage.BlockChangeTrackingJSON(ctx, c.native(), options, resolved)
}

// FlashbackLogFiles returns a caller-native cursor over visible flashback log files.
func (c *Client) FlashbackLogFiles(ctx context.Context, scope storage.PhysicalFileScope) (*sql.Rows, error) {
	options, err := c.physicalFileOptions(ctx, scope)
	if err != nil {
		return nil, err
	}
	return storage.FlashbackLogFilesRows(ctx, c.native(), options)
}

// FlashbackLogFilesJSON reads the same admitted selection through bounded JSON.
func (c *Client) FlashbackLogFilesJSON(ctx context.Context, scope storage.PhysicalFileScope, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	options, err := c.physicalFileOptions(ctx, scope)
	if err != nil {
		return nil, err
	}
	return storage.FlashbackLogFilesJSON(ctx, c.native(), options, resolved)
}
