package identity

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// CloudIdentityRow contains the documented cloud metadata visible to the
// current PDB. Every value preserves Oracle text and SQL NULL. The OCIDs,
// tenant and network fields are caller-private.
type CloudIdentityRow struct {
	ContainerID             session.Value
	OpenMode                session.Value
	SessionUser             session.Value
	IsDBA                   session.Value
	NetworkProtocol         session.Value
	CloudService            session.Value
	DatabaseName            session.Value
	DatabaseOCID            session.Value
	TenantOCID              session.Value
	CompartmentOCID         session.Value
	Region                  session.Value
	Infrastructure          session.Value
	Service                 session.Value
	AvailabilityDomain      session.Value
	ComputeModel            session.Value
	ComputeCount            session.Value
	ComputeAutoscaling      session.Value
	StorageAutoscaling      session.Value
	BaseSize                session.Value
	PublicDomain            session.Value
	TenantAccountName       session.Value
	OutboundAddressesJSON   session.Value
	ApplicationsJSON        session.Value
	AutonomousDataGuardJSON session.Value
}

// CloudIdentityOptions supplies the observed release of a caller-admitted
// OPEN Autonomous Database PDB.
type CloudIdentityOptions struct{ OracleVersion string }

// CloudIdentityRequest supplies the scope and caller-owned SQL reference.
type CloudIdentityRequest struct {
	Options   CloudIdentityOptions
	Reference reference.Reference
}

// CloudIdentityResult keeps no row distinct from a visible row with NULL
// fields. Provenance.Complete describes transport completion, not field presence.
type CloudIdentityResult struct {
	Provenance DatasetProvenance
	Rows       []CloudIdentityRow
}

const cloudIdentityDatabaseNameColumn = `JSON_VALUE(p.CLOUD_IDENTITY, '$.DATABASE_NAME') AS DATABASE_NAME`

const cloudIdentityCurrentPDB = `FROM SYS.V_$PDBS p
WHERE p.CON_ID = TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID')) AND p.CON_ID > 2
  AND p.OPEN_MODE IN ('READ WRITE', 'READ ONLY', 'READ ONLY WITH APPLY')
  AND SYS_CONTEXT('USERENV','CLOUD_SERVICE') IN ('DWCS', 'OLTP', 'JDCS')`

const cloudIdentityProjection = `SELECT TO_CHAR(p.CON_ID,'TM9') AS CON_ID,
       p.OPEN_MODE AS OPEN_MODE,
       SYS_CONTEXT('USERENV','SESSION_USER') AS SESSION_USER,
       SYS_CONTEXT('USERENV','ISDBA') AS ISDBA,
       SYS_CONTEXT('USERENV','NETWORK_PROTOCOL') AS NETWORK_PROTOCOL,
       SYS_CONTEXT('USERENV','CLOUD_SERVICE') AS CLOUD_SERVICE,
       ` + cloudIdentityDatabaseNameColumn + `,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.DATABASE_OCID') AS DATABASE_OCID,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.TENANT_OCID') AS TENANT_OCID,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.COMPARTMENT_OCID') AS COMPARTMENT_OCID,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.REGION') AS REGION,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.INFRASTRUCTURE') AS INFRASTRUCTURE,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.SERVICE') AS SERVICE,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.AVAILABILITY_DOMAIN') AS AVAILABILITY_DOMAIN,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.COMPUTE_MODEL') AS COMPUTE_MODEL,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.COMPUTE_COUNT') AS COMPUTE_COUNT,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.COMPUTE_AUTOSCALING') AS COMPUTE_AUTOSCALING,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.AUTOSCALABLE_STORAGE') AS AUTOSCALABLE_STORAGE,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.BASE_SIZE') AS BASE_SIZE,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.PUBLIC_DOMAIN_NAME') AS PUBLIC_DOMAIN_NAME,
       JSON_VALUE(p.CLOUD_IDENTITY, '$.TENANT_ACCOUNT_NAME') AS TENANT_ACCOUNT_NAME,
       JSON_QUERY(p.CLOUD_IDENTITY, '$.OUTBOUND_IP_ADDRESS') AS OUTBOUND_IP_ADDRESS,
       JSON_QUERY(p.CLOUD_IDENTITY, '$.APPLICATIONS') AS APPLICATIONS,
       JSON_QUERY(p.CLOUD_IDENTITY, '$.AUTONOMOUS_DATA_GUARD') AS AUTONOMOUS_DATA_GUARD`

