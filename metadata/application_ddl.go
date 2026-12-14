package metadata

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ApplicationKind restricts selected application DDL to schema object types.
type ApplicationKind string

const (
	ApplicationTable       ApplicationKind = "TABLE"
	ApplicationIndex       ApplicationKind = "INDEX"
	ApplicationConstraint  ApplicationKind = "CONSTRAINT"
	ApplicationForeignKey  ApplicationKind = "REF_CONSTRAINT"
	ApplicationView        ApplicationKind = "VIEW"
	ApplicationPackage     ApplicationKind = "PACKAGE_SPEC"
	ApplicationProcedure   ApplicationKind = "PROCEDURE"
	ApplicationFunction    ApplicationKind = "FUNCTION"
	ApplicationPackageBody ApplicationKind = "PACKAGE_BODY"
	ApplicationType        ApplicationKind = "TYPE_SPEC"
	ApplicationTypeBody    ApplicationKind = "TYPE_BODY"
)

// ApplicationOptions selects one caller-approved application object. Owner and
// name are exact dictionary names. Package and type specifications have distinct
// kinds from their bodies. Editioned objects use the caller's connected edition.
// The returned DDL is private, unredacted evidence, which can include literals
// or references from the selected object's own definition.
type ApplicationOptions struct {
	OracleVersion string
	Kind          ApplicationKind
	Owner         string
	Name          string
	MaxDDLBytes   int
}

// ApplicationRequest supplies the caller's SQL reference and result limits.
type ApplicationRequest struct {
	Options   ApplicationOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

func selectApplication(options ApplicationOptions) (selection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return selection{}, ErrUnsupportedVersion
	}
	switch options.Kind {
	case ApplicationTable, ApplicationIndex, ApplicationConstraint, ApplicationForeignKey, ApplicationView,
		ApplicationProcedure, ApplicationFunction, ApplicationPackage, ApplicationPackageBody, ApplicationType, ApplicationTypeBody:
	default:
		return selection{}, ErrInvalidRequest
	}
	if !validMetadataName(options.Owner) || !validMetadataName(options.Name) || options.MaxDDLBytes < 0 {
		return selection{}, ErrInvalidRequest
	}
	switch strings.ToUpper(options.Owner) {
	case "SYS", "SYSTEM", "PUBLIC":
		return selection{}, ErrInvalidRequest
	}
	return buildSelection(Options{
		OracleMajor: major, Kind: Kind(options.Kind), Name: options.Name, Owner: options.Owner, MaxDDLBytes: options.MaxDDLBytes,
	}), nil
}

// ApplicationDDLStatement selects one native CLOB without changing transforms.
func ApplicationDDLStatement(options ApplicationOptions) (string, []any, error) {
	p, err := selectApplication(options)
	return p.sql, p.args, err
}

// DecodeApplicationDDL validates exact identity and complete text length.
// It cannot establish that the source cursor completed.
func DecodeApplicationDDL(result session.Result, options ApplicationOptions) (Result, error) {
	p, err := selectApplication(options)
	if err != nil {
		return Result{}, err
	}
	facts, err := decode(result, p)
	facts.Complete = false
	return facts, err
}

// ReadApplicationDDL captures one selected definition with no successful prefix.
func ReadApplicationDDL(ctx context.Context, reader Reader, request ApplicationRequest) (Result, error) {
	p, err := selectApplication(request.Options)
	if err != nil {
		return Result{}, err
	}
	return readSelected(ctx, reader, p, request.Reference, request.Limits)
}

// ApplicationDDLRows transfers ownership of the actual native CLOB cursor.
func ApplicationDDLRows(ctx context.Context, q rowset.Queryer, options ApplicationOptions) (*sql.Rows, error) {
	p, err := selectApplication(options)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql, p.args...)
}

// ApplicationDDLJSON consumes and validates the complete capture before encoding.
func ApplicationDDLJSON(ctx context.Context, q rowset.Queryer, options ApplicationOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := selectApplication(options)
	if err != nil {
		return nil, err
	}
	return jsonSelected(ctx, q, p, limits)
}
