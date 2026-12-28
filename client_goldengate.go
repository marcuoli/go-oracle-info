package oracleinfo

import (
	"context"
	"database/sql"
	"github.com/marcuoli/go-oracle-info/goldengate"
	"github.com/marcuoli/go-oracle-info/identity"
)

func (c *Client) goldenGateVersion(ctx context.Context) (string, error) {
	v, err := c.Version(ctx)
	if err != nil {
		return "", err
	}
	if v.State != identity.Available {
		return "", ErrVersionUnavailable
	}
	return v.Value, nil
}

// GoldenGateCapture returns the actual native cursor after observing the source
// version. Callers own iteration/Err/Close, admission and finite stream budgets.
//
//oracleinfo:json GoldenGateCaptureJSON client
func (c *Client) GoldenGateCapture(ctx context.Context) (*sql.Rows, error) {
	v, err := c.goldenGateVersion(ctx)
	if err != nil {
		return nil, err
	}
	return goldengate.CaptureRows(ctx, c.native(), v)
}

// GoldenGateApplyCoordinators returns the actual native cursor after observing the source
// version. Callers own iteration/Err/Close, admission and finite stream budgets.
//
//oracleinfo:json GoldenGateApplyCoordinatorsJSON client
func (c *Client) GoldenGateApplyCoordinators(ctx context.Context) (*sql.Rows, error) {
	v, err := c.goldenGateVersion(ctx)
	if err != nil {
		return nil, err
	}
	return goldengate.ApplyCoordinatorsRows(ctx, c.native(), v)
}
