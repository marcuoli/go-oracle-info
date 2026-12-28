package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/backup"
	"github.com/marcuoli/go-oracle-info/database"
	"github.com/marcuoli/go-oracle-info/dataguard"
	"github.com/marcuoli/go-oracle-info/storage"
)

// RecoveryArea observes the release and transfers the actual native cursor.
//
//oracleinfo:json RecoveryAreaJSON client
func (c *Client) RecoveryArea(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return storage.RecoveryAreaRows(ctx, c.native(), storage.RecoveryAreaOptions{OracleVersion: version})
}

// RecoveryAreaUsage observes the release and transfers the actual native cursor.
//
//oracleinfo:json RecoveryAreaUsageJSON client
func (c *Client) RecoveryAreaUsage(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return storage.RecoveryAreaUsageRows(ctx, c.native(), storage.RecoveryAreaOptions{OracleVersion: version})
}

// RestorePoints observes the release and transfers the actual native cursor.
//
//oracleinfo:json RestorePointsJSON client
func (c *Client) RestorePoints(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return backup.RestorePointsRows(ctx, c.native(), backup.RestorePointsOptions{OracleVersion: version})
}

// DatabaseIncarnations observes the release and transfers the actual native cursor.
//
//oracleinfo:json DatabaseIncarnationsJSON client
func (c *Client) DatabaseIncarnations(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return dataguard.DatabaseIncarnationsRows(ctx, c.native(), version)
}

// StandbyPromotionSCN observes the release and transfers the actual native cursor.
//
//oracleinfo:json StandbyPromotionSCNJSON client
func (c *Client) StandbyPromotionSCN(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return dataguard.StandbyPromotionSCNRows(ctx, c.native(), version)
}

// SessionClock observes the release and transfers the connected session's native clock cursor.
//
//oracleinfo:json SessionClockJSON client
func (c *Client) SessionClock(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return database.SessionClockRows(ctx, c.native(), database.SessionClockOptions{OracleVersion: version})
}

// TimeZone observes the release and transfers the connected endpoint's native DBTIMEZONE cursor.
//
//oracleinfo:json TimeZoneJSON client
func (c *Client) TimeZone(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return database.TimeZoneRows(ctx, c.native(), database.TimeZoneOptions{OracleVersion: version})
}

// TimeZoneFiles observes the release and transfers the actual native cursor.
//
//oracleinfo:json TimeZoneFilesJSON client
func (c *Client) TimeZoneFiles(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return database.TimeZoneFilesRows(ctx, c.native(), database.TimeZoneFilesOptions{OracleVersion: version})
}

// ControlFileAutobackup selects the persisted setting on the admitted scope and
// transfers its actual native cursor to the caller.
//
//oracleinfo:json ControlFileAutobackupJSON client
func (c *Client) ControlFileAutobackup(ctx context.Context, scope backup.AutobackupScope) (*sql.Rows, error) {
	options, err := c.controlFileAutobackupOptions(ctx, scope)
	if err != nil {
		return nil, err
	}
	return backup.ControlFileAutobackupRows(ctx, c.native(), options)
}

func (c *Client) controlFileAutobackupOptions(ctx context.Context, scope backup.AutobackupScope) (backup.ControlFileAutobackupOptions, error) {
	if scope != backup.AutobackupNonCDB && scope != backup.AutobackupCDBRoot {
		return backup.ControlFileAutobackupOptions{}, backup.ErrUnsupportedAutobackupScope
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return backup.ControlFileAutobackupOptions{}, err
	}
	return backup.ControlFileAutobackupOptions{OracleVersion: version, Scope: scope}, nil
}
