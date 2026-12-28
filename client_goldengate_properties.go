package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"

	"github.com/marcuoli/go-oracle-info/goldengate"
	"github.com/marcuoli/go-oracle-info/internal/wirejson"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// GoldenGate reads database-visible administrator properties. ConfiguredSchema
// remains unavailable: privilege grantees do not establish external GGSCHEMA.
// Calls are independent observations over the caller's admitted handle/scope.
func (c *Client) GoldenGate(ctx context.Context) (goldengate.Properties, error) {
	return c.goldenGateProperties(ctx, rowset.Limits{})
}
func (c *Client) goldenGateProperties(ctx context.Context, limits rowset.Limits) (goldengate.Properties, error) {
	version, err := c.goldenGateVersion(ctx)
	if err != nil {
		return goldengate.Properties{}, err
	}
	ref, err := reference.NewReference("go-oracle-info", "goldengate", "administrators", 1)
	if err != nil {
		return goldengate.Properties{}, err
	}
	return goldengate.ReadNativeProperties(ctx, c.native(), goldengate.Request{OracleVersion: version, Reference: ref}, limits)
}

// GoldenGateJSON independently encodes the complete typed properties. Limits
// bound native collection and the final JSON; no failed prefix is published.
func (c *Client) GoldenGateJSON(ctx context.Context, limits ...JSONLimits) (jsontext.Value, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	facts, err := c.goldenGateProperties(ctx, resolved)
	if err != nil {
		return nil, err
	}
	return wirejson.Bounded(ctx, facts, resolved)
}

// GoldenGateAdministrators returns the actual native administrator cursor.
// Caller owns Next/Scan/Err/Close, affinity, deadlines and finite stream budgets.
//
//oracleinfo:json GoldenGateAdministratorsJSON client
func (c *Client) GoldenGateAdministrators(ctx context.Context) (*sql.Rows, error) {
	version, err := c.goldenGateVersion(ctx)
	if err != nil {
		return nil, err
	}
	return goldengate.AdministratorsRows(ctx, c.native(), version)
}