const cloudIdentitySQL = cloudIdentityProjection + "\n" + cloudIdentityCurrentPDB

func cloudIdentityPlan(options CloudIdentityOptions) (datasetSelection, error) {
	major, ok := oracleversion.AutonomousServiceMajor(options.OracleVersion)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	return datasetSelection{
		sql: cloudIdentitySQL,
		schema: []rowset.Column{
			{Name: "CON_ID", Kind: rowset.Text},
			{Name: "OPEN_MODE", Kind: rowset.Text},
			{Name: "SESSION_USER", Kind: rowset.Text},
			{Name: "ISDBA", Kind: rowset.Text},
			{Name: "NETWORK_PROTOCOL", Kind: rowset.Text},
			{Name: "CLOUD_SERVICE", Kind: rowset.Text},
			{Name: "DATABASE_NAME", Kind: rowset.Text},
			{Name: "DATABASE_OCID", Kind: rowset.Text},
			{Name: "TENANT_OCID", Kind: rowset.Text},
			{Name: "COMPARTMENT_OCID", Kind: rowset.Text},
			{Name: "REGION", Kind: rowset.Text},
			{Name: "INFRASTRUCTURE", Kind: rowset.Text},
			{Name: "SERVICE", Kind: rowset.Text},
			{Name: "AVAILABILITY_DOMAIN", Kind: rowset.Text},
			{Name: "COMPUTE_MODEL", Kind: rowset.Text},
			{Name: "COMPUTE_COUNT", Kind: rowset.Text},
			{Name: "COMPUTE_AUTOSCALING", Kind: rowset.Text},
			{Name: "AUTOSCALABLE_STORAGE", Kind: rowset.Text},
			{Name: "BASE_SIZE", Kind: rowset.Text},
			{Name: "PUBLIC_DOMAIN_NAME", Kind: rowset.Text},
			{Name: "TENANT_ACCOUNT_NAME", Kind: rowset.Text},
			{Name: "OUTBOUND_IP_ADDRESS", Kind: rowset.Text},
			{Name: "APPLICATIONS", Kind: rowset.Text},
			{Name: "AUTONOMOUS_DATA_GUARD", Kind: rowset.Text},
		},
		provenance: DatasetProvenance{Source: "V$PDBS.CLOUD_IDENTITY", OracleMajor: major, Scope: "open_current_pdb"},
	}, nil
}

// CloudIdentityStatement selects the bounded current-PDB projection.
func CloudIdentityStatement(options CloudIdentityOptions) (string, []any, error) {
	p, err := cloudIdentityPlan(options)
	return p.sql, p.args, err
}

// DecodeCloudIdentity validates the complete result shape and preserves raw values.
func DecodeCloudIdentity(result session.Result, options CloudIdentityOptions) (CloudIdentityResult, error) {
	p, err := cloudIdentityPlan(options)
	if err != nil {
		return CloudIdentityResult{}, err
	}
	return decodeCloudIdentity(result, p)
}

func decodeCloudIdentity(result session.Result, p datasetSelection) (CloudIdentityResult, error) {
	index, err := datasetColumns(result, p, "CON_ID")
	if err != nil {
		return CloudIdentityResult{}, err
	}
	return decodeCloudIdentityRows(result, p.provenance, index)
}

