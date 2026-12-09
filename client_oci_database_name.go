package oracleinfo

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/identity"
	"github.com/marcuoli/go-oracle-session/rowset"
)

// OCIDatabaseName reads the OCI Database Name on a caller-admitted OPEN ADB PDB.
// It preserves SQL NULL and no row. Naming preference/fallback belongs to callers;
// this property neither replaces internal identifiers nor fetches OCI displayName.
func (c *Client) OCIDatabaseName(ctx context.Context) (identity.Text, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return identity.Text{}, err
	}
	ref, err := propertyReference("oci_database_name", 1)
	if err != nil {
		return identity.Text{}, err
	}
	fact, err := identity.ReadOCIDatabaseName(ctx, nativeIdentityReader{
		queryer: c.native(), limits: rowset.Limits{MaxRows: 2, MaxBytes: 16 << 10},
	}, identity.OCIDatabaseNameRequest{
		Options: identity.OCIDatabaseNameOptions{OracleVersion: version}, Reference: ref,
	})
	if err != nil {
		return identity.Text{}, err
	}
	if len(fact.Rows) == 0 {
		return identity.Text{State: identity.NoRows}, nil
	}
	value := fact.Rows[0].Name
	if value.Null {
		return identity.Text{State: identity.Null}, nil
	}
	return identity.Text{State: identity.Available, Value: value.Text}, nil
}

// OCIDatabaseNameRows returns the caller-native one-column property cursor.
// Its caller owns iteration, Err, Close and finite stream budgets.
func (c *Client) OCIDatabaseNameRows(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.OCIDatabaseNameRows(ctx, c.native(), identity.OCIDatabaseNameOptions{OracleVersion: version})
}

// OCIDatabaseNameJSON reads an independent complete bounded property cursor.
func (c *Client) OCIDatabaseNameJSON(ctx context.Context, limits ...JSONLimits) (json.RawMessage, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return nil, err
	}
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.OCIDatabaseNameJSON(ctx, c.native(), identity.OCIDatabaseNameOptions{OracleVersion: version}, resolved)
}
