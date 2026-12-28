package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/parameters"
)

// HiddenCatalogFilter selects fixed-table underscore parameters by exact names
// and/or a literal name substring. Empty selection retains all exposed rows.
type HiddenCatalogFilter = parameters.HiddenCatalogFilter

// HiddenParameterCatalog returns the caller's native session/instance catalog
// cursor after observing the source version. The caller owns Next/Scan/Err/Close
// and budgets. This opt-in fixed-table API never falls back to visible parameters.
//
//oracleinfo:json HiddenParameterCatalogJSON client
func (c *Client) HiddenParameterCatalog(ctx context.Context, filter HiddenCatalogFilter) (*sql.Rows, error) {
	if _, _, err := parameters.HiddenCatalogStatement(parameters.HiddenCatalogOptions{OracleMajor: 11, Filter: filter}); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return parameters.HiddenCatalogRows(ctx, c.native(), parameters.HiddenCatalogOptions{OracleMajor: major, Filter: filter})
}

// HiddenParameterCatalogWithSessionDefault returns the native fixed-table cursor
// with the raw SESSION_IS_DEFAULT column. The caller owns the cursor and budgets.
//
//oracleinfo:json HiddenParameterCatalogWithSessionDefaultJSON client
func (c *Client) HiddenParameterCatalogWithSessionDefault(ctx context.Context, filter HiddenCatalogFilter) (*sql.Rows, error) {
	if _, _, err := parameters.HiddenCatalogWithSessionDefaultStatement(parameters.HiddenCatalogOptions{OracleMajor: 11, Filter: filter}); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return parameters.HiddenCatalogWithSessionDefaultRows(ctx, c.native(), parameters.HiddenCatalogOptions{OracleMajor: major, Filter: filter})
}
