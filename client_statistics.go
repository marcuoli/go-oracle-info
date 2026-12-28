package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/statistics"
)

// StatisticsGlobalPreferences reads current database-wide optimizer statistics preferences.
// The caller admits the connected scope and owns the returned native cursor.
//
//oracleinfo:json StatisticsGlobalPreferencesJSON client
func (c *Client) StatisticsGlobalPreferences(ctx context.Context, options statistics.GlobalPreferencesOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.GlobalPreferencesRows(ctx, c.native(), options)
}

// StatisticsTablePreferences reads visible explicit statistics preferences for the selected owner and table.
// The caller admits the connected scope and owns the returned native cursor.
//
//oracleinfo:json StatisticsTablePreferencesJSON client
func (c *Client) StatisticsTablePreferences(ctx context.Context, options statistics.TablePreferencesOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.TablePreferencesRows(ctx, c.native(), options)
}

// StatisticsAutomaticCollection reads the standard automatic optimizer statistics configuration.
// The caller admits the connected scope and owns the returned native cursor.
//
//oracleinfo:json StatisticsAutomaticCollectionJSON client
func (c *Client) StatisticsAutomaticCollection(ctx context.Context, options statistics.AutomaticCollectionOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.AutomaticCollectionRows(ctx, c.native(), options)
}

// StatisticsAutomaticExecutions reads a bounded sample of automatic optimizer statistics executions.
// The caller admits the connected scope and owns the returned native cursor.
//
//oracleinfo:json StatisticsAutomaticExecutionsJSON client
func (c *Client) StatisticsAutomaticExecutions(ctx context.Context, options statistics.AutomaticExecutionsOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.AutomaticExecutionsRows(ctx, c.native(), options)
}

// StatisticsHighFrequencyPreferences reads separately admitted high-frequency automatic statistics preferences.
// The caller admits the connected scope and owns the returned native cursor.
//
//oracleinfo:json StatisticsHighFrequencyPreferencesJSON client
func (c *Client) StatisticsHighFrequencyPreferences(ctx context.Context, options statistics.HighFrequencyPreferencesOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.HighFrequencyPreferencesRows(ctx, c.native(), options)
}
