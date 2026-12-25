package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/identity"
	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-session/rowset"
)

// CloudIdentity returns the borrowed cursor on a caller-admitted OPEN ADB PDB.
// Its caller owns iteration and Close.
func (c *Client) CloudIdentity(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.CloudIdentityRows(ctx, c.native(), identity.CloudIdentityOptions{OracleVersion: version})
}

// CloudIdentityJSON reads the same source through a separate bounded cursor.
func (c *Client) CloudIdentityJSON(ctx context.Context, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.CloudIdentityJSON(ctx, c.native(), identity.CloudIdentityOptions{OracleVersion: version}, resolved)
}

// CloudIdentityDocument returns the borrowed cursor for the complete
// caller-private document on the caller-admitted OPEN Autonomous PDB.
func (c *Client) CloudIdentityDocument(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.CloudIdentityDocumentRows(ctx, c.native(), identity.CloudIdentityOptions{OracleVersion: version})
}

// CloudIdentityDocumentJSON reads the complete caller-private document through
// a separate bounded cursor.
func (c *Client) CloudIdentityDocumentJSON(ctx context.Context, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.CloudIdentityDocumentJSON(ctx, c.native(), identity.CloudIdentityOptions{OracleVersion: version}, resolved)
}

// TableAccessStats returns the borrowed cursor for application table scans on a caller-admitted OPEN Autonomous Serverless PDB.
// Its caller owns iteration and Close.
func (c *Client) TableAccessStats(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return objects.TableAccessStatsRows(ctx, c.native(), objects.TableAccessStatsOptions{OracleVersion: version})
}

// TableAccessStatsJSON reads the same source through a separate bounded cursor.
func (c *Client) TableAccessStatsJSON(ctx context.Context, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options := objects.TableAccessStatsOptions{OracleVersion: version}
	if resolved.MaxRows == rowset.UnlimitedRows {
		return objects.TableAccessStatsJSONWithLimit(ctx, c.native(), options, rowset.UnlimitedRows, resolved)
	}
	return objects.TableAccessStatsJSON(ctx, c.native(), options, resolved)
}