func decodeCloudIdentityRows(result session.Result, provenance DatasetProvenance, index map[string]int) (CloudIdentityResult, error) {
	if len(result.Rows) > 1 {
		return CloudIdentityResult{}, ErrInvalidEvidence
	}
	out := CloudIdentityResult{Provenance: provenance, Rows: make([]CloudIdentityRow, 0, len(result.Rows))}
	for _, row := range result.Rows {
		id := row[index["CON_ID"]]
		conID, err := strconv.ParseInt(id.Text, 10, 32)
		mode := row[index["OPEN_MODE"]]
		if id.Null || err != nil || conID <= 2 || strconv.FormatInt(conID, 10) != id.Text ||
			mode.Null || (mode.Text != "READ WRITE" && mode.Text != "READ ONLY" && mode.Text != "READ ONLY WITH APPLY") {
			return CloudIdentityResult{}, ErrInvalidEvidence
		}
		out.Rows = append(out.Rows, CloudIdentityRow{
			ContainerID:             row[index["CON_ID"]],
			OpenMode:                row[index["OPEN_MODE"]],
			SessionUser:             row[index["SESSION_USER"]],
			IsDBA:                   row[index["ISDBA"]],
			NetworkProtocol:         row[index["NETWORK_PROTOCOL"]],
			CloudService:            row[index["CLOUD_SERVICE"]],
			DatabaseName:            row[index["DATABASE_NAME"]],
			DatabaseOCID:            row[index["DATABASE_OCID"]],
			TenantOCID:              row[index["TENANT_OCID"]],
			CompartmentOCID:         row[index["COMPARTMENT_OCID"]],
			Region:                  row[index["REGION"]],
			Infrastructure:          row[index["INFRASTRUCTURE"]],
			Service:                 row[index["SERVICE"]],
			AvailabilityDomain:      row[index["AVAILABILITY_DOMAIN"]],
			ComputeModel:            row[index["COMPUTE_MODEL"]],
			ComputeCount:            row[index["COMPUTE_COUNT"]],
			ComputeAutoscaling:      row[index["COMPUTE_AUTOSCALING"]],
			StorageAutoscaling:      row[index["AUTOSCALABLE_STORAGE"]],
			BaseSize:                row[index["BASE_SIZE"]],
			PublicDomain:            row[index["PUBLIC_DOMAIN_NAME"]],
			TenantAccountName:       row[index["TENANT_ACCOUNT_NAME"]],
			OutboundAddressesJSON:   row[index["OUTBOUND_IP_ADDRESS"]],
			ApplicationsJSON:        row[index["APPLICATIONS"]],
			AutonomousDataGuardJSON: row[index["AUTONOMOUS_DATA_GUARD"]],
		})
	}
	return out, nil
}

// ReadCloudIdentity executes once through the caller-admitted complete reader.
func ReadCloudIdentity(ctx context.Context, reader Reader, request CloudIdentityRequest) (CloudIdentityResult, error) {
	p, err := cloudIdentityPlan(request.Options)
	if err != nil {
		return CloudIdentityResult{}, err
	}
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
		return CloudIdentityResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return CloudIdentityResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return CloudIdentityResult{}, err
	}
	facts, err := decodeCloudIdentity(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return CloudIdentityResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// CloudIdentityRows returns the actual caller-owned cursor for the same SQL.
func CloudIdentityRows(ctx context.Context, q rowset.Queryer, options CloudIdentityOptions) (*sql.Rows, error) {
	p, err := cloudIdentityPlan(options)
	if err != nil {
		return nil, err
	}
	r, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return r, nil
}

// CloudIdentityJSON owns a separate bounded cursor and publishes only after
// successful validation, iteration and close.
func CloudIdentityJSON(ctx context.Context, q rowset.Queryer, options CloudIdentityOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := cloudIdentityPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(r session.Result) error { _, err := decodeCloudIdentity(r, p); return err })
}
