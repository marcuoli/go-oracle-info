package oracleinfo

import (
	"context"
	"database/sql"
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-info/database"
	"github.com/marcuoli/go-oracle-info/identity"
	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-info/patches"
	"github.com/marcuoli/go-oracle-info/registry"
	"github.com/marcuoli/go-oracle-info/services"
)

// DatabaseInfoOptions explicitly admits the optional procedural-supplemental
// column. The facade independently observes the Oracle release on every call.
type DatabaseInfoOptions struct{ IncludeSupplementalPL bool }

// PatchHistoryOptions explicitly admits BUNDLE_SERIES on this source.
type PatchHistoryOptions struct{ IncludeBundleSeries bool }

// DatabaseNLS returns the caller-native cursor for permanent database NLS parameters.
// Callers own iteration/Err/Close and budgets; no connection ownership transfers.
//
//oracleinfo:json DatabaseNLSJSON client
func (c *Client) DatabaseNLS(ctx context.Context) (*sql.Rows, error) {
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return database.NLSDatabaseRows(ctx, c.native(), major)
}

// DatabaseOptions returns the caller-native cursor for installed option/feature flags, without licensing inference.
// Callers own iteration/Err/Close and budgets; no connection ownership transfers.
//
//oracleinfo:json DatabaseOptionsJSON client
func (c *Client) DatabaseOptions(ctx context.Context) (*sql.Rows, error) {
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return database.OptionsRows(ctx, c.native(), major)
}

// Components returns the caller-native cursor for dictionary components, retaining full version and raw modified text.
// Callers own iteration/Err/Close and budgets; no connection ownership transfers.
//
//oracleinfo:json ComponentsJSON client
func (c *Client) Components(ctx context.Context) (*sql.Rows, error) {
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return registry.ComponentsRows(ctx, c.native(), registry.ComponentsOptions{OracleMajor: major})
}

// Services returns the caller-native cursor for detailed dictionary service metadata, without reachability inference.
// Callers own iteration/Err/Close and budgets; no connection ownership transfers.
//
//oracleinfo:json ServicesJSON client
func (c *Client) Services(ctx context.Context) (*sql.Rows, error) {
	major, includeEdition, err := c.serviceVersion(ctx)
	if err != nil {
		return nil, err
	}
	return services.DefinitionsRows(ctx, c.native(), services.DefinitionsOptions{OracleMajor: major, IncludeEdition: includeEdition})
}

func (c *Client) serviceVersion(ctx context.Context) (int, bool, error) {
	observed, err := c.Version(ctx)
	if err != nil {
		return 0, false, err
	}
	if observed.State != identity.Available {
		return 0, false, ErrVersionUnavailable
	}
	major, err := identity.Major(observed.Value)
	if err != nil {
		return 0, false, err
	}
	if major != 11 {
		return major, major >= 12, nil
	}
	parts := strings.Split(observed.Value, ".")
	if len(parts) != 5 {
		return 0, false, ErrVersionUnavailable
	}
	minor, minorErr := strconv.Atoi(parts[1])
	update, updateErr := strconv.Atoi(parts[2])
	patch, patchErr := strconv.Atoi(parts[3])
	if minorErr != nil || updateErr != nil || patchErr != nil {
		return 0, false, ErrVersionUnavailable
	}
	return major, minor > 2 || (minor == 2 && (update > 0 || patch >= 2)), nil
}

// SessionContext returns the caller-native cursor for observed executing-session client host, OS user and database user.
// Callers own iteration/Err/Close and budgets; no connection ownership transfers.
//
//oracleinfo:json SessionContextJSON client
func (c *Client) SessionContext(ctx context.Context) (*sql.Rows, error) {
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return identity.SessionContextRows(ctx, c.native(), major)
}

// SessionAuthentication returns the borrowed cursor for current session
// authentication and schema context. The caller owns iteration and Close.
//
//oracleinfo:json SessionAuthenticationJSON client
func (c *Client) SessionAuthentication(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.SessionAuthenticationRowsForRelease(ctx, c.native(), version)
}

// SessionServerHost returns the caller-native cursor for the executing session's
// server hostname and instance context.
//
//oracleinfo:json SessionServerHostJSON client
func (c *Client) SessionServerHost(ctx context.Context) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	return identity.SessionServerHostRows(ctx, c.native(), identity.SessionServerHostOptions{OracleVersion: version})
}

// DatabaseInfo returns raw controlfile/logging/SCN properties in a caller-owned
// native cursor. IncludeSupplementalPL is an explicit source-capability admission.
//
//oracleinfo:json DatabaseInfoJSON client
func (c *Client) DatabaseInfo(ctx context.Context, options DatabaseInfoOptions) (*sql.Rows, error) {
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return identity.DatabaseInfoRows(ctx, c.native(), identity.DatabaseInfoOptions{OracleMajor: major, IncludeSupplementalPL: options.IncludeSupplementalPL})
}

// InvalidObjects returns invalid-object identity/status and creation/last-DDL
// civil labels. Empty owners means all dictionary-visible owners.
//
//oracleinfo:json InvalidObjectsJSON client
func (c *Client) InvalidObjects(ctx context.Context, owners []string) (*sql.Rows, error) {
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return objects.InvalidDetailsRows(ctx, c.native(), objects.InvalidDetailsOptions{OracleMajor: major, Owners: owners})
}

// PatchHistory returns documented upgrade/downgrade/patch history. It never reads
// REGISTRY$HISTORY directly and remains distinct from datapatch attempts.
//
//oracleinfo:json PatchHistoryJSON client
func (c *Client) PatchHistory(ctx context.Context, options PatchHistoryOptions) (*sql.Rows, error) {
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return patches.HistoryRows(ctx, c.native(), patches.HistoryOptions{OracleMajor: major, IncludeBundleSeries: options.IncludeBundleSeries})
}

func (c *Client) sqlPatchOptions(ctx context.Context) (patches.SQLPatchOptions, error) {
	observed, err := c.Version(ctx)
	if err != nil {
		return patches.SQLPatchOptions{}, err
	}
	if observed.State != identity.Available {
		return patches.SQLPatchOptions{}, ErrVersionUnavailable
	}
	major, err := identity.Major(observed.Value)
	if err != nil {
		return patches.SQLPatchOptions{}, err
	}
	options := patches.SQLPatchOptions{OracleMajor: major}
	if major == 12 {
		parts := strings.Split(observed.Value, ".")
		if len(parts) < 2 {
			return patches.SQLPatchOptions{}, ErrVersionUnavailable
		}
		options.OracleMinor, err = strconv.Atoi(parts[1])
		if err != nil {
			return patches.SQLPatchOptions{}, ErrVersionUnavailable
		}
	}
	return options, nil
}

// SQLPatches returns datapatch installation attempts. It observes the release to
// select the documented 12.1/12.2/18+ metadata layout without probing failed SQL.
//
//oracleinfo:json SQLPatchesJSON client
func (c *Client) SQLPatches(ctx context.Context) (*sql.Rows, error) {
	options, err := c.sqlPatchOptions(ctx)
	if err != nil {
		return nil, err
	}
	return patches.SQLPatchRows(ctx, c.native(), options)
}
