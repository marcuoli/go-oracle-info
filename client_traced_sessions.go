package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/performance"
)

// TracedSessions returns the caller-native cursor of visible SQL-traced sessions on the instance.
func (c *Client) TracedSessions(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return performance.TracedSessionsRows(ctx, c.native(), performance.TracedSessionsOptions{OracleVersion: version})
}

// TracedSessionsJSON returns a bounded observation of SQL-traced sessions on the instance.
func (c *Client) TracedSessionsJSON(ctx context.Context, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return performance.TracedSessionsJSON(ctx, c.native(), performance.TracedSessionsOptions{OracleVersion: version}, resolved)
}
