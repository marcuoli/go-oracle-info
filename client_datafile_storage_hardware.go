package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/asm"
)

// DatafileStorageHardware transfers the native cursor for the connected
// database's ASM datafile-group probe. Use a non-CDB or CDB root connection.
//
//oracleinfo:json DatafileStorageHardwareJSON client
func (c *Client) DatafileStorageHardware(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return asm.DatafileStorageHardwareRows(ctx, c.native(), version)
}
