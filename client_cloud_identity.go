package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"

	"github.com/marcuoli/go-oracle-info/identity"
	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-session/rowset"
)

// CloudIdentity returns the borrowed cursor on a caller-admitted OPEN ADB PDB.
// Its caller owns iteration and Close.
//
//oracleinfo:json CloudIdentityJSON client
func (c *Client) CloudIdentity(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.CloudIdentityRows(ctx, c.native(), identity.CloudIdentityOptions{OracleVersion: version})
}

// CloudIdentityDocument returns the borrowed cursor for the complete
// caller-private document on the caller-admitted OPEN Autonomous PDB.
//
//oracleinfo:json CloudIdentityDocumentJSON client
func (c *Client) CloudIdentityDocument(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.CloudIdentityDocumentRows(ctx, c.native(), identity.CloudIdentityOptions{OracleVersion: version})
}

// TableAccessStats returns the borrowed cursor for application table scans on a caller-admitted OPEN Autonomous Serverless PDB.
// Its caller owns iteration and Close.
//
//oracleinfo:json TableAccessStatsJSON client encodeTableAccessStatsJSON
func (c *Client) TableAccessStats(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return objects.TableAccessStatsRows(ctx, c.native(), objects.TableAccessStatsOptions{OracleVersion: version})
}

func encodeTableAccessStatsJSON(ctx context.Context, q rowset.Queryer, options objects.TableAccessStatsOptions, resolved JSONLimits) (jsontext.Value, error) {
	if resolved.MaxRows == rowset.UnlimitedRows {
		return objects.TableAccessStatsJSONWithLimit(ctx, q, options, rowset.UnlimitedRows, resolved)
	}
	return objects.TableAccessStatsJSON(ctx, q, options, resolved)
}
