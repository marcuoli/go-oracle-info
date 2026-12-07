package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/statistics"
)

// StatisticsGlobalPreferences reads current database-wide optimizer statistics preferences.
// The caller admits the connected scope and owns the returned native cursor.
func (c *Client) StatisticsGlobalPreferences(ctx context.Context, options statistics.GlobalPreferencesOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.GlobalPreferencesRows(ctx, c.native(), options)
}

// StatisticsGlobalPreferencesJSON separately consumes the same selector with bounded JSON.
func (c *Client) StatisticsGlobalPreferencesJSON(ctx context.Context, options statistics.GlobalPreferencesOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.GlobalPreferencesJSON(ctx, c.native(), options, resolved)
}

// StatisticsTablePreferences reads visible explicit statistics preferences for the selected owner and table.
// The caller admits the connected scope and owns the returned native cursor.
func (c *Client) StatisticsTablePreferences(ctx context.Context, options statistics.TablePreferencesOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.TablePreferencesRows(ctx, c.native(), options)
}

// StatisticsTablePreferencesJSON separately consumes the same selector with bounded JSON.
func (c *Client) StatisticsTablePreferencesJSON(ctx context.Context, options statistics.TablePreferencesOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.TablePreferencesJSON(ctx, c.native(), options, resolved)
}

// StatisticsAutomaticCollection reads the standard automatic optimizer statistics configuration.
// The caller admits the connected scope and owns the returned native cursor.
func (c *Client) StatisticsAutomaticCollection(ctx context.Context, options statistics.AutomaticCollectionOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.AutomaticCollectionRows(ctx, c.native(), options)
}

// StatisticsAutomaticCollectionJSON separately consumes the same selector with bounded JSON.
func (c *Client) StatisticsAutomaticCollectionJSON(ctx context.Context, options statistics.AutomaticCollectionOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.AutomaticCollectionJSON(ctx, c.native(), options, resolved)
}

// StatisticsAutomaticExecutions reads a bounded sample of automatic optimizer statistics executions.
// The caller admits the connected scope and owns the returned native cursor.
func (c *Client) StatisticsAutomaticExecutions(ctx context.Context, options statistics.AutomaticExecutionsOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.AutomaticExecutionsRows(ctx, c.native(), options)
}

// StatisticsAutomaticExecutionsJSON separately consumes the same selector with bounded JSON.
func (c *Client) StatisticsAutomaticExecutionsJSON(ctx context.Context, options statistics.AutomaticExecutionsOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.AutomaticExecutionsJSON(ctx, c.native(), options, resolved)
}

// StatisticsHighFrequencyPreferences reads separately admitted high-frequency automatic statistics preferences.
// The caller admits the connected scope and owns the returned native cursor.
func (c *Client) StatisticsHighFrequencyPreferences(ctx context.Context, options statistics.HighFrequencyPreferencesOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.HighFrequencyPreferencesRows(ctx, c.native(), options)
}

// StatisticsHighFrequencyPreferencesJSON separately consumes the same selector with bounded JSON.
func (c *Client) StatisticsHighFrequencyPreferencesJSON(ctx context.Context, options statistics.HighFrequencyPreferencesOptions, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return statistics.HighFrequencyPreferencesJSON(ctx, c.native(), options, resolved)
}
