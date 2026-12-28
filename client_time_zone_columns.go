package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/objects"
)

// TimeZoneColumns transfers the caller-native inventory cursor.
//
//oracleinfo:json TimeZoneColumnsJSON client
func (c *Client) TimeZoneColumns(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return objects.TimeZoneColumnsRows(ctx, c.native(), objects.TimeZoneColumnsOptions{OracleVersion: version})
}
