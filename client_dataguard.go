package oracleinfo

import (
	"context"
	"database/sql"
	"github.com/marcuoli/go-oracle-info/dataguard"
	"github.com/marcuoli/go-oracle-info/identity"
)

// DataGuardFilter selects visible reporting IDs, without complete RAC inference.
type DataGuardFilter = dataguard.Filter

// DataGuardArchiveProgressOptions admits paired incarnation identity, not a past-date window.
type DataGuardArchiveProgressOptions = dataguard.ArchiveProgressOptions

func (c *Client) dataGuardVersion(ctx context.Context) (string, error) {
	observation, err := c.Version(ctx)
	if err != nil {
		return "", err
	}
	if observation.State != identity.Available {
		return "", ErrVersionUnavailable
	}
	return observation.Value, nil
}

// DataGuardDatabaseContext observes the source version and returns the caller-native cursor.
// Callers own iteration, Err, Close and budgets; observations are not atomic across calls.
//
//oracleinfo:json DataGuardDatabaseContextJSON client
func (c *Client) DataGuardDatabaseContext(ctx context.Context) (*sql.Rows, error) {
	if _, _, err := dataguard.DatabaseContextStatement("19.0.0.0.0"); err != nil {
		return nil, err
	}
	version, err := c.dataGuardVersion(ctx)
	if err != nil {
		return nil, err
	}
	return dataguard.DatabaseContextRows(ctx, c.native(), version)
}

// DataGuardStandbyLogs observes the source version and returns the caller-native cursor.
// Callers own iteration, Err, Close and budgets; observations are not atomic across calls.
//
//oracleinfo:json DataGuardStandbyLogsJSON client
func (c *Client) DataGuardStandbyLogs(ctx context.Context, filter DataGuardFilter) (*sql.Rows, error) {
	if _, _, err := dataguard.StandbyLogsStatement(dataguard.ScopeOptions{OracleVersion: "19.0.0.0.0", Filter: filter}); err != nil {
		return nil, err
	}
	version, err := c.dataGuardVersion(ctx)
	if err != nil {
		return nil, err
	}
	return dataguard.StandbyLogsRows(ctx, c.native(), dataguard.ScopeOptions{OracleVersion: version, Filter: filter})
}

// DataGuardProcesses observes the source version and returns the caller-native cursor.
// Callers own iteration, Err, Close and budgets; observations are not atomic across calls.
//
//oracleinfo:json DataGuardProcessesJSON client
func (c *Client) DataGuardProcesses(ctx context.Context, filter DataGuardFilter) (*sql.Rows, error) {
	if _, _, err := dataguard.ProcessesStatement(dataguard.ScopeOptions{OracleVersion: "19.0.0.0.0", Filter: filter}); err != nil {
		return nil, err
	}
	version, err := c.dataGuardVersion(ctx)
	if err != nil {
		return nil, err
	}
	return dataguard.ProcessesRows(ctx, c.native(), dataguard.ScopeOptions{OracleVersion: version, Filter: filter})
}

// DataGuardRecoveryProgress observes the source version and returns the caller-native cursor.
// Callers own iteration, Err, Close and budgets; observations are not atomic across calls.
//
//oracleinfo:json DataGuardRecoveryProgressJSON client
func (c *Client) DataGuardRecoveryProgress(ctx context.Context, filter DataGuardFilter) (*sql.Rows, error) {
	if _, _, err := dataguard.RecoveryProgressStatement(dataguard.ScopeOptions{OracleVersion: "19.0.0.0.0", Filter: filter}); err != nil {
		return nil, err
	}
	version, err := c.dataGuardVersion(ctx)
	if err != nil {
		return nil, err
	}
	return dataguard.RecoveryProgressRows(ctx, c.native(), dataguard.ScopeOptions{OracleVersion: version, Filter: filter})
}

// DataGuardArchiveGaps observes the source version and returns the caller-native cursor.
// Callers own iteration, Err, Close and budgets; observations are not atomic across calls.
//
//oracleinfo:json DataGuardArchiveGapsJSON client
func (c *Client) DataGuardArchiveGaps(ctx context.Context, filter DataGuardFilter) (*sql.Rows, error) {
	if _, _, err := dataguard.ArchiveGapsStatement(dataguard.ScopeOptions{OracleVersion: "19.0.0.0.0", Filter: filter}); err != nil {
		return nil, err
	}
	version, err := c.dataGuardVersion(ctx)
	if err != nil {
		return nil, err
	}
	return dataguard.ArchiveGapsRows(ctx, c.native(), dataguard.ScopeOptions{OracleVersion: version, Filter: filter})
}

// DataGuardArchiveDestinations observes the source version and returns the caller-native cursor.
// Callers own iteration, Err, Close and budgets; observations are not atomic across calls.
//
//oracleinfo:json DataGuardArchiveDestinationsJSON client
func (c *Client) DataGuardArchiveDestinations(ctx context.Context, filter DataGuardFilter) (*sql.Rows, error) {
	if _, _, err := dataguard.ArchiveDestinationsStatement(dataguard.ScopeOptions{OracleVersion: "19.0.0.0.0", Filter: filter}); err != nil {
		return nil, err
	}
	version, err := c.dataGuardVersion(ctx)
	if err != nil {
		return nil, err
	}
	return dataguard.ArchiveDestinationsRows(ctx, c.native(), dataguard.ScopeOptions{OracleVersion: version, Filter: filter})
}

// DataGuardArchiveDestinationStatus observes the source version and returns the caller-native cursor.
// Callers own iteration, Err, Close and budgets; observations are not atomic across calls.
//
//oracleinfo:json DataGuardArchiveDestinationStatusJSON client
func (c *Client) DataGuardArchiveDestinationStatus(ctx context.Context, filter DataGuardFilter) (*sql.Rows, error) {
	if _, _, err := dataguard.ArchiveDestinationStatusStatement(dataguard.ScopeOptions{OracleVersion: "19.0.0.0.0", Filter: filter}); err != nil {
		return nil, err
	}
	version, err := c.dataGuardVersion(ctx)
	if err != nil {
		return nil, err
	}
	return dataguard.ArchiveDestinationStatusRows(ctx, c.native(), dataguard.ScopeOptions{OracleVersion: version, Filter: filter})
}

// DataGuardArchiveProgress observes the source version and returns the caller-native cursor.
// Callers own iteration, Err, Close and budgets; observations are not atomic across calls.
//
//oracleinfo:json DataGuardArchiveProgressJSON client
func (c *Client) DataGuardArchiveProgress(ctx context.Context, filter DataGuardArchiveProgressOptions) (*sql.Rows, error) {
	if _, _, err := dataguard.ArchiveProgressStatement(dataguard.ArchiveProgressSourceOptions{OracleVersion: "19.0.0.0.0", Filter: filter}); err != nil {
		return nil, err
	}
	version, err := c.dataGuardVersion(ctx)
	if err != nil {
		return nil, err
	}
	return dataguard.ArchiveProgressRows(ctx, c.native(), dataguard.ArchiveProgressSourceOptions{OracleVersion: version, Filter: filter})
}
