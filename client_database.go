package oracleinfo

import (
	"context"
	"database/sql"
	"errors"

	"github.com/marcuoli/go-oracle-info/database"
	"github.com/marcuoli/go-oracle-info/identity"
	"github.com/marcuoli/go-oracle-info/storage"
)

// ErrArchitectureUnavailable rejects an unqualified connected-container scope;
// callers must not substitute CDB-wide data for an unknown or direct PDB source.
var ErrArchitectureUnavailable = errors.New("Oracle connected architecture unavailable")

// DatabaseFiles returns the actual native controlfile data/temp-file cursor.
// The caller owns iteration/Err/Close, scope admission and finite stream budgets.
//
//oracleinfo:json DatabaseFilesJSON client
func (c *Client) DatabaseFiles(ctx context.Context) (*sql.Rows, error) {
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return storage.DatabaseFilesRows(ctx, c.native(), major)
}

// EncryptionCounts returns the actual native count cursor for one independent
// encryption source. Connected architecture selects CDB_ only at the CDB root.
// Zero covers that visible dictionary, not closed/inaccessible containers.
// The caller owns Next/Scan/Err/Close and its admitted OPEN-state privileges.
//
//oracleinfo:json EncryptionCountsJSON client
func (c *Client) EncryptionCounts(ctx context.Context, kind database.EncryptionKind) (*sql.Rows, error) {
	major, root, err := c.encryptionScope(ctx, kind)
	if err != nil {
		return nil, err
	}
	return database.EncryptionRows(ctx, c.native(), database.EncryptionOptions{OracleMajor: major, Root: root, Kind: kind})
}

func (c *Client) encryptionScope(ctx context.Context, kind database.EncryptionKind) (int, bool, error) {
	if _, err := database.EncryptionStatement(database.EncryptionOptions{OracleMajor: 11, Root: false, Kind: kind}); err != nil {
		return 0, false, err
	}
	architecture, err := c.Architecture(ctx)
	if err != nil {
		return 0, false, err
	}
	if architecture.State != identity.Available {
		return 0, false, ErrArchitectureUnavailable
	}
	major, err := identity.Major(architecture.Version.Value)
	if err != nil {
		return 0, false, err
	}
	return major, architecture.Value == identity.CDB, nil
}
