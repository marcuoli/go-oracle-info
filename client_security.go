package oracleinfo

import (
	"context"
	"database/sql"
	"github.com/marcuoli/go-oracle-info/dblinks"
	"github.com/marcuoli/go-oracle-info/directories"
	"github.com/marcuoli/go-oracle-info/grants"
	"github.com/marcuoli/go-oracle-info/metadata"
	"github.com/marcuoli/go-oracle-info/networkacl"
	"github.com/marcuoli/go-oracle-info/sequences"
	"github.com/marcuoli/go-oracle-info/sqlplan"
	"github.com/marcuoli/go-oracle-info/triggers"
	"github.com/marcuoli/go-oracle-info/users"
)

// DictionaryFilter selects exact dictionary owners and names. Empty slices keep
// every visible row; the caller owns schema/role/user policy and authorization.
// Grants interpret Names as grantees/roles; baselines interpret Owners as parsing
// schemas and Names as plan names. Users/profiles accept only Names.
type DictionaryFilter struct {
	Owners []string
	Names  []string
}

// Users returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json UsersJSON client
func (c *Client) Users(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := users.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := users.InventoryStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return users.InventoryRows(ctx, c.native(), options)
}

// UserAccountCount returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json UserAccountCountJSON client
func (c *Client) UserAccountCount(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := users.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := users.AccountCountStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return users.AccountCountRows(ctx, c.native(), options)
}

// TableMetadata returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json TableMetadataJSON client
func (c *Client) TableMetadata(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := users.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := users.TableMetadataStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return users.TableMetadataRows(ctx, c.native(), options)
}

// Sequences returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json SequencesJSON client
func (c *Client) Sequences(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := sequences.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := sequences.InventoryStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return sequences.InventoryRows(ctx, c.native(), options)
}

// Directories returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json DirectoriesJSON client
func (c *Client) Directories(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := directories.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := directories.InventoryStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return directories.InventoryRows(ctx, c.native(), options)
}

// DatabaseLinks returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json DatabaseLinksJSON client
func (c *Client) DatabaseLinks(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := dblinks.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := dblinks.InventoryStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return dblinks.InventoryRows(ctx, c.native(), options)
}

// Triggers returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json TriggersJSON client
func (c *Client) Triggers(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := triggers.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := triggers.InventoryStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return triggers.InventoryRows(ctx, c.native(), options)
}

// DirectObjectGrants returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json DirectObjectGrantsJSON client
func (c *Client) DirectObjectGrants(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := grants.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := grants.DirectStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return grants.DirectRows(ctx, c.native(), options)
}

// DirectColumnGrants returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json DirectColumnGrantsJSON client
func (c *Client) DirectColumnGrants(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := grants.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := grants.DirectColumnStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return grants.DirectColumnRows(ctx, c.native(), options)
}

// RoleObjectGrants returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json RoleObjectGrantsJSON client
func (c *Client) RoleObjectGrants(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := grants.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := grants.RoleStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return grants.RoleRows(ctx, c.native(), options)
}

// SQLProfiles returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json SQLProfilesJSON client
func (c *Client) SQLProfiles(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := sqlplan.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := sqlplan.ProfileStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return sqlplan.ProfileRows(ctx, c.native(), options)
}

// SQLPlanBaselines returns the actual caller-native cursor after observed-version
// selection. The caller owns iteration, Err/Close, budgets and session affinity.
//
//oracleinfo:json SQLPlanBaselinesJSON client
func (c *Client) SQLPlanBaselines(ctx context.Context, filter DictionaryFilter) (*sql.Rows, error) {
	options := sqlplan.Options{OracleMajor: 11, Owners: filter.Owners, Names: filter.Names}
	if _, _, err := sqlplan.BaselineStatement(options); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleMajor = major
	return sqlplan.BaselineRows(ctx, c.native(), options)
}

// NetworkACL returns the selected DBA/user host/wallet source's actual native
// cursor. No DBA permission failure falls back to current-user privileges.
//
//oracleinfo:json NetworkACLJSON client
func (c *Client) NetworkACL(ctx context.Context, dataset networkacl.Dataset) (*sql.Rows, error) {
	if _, _, err := networkacl.InventoryStatement(networkacl.Options{OracleMajor: 19, Dataset: dataset}); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	return networkacl.InventoryRows(ctx, c.native(), networkacl.Options{OracleMajor: major, Dataset: dataset})
}

// MetadataOptions selects one supported object and a complete UTF-8 DDL cap.
// Owner is required for a trigger. Zero MaxDDLBytes uses 8MiB.
type MetadataOptions struct {
	Kind        metadata.Kind
	Name        string
	Owner       string
	MaxDDLBytes int
}

// MetadataDDL returns the native CLOB cursor for explicitly selected metadata.
// The caller owns complete CLOB consumption, length/budget checks and Err/Close.
// Captured DDL is evidence only; inherited session transforms remain unchanged.
//
//oracleinfo:json MetadataDDLJSON client
func (c *Client) MetadataDDL(ctx context.Context, options MetadataOptions) (*sql.Rows, error) {
	selected := metadata.Options{OracleMajor: 11, Kind: options.Kind, Name: options.Name, Owner: options.Owner, MaxDDLBytes: options.MaxDDLBytes}
	if _, _, err := metadata.ObjectStatement(selected); err != nil {
		return nil, err
	}
	major, err := c.major(ctx)
	if err != nil {
		return nil, err
	}
	selected.OracleMajor = major
	return metadata.ObjectRows(ctx, c.native(), selected)
}

// SchemaPrivileges returns the caller-native cursor for scoped schema privileges.
//
//oracleinfo:json SchemaPrivilegesJSON client
func (c *Client) SchemaPrivileges(ctx context.Context, options grants.SchemaPrivilegesOptions) (*sql.Rows, error) {
	version, err := c.observedNumericVersion(ctx)
	if err != nil {
		return nil, err
	}
	options.OracleVersion = version
	return grants.SchemaPrivilegesRows(ctx, c.native(), options)
}
