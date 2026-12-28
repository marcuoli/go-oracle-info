package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/redo"
)

// RedoClock observes the version then returns the connected-source SYSDATE
// native cursor. The caller owns iteration, one-row admission, Err/Close and
// finite budgets; the civil label implies no timezone or cross-member clock sync.
//
//oracleinfo:json RedoClockJSON client
func (c *Client) RedoClock(ctx context.Context) (*sql.Rows, error) {
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return redo.ClockRows(ctx, c.native(), major)
}
