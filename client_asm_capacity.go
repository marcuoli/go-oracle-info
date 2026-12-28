package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/asm"
)

// ASMDiskGroupCapacity transfers the native cursor for the caller-admitted
// database or ASM instance. The role comes from the caller's scope evidence.
//
//oracleinfo:json ASMDiskGroupCapacityJSON client
func (c *Client) ASMDiskGroupCapacity(ctx context.Context, sourceRole asm.SourceRole) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return asm.DiskGroupCapacityRows(ctx, c.native(), asm.DiskGroupCapacityOptions{OracleVersion: version, SourceRole: sourceRole})
}
