package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/performance"
)

// GlobalTracedSessions returns the caller-native cursor of visible traced
// sessions and reporting member witnesses through the admitted connection.
func (c *Client) GlobalTracedSessions(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return performance.GlobalTracedSessionsRows(ctx, c.native(), performance.GlobalTracedSessionsOptions{OracleVersion: version})
}

// GlobalTracedSessionsJSON returns bounded trace rows and member witnesses
// without asserting full RAC visibility.
func (c *Client) GlobalTracedSessionsJSON(ctx context.Context, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return performance.GlobalTracedSessionsJSON(ctx, c.native(), performance.GlobalTracedSessionsOptions{OracleVersion: version}, resolved)
}
