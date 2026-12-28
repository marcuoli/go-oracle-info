package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/performance"
)

// TracedSessions returns the caller-native cursor of visible SQL-traced sessions on the instance.
//
//oracleinfo:json TracedSessionsJSON client
func (c *Client) TracedSessions(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return performance.TracedSessionsRows(ctx, c.native(), performance.TracedSessionsOptions{OracleVersion: version})
}
