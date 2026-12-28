package oracleinfo

import (
	"context"
	"database/sql"

	"github.com/marcuoli/go-oracle-info/goldengate"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// GoldenGateProcessFilter selects explicit dictionary visibility and exact group
// names. The zero visibility is accessible ALL, never a denied-source fallback.
type GoldenGateProcessFilter struct {
	Visibility goldengate.DictionaryVisibility
	Names      []string
}

func (c *Client) goldenGateProcessOptions(ctx context.Context, f GoldenGateProcessFilter) (goldengate.ProcessOptions, error) {
	if goldengate.ValidateDiscoveryFilter(goldengate.DiscoveryFilter{Extracts: f.Names}) != nil {
		return goldengate.ProcessOptions{}, goldengate.ErrInvalidRequest
	}
	switch f.Visibility {
	case "", goldengate.AccessibleDictionary, goldengate.DatabaseDictionary:
	default:
		return goldengate.ProcessOptions{}, goldengate.ErrInvalidRequest
	}
	version, err := c.goldenGateVersion(ctx)
	return goldengate.ProcessOptions{OracleVersion: version, Visibility: f.Visibility, Names: f.Names}, err
}

// GoldenGateExtracts observes the version and returns the actual native
// integrated Extract identity cursor. Callers own Next/Scan/Err/Close and budgets.
//
//oracleinfo:json GoldenGateExtractsJSON client
func (c *Client) GoldenGateExtracts(ctx context.Context, f GoldenGateProcessFilter) (*sql.Rows, error) {
	o, e := c.goldenGateProcessOptions(ctx, f)
	if e != nil {
		return nil, e
	}
	return goldengate.ExtractsRows(ctx, c.native(), o)
}

// GoldenGateReplicats returns the actual native integrated inbound identity
// cursor. Callers own Next/Scan/Err/Close, source affinity, deadlines and budgets.
//
//oracleinfo:json GoldenGateReplicatsJSON client
func (c *Client) GoldenGateReplicats(ctx context.Context, f GoldenGateProcessFilter) (*sql.Rows, error) {
	o, e := c.goldenGateProcessOptions(ctx, f)
	if e != nil {
		return nil, e
	}
	return goldengate.ReplicatsRows(ctx, c.native(), o)
}

func (c *Client) heartbeatCatalogOptions(ctx context.Context, schema string) (goldengate.HeartbeatCatalogOptions, error) {
	if err := goldengate.ValidateDiscoveryFilter(goldengate.DiscoveryFilter{Schema: schema}); err != nil {
		return goldengate.HeartbeatCatalogOptions{}, err
	}
	v, e := c.goldenGateVersion(ctx)
	return goldengate.HeartbeatCatalogOptions{OracleVersion: v, Schema: schema}, e
}

// GoldenGateHeartbeatCatalog returns accessible candidates and verified source
// tokens over the caller's admitted handle. Schema is optional and never guessed.
// Limits bound collection; no connection or continuing object lease is acquired.
func (c *Client) GoldenGateHeartbeatCatalog(ctx context.Context, schema string, limits ...JSONLimits) (goldengate.HeartbeatCatalogResult, error) {
	resolved, err := jsonLimits(limits)
	if err != nil {
		return goldengate.HeartbeatCatalogResult{}, err
	}
	o, err := c.heartbeatCatalogOptions(ctx, schema)
	if err != nil {
		return goldengate.HeartbeatCatalogResult{}, err
	}
	ref, err := reference.NewReference("go-oracle-info", "goldengate", "heartbeat-catalog", 1)
	if err != nil {
		return goldengate.HeartbeatCatalogResult{}, err
	}
	return goldengate.ReadNativeHeartbeatCatalog(ctx, c.native(), goldengate.HeartbeatCatalogRequest{Options: o, Reference: ref}, resolved)
}

// GoldenGateHeartbeatCatalogRows returns the actual metadata cursor. Callers own
// Next/Scan/Err/Close, source affinity, deadlines and finite streaming budgets.
//
//oracleinfo:json GoldenGateHeartbeatCatalogJSON client
func (c *Client) GoldenGateHeartbeatCatalogRows(ctx context.Context, schema string) (*sql.Rows, error) {
	o, e := c.heartbeatCatalogOptions(ctx, schema)
	if e != nil {
		return nil, e
	}
	return goldengate.HeartbeatCatalogRows(ctx, c.native(), o)
}

// GoldenGateHeartbeats returns the actual cursor for the verified source.
// The caller preserves its endpoint/container affinity and owns iteration/close.
//
//oracleinfo:json GoldenGateHeartbeatsJSON client
func (c *Client) GoldenGateHeartbeats(ctx context.Context, o goldengate.HeartbeatsOptions) (*sql.Rows, error) {
	return goldengate.HeartbeatsRows(ctx, c.native(), o)
}

// GoldenGateHeartbeatLag returns the actual verified-view cursor; callers
// own iteration/Err/Close, endpoint/container affinity, deadlines and budgets.
//
//oracleinfo:json GoldenGateHeartbeatLagJSON client
func (c *Client) GoldenGateHeartbeatLag(ctx context.Context, o goldengate.HeartbeatLagOptions) (*sql.Rows, error) {
	return goldengate.HeartbeatLagRows(ctx, c.native(), o)
}
