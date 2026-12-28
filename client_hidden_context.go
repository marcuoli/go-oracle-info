package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/parameters"
)

// HiddenContextFilter selects raw internal context values independently of the
// leading-underscore catalog. Zero retains default and ordinary-name rows too.
type HiddenContextFilter = parameters.HiddenContextFilter

// HiddenParameterContext returns the actual caller-native X$KSPPCV2 cursor after
// observing the source version. The caller owns Next/Scan/Err/Close, finite stream
// budgets and connected-member affinity. It proves no all-member RAC coverage.
//
//oracleinfo:json HiddenParameterContextJSON client
func (c *Client) HiddenParameterContext(ctx context.Context, filter HiddenContextFilter) (*sql.Rows, error) {
	if _, _, err := parameters.HiddenContextStatement(parameters.HiddenContextOptions{OracleMajor: 11, Filter: filter}); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return parameters.HiddenContextRows(ctx, c.native(), parameters.HiddenContextOptions{OracleMajor: major, Filter: filter})
}
