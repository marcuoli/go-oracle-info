package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/memory"
)

// RedoBufferAllocation observes exact allocated bytes per visible instance.
// Supply a qualified CDB root or non-CDB handle. The caller owns the returned
// native cursor, iteration, errors, deadline, and Close.
//
//oracleinfo:json RedoBufferAllocationJSON client
func (c *Client) RedoBufferAllocation(ctx context.Context, filter memory.InstanceFilter) (*sql.Rows, error) {
	options := memory.RedoBufferAllocationOptions{OracleMajor: 9, Filter: filter}
	if _, _, err := memory.RedoBufferAllocationStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return memory.RedoBufferAllocationRows(ctx, c.native(), options)
}

// PGAAllocation transfers the native cursor for one executing-instance PGA
// observation. The caller owns validation, iteration, terminal errors and Close.
//
//oracleinfo:json PGAAllocationJSON client
func (c *Client) PGAAllocation(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return memory.PGAAllocationRows(ctx, c.native(), memory.PGAAllocationOptions{OracleVersion: version})
}
