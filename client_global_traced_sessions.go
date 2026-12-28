package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/performance"
)

// GlobalTracedSessions returns the caller-native cursor of visible traced
// sessions and reporting member witnesses through the admitted connection.
//
//oracleinfo:json GlobalTracedSessionsJSON client
func (c *Client) GlobalTracedSessions(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return performance.GlobalTracedSessionsRows(ctx, c.native(), performance.GlobalTracedSessionsOptions{OracleVersion: version})
}
