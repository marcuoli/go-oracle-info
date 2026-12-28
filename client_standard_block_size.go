package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/database"
)

// StandardBlockSize transfers the native V$PARAMETER cursor for the admitted database.
//
//oracleinfo:json StandardBlockSizeJSON client
func (c *Client) StandardBlockSize(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return database.StandardBlockSizeRows(ctx, c.native(), database.StandardBlockSizeOptions{OracleVersion: version})
}
