package objects

import (
	"context"
	"errors"
	"strconv"

	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// DefinitionOptions selects one exact object on the caller's admitted lease.
// ExpectedEdition distinguishes an unchecked edition (nil) from SQL NULL.
// Optional expected ID and container bind an earlier identity observation.
type DefinitionOptions struct {
	OracleVersion, Owner, Name            string
	ExpectedObjectID, ExpectedContainerID string
	ExpectedEdition                       *session.Value
}

// DefinitionIdentity retains the actual object edition and the observing session
// edition separately. The origin is the dictionary row's origin, not its observer.
type DefinitionIdentity struct {
	Owner, Name, ObjectType, ObjectID, Status session.Value
	EditionName, CurrentEdition, Editionable  session.Value
	ContainerID, OriginContainerID            session.Value
}

var (
	// ErrDefinitionOrigin indicates that the selected dictionary row could not
	// establish a definition from the executing container.
	ErrDefinitionOrigin = errors.New("definition origin is outside the executing container")
	// ErrDefinitionEncoding indicates that exact LONG length cannot be checked.
	ErrDefinitionEncoding = errors.New("view definition character set is unsupported")
	// ErrDefinitionKind indicates a view that needs more than a relational body.
	ErrDefinitionKind = errors.New("view definition requires unsupported typed clauses")
)

const definitionColumns = "o.OWNER AS OWNER, o.OBJECT_NAME AS OBJECT_NAME, o.OBJECT_TYPE AS OBJECT_TYPE, " +
	"TO_CHAR(o.OBJECT_ID, 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS OBJECT_ID, " +
	"o.STATUS AS STATUS, o.EDITION_NAME AS EDITION_NAME, SYS_CONTEXT('USERENV', 'CURRENT_EDITION_NAME') AS CURRENT_EDITION, " +
	"o.EDITIONABLE AS EDITIONABLE, SYS_CONTEXT('USERENV', 'CON_ID') AS CON_ID, "

const definitionOwnerBind = "NLSSORT(o.OWNER, 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY') AND " +
	"NLSSORT(o.OBJECT_NAME, 'NLS_SORT=BINARY') = NLSSORT(:2, 'NLS_SORT=BINARY') AND o.SUBOBJECT_NAME IS NULL"

func definitionPlan(o DefinitionOptions, first12Minor uint64, source string, columns ...string) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(o.OracleVersion)
	version, _ := oracleversion.Parse(o.OracleVersion)
	if !ok || major < 12 || major == 12 && version[1] < first12Minor {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	if _, err := QuoteIdentifier(o.Owner); err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	if _, err := QuoteIdentifier(o.Name); err != nil {
		return datasetSelection{}, ErrInvalidRequest
	}
	if o.ExpectedObjectID != "" && !positiveDefinitionID(o.ExpectedObjectID) ||
		o.ExpectedContainerID != "" && !numeric.IsUnsignedInteger(o.ExpectedContainerID) {
		return datasetSelection{}, ErrInvalidRequest
	}
	if s := o.ExpectedEdition; s != nil {
		if s.Null && s.Text != "" {
			return datasetSelection{}, ErrInvalidRequest
		}
		if !s.Null {
			if _, err := QuoteIdentifier(s.Text); err != nil {
				return datasetSelection{}, ErrInvalidRequest
			}
		}
	}
	names := append([]string{"OWNER", "OBJECT_NAME", "OBJECT_TYPE", "OBJECT_ID", "STATUS", "EDITION_NAME", "CURRENT_EDITION", "EDITIONABLE", "CON_ID", "ORIGIN_CON_ID"}, columns...)
	schema := make([]rowset.Column, len(names))
	for i, name := range names {
		schema[i] = rowset.Column{Name: name, Kind: rowset.Text}
	}
	return datasetSelection{args: []any{o.Owner, o.Name}, schema: schema,
		provenance: DatasetProvenance{Source: source, Scope: "selected_object_current_edition_container", Owner: o.Owner, OracleMajor: major}}, nil
}

func positiveDefinitionID(text string) bool {
	n, err := strconv.ParseUint(text, 10, 64)
	return err == nil && n > 0 && numeric.IsUnsignedInteger(text)
}

func decodeDefinitionIdentity(row []session.Value, i map[string]int, o DefinitionOptions, kind string) (DefinitionIdentity, error) {
	id := DefinitionIdentity{
		Owner: row[i["OWNER"]], Name: row[i["OBJECT_NAME"]], ObjectType: row[i["OBJECT_TYPE"]],
		ObjectID: row[i["OBJECT_ID"]], Status: row[i["STATUS"]], EditionName: row[i["EDITION_NAME"]],
		CurrentEdition: row[i["CURRENT_EDITION"]], Editionable: row[i["EDITIONABLE"]],
		ContainerID: row[i["CON_ID"]], OriginContainerID: row[i["ORIGIN_CON_ID"]],
	}
	if id.Owner.Null || id.Owner.Text != o.Owner || id.Name.Null || id.Name.Text != o.Name ||
		id.ObjectType.Null || id.ObjectType.Text != kind || id.ObjectID.Null || !positiveDefinitionID(id.ObjectID.Text) ||
		id.Status.Null || id.Status.Text == "" || id.ContainerID.Null || !numeric.IsUnsignedInteger(id.ContainerID.Text) {
		return DefinitionIdentity{}, ErrInvalidEvidence
	}
	if id.OriginContainerID.Null || id.OriginContainerID.Text != id.ContainerID.Text {
		return DefinitionIdentity{}, ErrDefinitionOrigin
	}
	// An inherited actual edition can differ from the current session edition.
	if o.ExpectedObjectID != "" && id.ObjectID.Text != o.ExpectedObjectID ||
		o.ExpectedContainerID != "" && id.ContainerID.Text != o.ExpectedContainerID ||
		o.ExpectedEdition != nil && id.EditionName != *o.ExpectedEdition {
		return DefinitionIdentity{}, ErrInvalidEvidence
	}
	return id, nil
}

func readDefinitionRows[T any](ctx context.Context, reader Reader, ref reference.Reference, budget rowset.Limits, p datasetSelection, decode func(session.Result) ([]T, error)) ([]T, error) {
	limits, err := rowset.Resolve(budget)
	if err != nil {
		return nil, err
	}
	return readScopedDictionary(ctx, reader, ref, p, func(result session.Result, _ datasetSelection) ([]T, error) {
		if !projection.FitsBufferedLimits(result, limits) {
			return nil, rowset.ErrCapacity
		}
		return decode(result)
	})
}
