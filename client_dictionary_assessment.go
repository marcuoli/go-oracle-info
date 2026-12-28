package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/containers"
	"github.com/marcuoli/go-oracle-info/database"
	"github.com/marcuoli/go-oracle-info/identity"
)

// GlobalName transfers the actual native cursor for the admitted dictionary.
//
//oracleinfo:json GlobalNameJSON client
func (c *Client) GlobalName(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.GlobalNameRows(ctx, c.native(), identity.GlobalNameOptions{OracleVersion: version})
}

// DatabaseProperties transfers the actual native cursor for the admitted dictionary.
//
//oracleinfo:json DatabasePropertiesJSON client
func (c *Client) DatabaseProperties(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return database.PropertiesRows(ctx, c.native(), database.PropertiesOptions{OracleVersion: version})
}

// CDBRegistryComponents transfers the actual native cursor for the admitted dictionary.
//
//oracleinfo:json CDBRegistryComponentsJSON client
func (c *Client) CDBRegistryComponents(ctx context.Context, scope containers.Scope) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return containers.RegistryComponentsRows(ctx, c.native(), containers.RootDictionaryOptions{OracleVersion: version, Scope: scope})
}

// CDBInvalidObjectCounts transfers the actual native cursor for the admitted dictionary.
//
//oracleinfo:json CDBInvalidObjectCountsJSON client
func (c *Client) CDBInvalidObjectCounts(ctx context.Context, scope containers.Scope) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return containers.InvalidObjectCountsRows(ctx, c.native(), containers.RootDictionaryOptions{OracleVersion: version, Scope: scope})
}

// CDBSQLPatchHistory transfers the actual native cursor for the admitted dictionary.
//
//oracleinfo:json CDBSQLPatchHistoryJSON client
func (c *Client) CDBSQLPatchHistory(ctx context.Context, scope containers.Scope) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return containers.SQLPatchHistoryRows(ctx, c.native(), containers.RootDictionaryOptions{OracleVersion: version, Scope: scope})
}

// CDBLegacyAuditTablePlacement returns the native cursor for the admitted root.
//
//oracleinfo:json CDBLegacyAuditTablePlacementJSON client
func (c *Client) CDBLegacyAuditTablePlacement(ctx context.Context, scope containers.Scope) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return containers.LegacyAuditTablePlacementRows(ctx, c.native(), containers.RootDictionaryOptions{OracleVersion: version, Scope: scope})
}
