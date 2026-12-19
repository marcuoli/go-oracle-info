// Package platform classifies Oracle database service, hardware family,
// deployment and management from caller-admitted evidence.
package platform

import (
	"math"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/asm"
	"github.com/marcuoli/go-oracle-info/engineeredsystem"
	"github.com/marcuoli/go-oracle-info/engineeredsystem/catalog"
	"github.com/marcuoli/go-oracle-info/identity"
	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-session/session"
)

// Service identifies an observed database service independently of deployment.
type Service string

const (
	// Deprecated: retained for historical findings. Use ManagementCustomer
	// for verified customer operation. Management alone names no service.
	ServiceSelfManaged  Service = "self_managed_database"
	ServiceExadata      Service = "exadata_database_service"
	ServiceAutonomous   Service = "autonomous_database"
	ServiceBaseDatabase Service = "base_database_service"
)

// Hardware identifies a database system family, separate from visible storage.
type Hardware string

const (
	HardwareExadata      Hardware = "exadata"
	HardwareConventional Hardware = "conventional"
	HardwareODA          Hardware = "oracle_database_appliance"
	HardwareSuperCluster Hardware = "oracle_supercluster"
)

// Deployment identifies infrastructure placement without assigning a cloud region.
type Deployment string

const (
	DeploymentOnPremises      Deployment = "on_premises"
	DeploymentCloud           Deployment = "cloud"
	DeploymentCloudAtCustomer Deployment = "cloud_at_customer"
)

// Management describes responsibility for database service operations.
// It does not establish the privileges or duties of an individual account.
type Management string

const (
	ManagementOracle    Management = "oracle_managed"
	ManagementCustomer  Management = "customer_managed"
	ManagementCoManaged Management = "co_managed"
)

// State distinguishes positive evidence, a generic fallback and disagreement.
type State string

const (
	// Deprecated: Unknown is the historical wire state for absent claims.
	// Classify returns Generic for new findings without positive evidence.
	Unknown  State = "unknown"
	Generic  State = "generic"
	Known    State = "known"
	Conflict State = "conflict"
)

// Source identifies the authoritative inventory or existing SDK observation.
type Source string

const (
	SourceCloudIdentity      Source = "cloud_identity"
	SourceCloudService       Source = "cloud_service_and_pdb_open_mode"
	SourceOCIInventory       Source = "oci_inventory"
	SourceApplianceInventory Source = "appliance_inventory"
	SourceSiteInventory      Source = "site_inventory"
	SourceCellType           Source = "cell_type"
	SourceDatafileStorage    Source = "datafile_storage_hardware"
)

// Claim preserves a positive value and its evidence reference. A reference to
// inventory is a caller-supplied, non-secret identifier for the supporting record.
type Claim[T ~string] struct {
	Value     T      `json:"value"`
	Source    Source `json:"source"`
	Reference string `json:"reference"`
}

// Finding carries a supported value when Known. Generic carries the literal
// "generic" without claims. A Conflict keeps the claims and has no value.
// Only Known can attest to a specific platform characteristic.
type Finding[T ~string] struct {
	State  State      `json:"state"`
	Value  T          `json:"value,omitempty"`
	Claims []Claim[T] `json:"claims,omitempty"`
}

// InventoryKind identifies a verified resource kind or a reviewed inventory assertion.
type InventoryKind string

const (
	InventoryCloudVMCluster              InventoryKind = "cloud_vm_cluster"
	InventoryCloudAtCustomerVMCluster    InventoryKind = "cloud_at_customer_vm_cluster"
	InventoryAutonomousCloud             InventoryKind = "autonomous_cloud"
	InventoryAutonomousDatabase          InventoryKind = "autonomous_database"
	InventoryBaseDatabase                InventoryKind = "base_database_service"
	InventoryBaseDatabaseCloud           InventoryKind = "base_database_service_cloud"
	InventoryBaseDatabaseCloudAtCustomer InventoryKind = "base_database_service_cloud_at_customer"
	InventoryAutonomousCloudAtCustomer   InventoryKind = "autonomous_cloud_at_customer"
	InventoryExadataMachine              InventoryKind = "exadata_database_machine"
	InventoryOnPremisesExadata           InventoryKind = "self_managed_on_premises_exadata"
	InventoryOnPremisesConventional      InventoryKind = "self_managed_on_premises_conventional"
	InventoryODA                         InventoryKind = "oracle_database_appliance"
	InventorySuperCluster                InventoryKind = "oracle_supercluster"
)

// InventoryEvidence is a caller-verified record tied to the same target by
// identity. The caller resolves resource/placement links and verifies authority
// and freshness before supplying the exact opaque target ID and record reference.
type InventoryEvidence struct {
	TargetID  string
	Source    Source
	Reference string
	Kind      InventoryKind
}

// InventoryRejection identifies an ignored input by its zero-based position.
type InventoryRejection struct {
	Index  int    `json:"index"`
	Reason string `json:"reason"`
}

// Observations groups same-target evidence from caller-admitted readers and
// inventory. The optional ContainerID is the verified session CON_ID. Zero
// identifies an admitted non-CDB. A nil ID leaves the container unknown. Cloud
// service and PDB open mode must come from the same admitted lease.
type Observations struct {
	TargetID        string
	ContainerID     *uint32
	CloudIdentity   *identity.CloudIdentityResult
	CloudService    *identity.CloudServiceResult
	PDBOpenMode     *identity.PDBOpenModeResult
	Discovery       *engineeredsystem.Report
	VisibleCells    *catalog.VisibleCellCountResult
	DatafileStorage *asm.DatafileStorageHardwareResult
	Inventory       []InventoryEvidence
}

// DiscoveryCoverage preserves independent source coverage and counts. The
// input report retains detailed diagnostics, raw payloads and cell identities.
type DiscoveryCoverage struct {
	Source         engineeredsystem.Source `json:"source"`
	State          engineeredsystem.State  `json:"state"`
	Reason         engineeredsystem.Reason `json:"reason"`
	View           string                  `json:"view"`
	InstanceLocal  bool                    `json:"instance_local"`
	RowsRead       int64                   `json:"rows_read"`
	RowsRetained   int64                   `json:"rows_retained"`
	RowsRejected   int64                   `json:"rows_rejected"`
	OmittedUnknown bool                    `json:"omitted_unknown"`
}

// StorageEvidence describes positive Exadata storage visibility on its source
// scope. This is distinct from database system hardware and deployment.
type StorageEvidence struct {
	Source        Source `json:"source"`
	View          string `json:"view"`
	InstanceLocal bool   `json:"instance_local"`
}

// Classification reports service, hardware family, deployment and management
// independently. A Generic finding makes no claim about any other dimension.
// VisibleCellCount contains a complete exact count when available. A positive
// count alone leaves the cell technology unknown.
type Classification struct {
	Service           Finding[Service]     `json:"service"`
	Hardware          Finding[Hardware]    `json:"hardware"`
	Deployment        Finding[Deployment]  `json:"deployment"`
	Management        Finding[Management]  `json:"management,omitzero"`
	VisibleCellCount  *session.Value       `json:"visible_cell_count,omitempty"`
	Discovery         []DiscoveryCoverage  `json:"discovery,omitempty"`
	ExadataStorage    []StorageEvidence    `json:"exadata_storage,omitempty"`
	RejectedInventory []InventoryRejection `json:"rejected_inventory,omitempty"`
}

// Classify returns provenance-bound findings without collecting new evidence.
// An invalid or missing TargetID admits no observation. Absence and rejected
// evidence never count as negative claims.
func Classify(observations Observations) Classification {
	var services []Claim[Service]
	var hardware []Claim[Hardware]
	var deployments []Claim[Deployment]
	var management []Claim[Management]
	var result Classification

	if validBinding(observations.TargetID) {
		services = autonomousClaims(observations)
		if observations.VisibleCells != nil {
			if value, ok := observations.VisibleCells.CompleteCount(); ok {
				result.VisibleCellCount = &value
			}
		}
		if report := observations.Discovery; report != nil {
			result.Discovery = discoveryCoverage(report.Sources)
			if evidence, ok := exadataCellEvidence(*report); ok {
				result.ExadataStorage = append(result.ExadataStorage, evidence)
			}
		}
		if evidence, ok := datafileStorageEvidence(observations.ContainerID, observations.DatafileStorage); ok {
			result.ExadataStorage = append(result.ExadataStorage, evidence)
		}
	}

	for i, record := range observations.Inventory {
		service, family, deployment, reason := inventoryValues(observations.TargetID, record)
		if reason != "" {
			result.RejectedInventory = append(result.RejectedInventory, InventoryRejection{Index: i, Reason: reason})
			continue
		}
		// Only a validated site record for this target explicitly attests
		// to customer operation. Appliance ownership alone is insufficient.
		if record.Kind == InventoryOnPremisesExadata || record.Kind == InventoryOnPremisesConventional {
			management = append(management, Claim[Management]{Value: ManagementCustomer, Source: record.Source, Reference: record.Reference})
		}
		if service != "" {
			services = append(services, Claim[Service]{Value: service, Source: record.Source, Reference: record.Reference})
		}
		if family != "" {
			hardware = append(hardware, Claim[Hardware]{Value: family, Source: record.Source, Reference: record.Reference})
		}
		if deployment != "" {
			deployments = append(deployments, Claim[Deployment]{Value: deployment, Source: record.Source, Reference: record.Reference})
		}
	}
	// Resolve responsibilities from each admitted service claim. Two
	// services can agree on the operating model even if their names differ.
	for _, claim := range services {
		var owner Management
		switch claim.Value {
		case ServiceAutonomous:
			owner = ManagementOracle
		case ServiceBaseDatabase, ServiceExadata:
			owner = ManagementCoManaged
		default:
			continue
		}
		management = append(management, Claim[Management]{Value: owner, Source: claim.Source, Reference: claim.Reference})
	}
	result.Management = resolve(management)
	result.Service = resolve(services)
	// Confirmed Autonomous Database service supports the Exadata family even
	// when the database exposes no cells. Keep any direct hardware claims so
	// that contradictory inventory remains visible.
	if result.Service.State == Known && result.Service.Value == ServiceAutonomous {
		for _, claim := range result.Service.Claims {
			hardware = append(hardware, Claim[Hardware]{
				Value: HardwareExadata, Source: claim.Source, Reference: claim.Reference,
			})
		}
	}
	result.Hardware = resolve(hardware)
	result.Deployment = resolve(deployments)
	return result
}

func resolve[T ~string](claims []Claim[T]) Finding[T] {
	if len(claims) == 0 {
		return Finding[T]{State: Generic, Value: T(Generic)}
	}
	first := claims[0].Value
	for _, claim := range claims[1:] {
		if claim.Value != first {
			return Finding[T]{State: Conflict, Claims: claims}
		}
	}
	return Finding[T]{State: Known, Value: first, Claims: claims}
}

func validBinding(value string) bool {
	return strings.TrimSpace(value) != "" && utf8.ValidString(value) && !strings.ContainsAny(value, "\x00\r\n")
}

func inventoryValues(target string, record InventoryEvidence) (Service, Hardware, Deployment, string) {
	if !validBinding(target) || target != record.TargetID {
		return "", "", "", "target_mismatch"
	}
	if !validBinding(record.Reference) {
		return "", "", "", "invalid_reference"
	}
	switch record.Source {
	case SourceOCIInventory:
		switch record.Kind {
		case InventoryCloudVMCluster:
			return ServiceExadata, HardwareExadata, DeploymentCloud, ""
		case InventoryCloudAtCustomerVMCluster:
			return ServiceExadata, HardwareExadata, DeploymentCloudAtCustomer, ""
		case InventoryBaseDatabase:
			// A Base Database Service resource alone does not locate its infrastructure.
			return ServiceBaseDatabase, "", "", ""
		case InventoryBaseDatabaseCloud:
			return ServiceBaseDatabase, "", DeploymentCloud, ""
		case InventoryBaseDatabaseCloudAtCustomer:
			return ServiceBaseDatabase, "", DeploymentCloudAtCustomer, ""
		case InventoryAutonomousDatabase:
			return ServiceAutonomous, "", "", ""
		case InventoryAutonomousCloud:
			return ServiceAutonomous, "", DeploymentCloud, ""
		case InventoryAutonomousCloudAtCustomer:
			return ServiceAutonomous, "", DeploymentCloudAtCustomer, ""
		}
	case SourceApplianceInventory, SourceSiteInventory:
		switch record.Kind {
		case InventoryExadataMachine:
			return "", HardwareExadata, "", ""
		case InventoryOnPremisesExadata:
			if record.Source == SourceSiteInventory {
				return "", HardwareExadata, DeploymentOnPremises, ""
			}
		case InventoryOnPremisesConventional:
			if record.Source == SourceSiteInventory {
				return "", HardwareConventional, DeploymentOnPremises, ""
			}
		case InventoryODA:
			return "", HardwareODA, "", ""
		case InventorySuperCluster:
			return "", HardwareSuperCluster, "", ""
		}
	}
	return "", "", "", "unsupported_source_kind"
}

const (
	cloudIdentitySource = "V$PDBS.CLOUD_IDENTITY"
	cloudServiceSource  = "SYS_CONTEXT(USERENV.CLOUD_SERVICE)"
	pdbOpenModeSource   = "V$PDBS+SYS_CONTEXT(USERENV.CON_ID)"
)

func autonomousClaims(observations Observations) []Claim[Service] {
	id := observations.ContainerID
	if id == nil || *id <= 2 || *id > math.MaxInt32 {
		return nil
	}
	var claims []Claim[Service]
	if admittedCloudIdentity(observations) != nil {
		claims = append(claims, Claim[Service]{Value: ServiceAutonomous, Source: SourceCloudIdentity, Reference: cloudIdentitySource})
	}
	service, mode := observations.CloudService, observations.PDBOpenMode
	if service != nil && mode != nil &&
		validIdentitySource(service.Provenance, cloudServiceSource, "executing_session_cloud_service") &&
		validIdentitySource(mode.Provenance, pdbOpenModeSource, "current_session_container_open_mode_lookup") &&
		service.Provenance.OracleMajor == mode.Provenance.OracleMajor &&
		len(service.Rows) == 1 && len(mode.Rows) == 1 &&
		autonomousService(service.Rows[0].Value) && openPDB(mode.Rows[0].OpenMode) {
		claims = append(claims, Claim[Service]{Value: ServiceAutonomous, Source: SourceCloudService, Reference: cloudServiceSource + " / " + pdbOpenModeSource})
	}
	return claims
}

// These are the existing SDK provenance signatures, not new release selectors.
func validIdentitySource(provenance identity.DatasetProvenance, source, scope string) bool {
	return provenance.Complete && provenance.Source == source && provenance.Scope == scope &&
		(provenance.OracleMajor == 19 || provenance.OracleMajor == 21 || provenance.OracleMajor == 23)
}

func admittedCloudIdentity(observations Observations) *identity.CloudIdentityRow {
	id := observations.ContainerID
	cloud := observations.CloudIdentity
	if !validBinding(observations.TargetID) || id == nil || *id <= 2 || *id > math.MaxInt32 ||
		cloud == nil || !validIdentitySource(cloud.Provenance, cloudIdentitySource, "open_current_pdb") ||
		cloud.Provenance.OracleMajor == 21 || len(cloud.Rows) != 1 {
		return nil
	}
	row := &cloud.Rows[0]
	if row.ContainerID.Null || row.ContainerID.Text != strconv.FormatUint(uint64(*id), 10) ||
		!openPDB(row.OpenMode) || !autonomousService(row.CloudService) {
		return nil
	}
	return row
}

func autonomousService(service session.Value) bool {
	return !service.Null && IsAutonomousService(service.Text)
}

func openPDB(mode session.Value) bool {
	return !mode.Null && (mode.Text == "READ WRITE" || mode.Text == "READ ONLY" || mode.Text == "READ ONLY WITH APPLY")
}

func discoveryCoverage(sources []engineeredsystem.Coverage) []DiscoveryCoverage {
	var covered []DiscoveryCoverage
	for _, source := range sources {
		switch source.Source {
		case engineeredsystem.Cells, engineeredsystem.Config, engineeredsystem.ConfigInfo:
			covered = append(covered, DiscoveryCoverage{
				Source: source.Source, State: source.State, Reason: source.Reason, View: source.View,
				InstanceLocal: source.InstanceLocal, RowsRead: source.RowsRead, RowsRetained: source.RowsRetained,
				RowsRejected: source.RowsRejected, OmittedUnknown: source.OmittedUnknown,
			})
		}
	}
	return covered
}

func exadataCellEvidence(report engineeredsystem.Report) (StorageEvidence, bool) {
	var source *engineeredsystem.Coverage
	for i := range report.Sources {
		if report.Sources[i].Source != engineeredsystem.Cells {
			continue
		}
		if source != nil {
			return StorageEvidence{}, false
		}
		source = &report.Sources[i]
	}
	if source == nil || source.State != engineeredsystem.Available || len(report.Cells) == 0 ||
		source.RowsRead != int64(len(report.Cells)) || source.RowsRetained != source.RowsRead ||
		source.RowsRejected != 0 || source.OmittedUnknown ||
		(source.View != "SYS.GV_$CELL" && source.View != "SYS.V_$CELL") ||
		source.InstanceLocal != (source.View == "SYS.V_$CELL") {
		return StorageEvidence{}, false
	}
	// Validate only this source. A failure in a separately read configuration
	// view does not invalidate a successfully observed cell identity.
	cells := engineeredsystem.Report{Cells: report.Cells, Sources: []engineeredsystem.Coverage{*source}}
	if cells.Validate() != nil {
		return StorageEvidence{}, false
	}
	for _, cell := range cells.Cells {
		if cell.InstanceID > 0 && !cell.TypeNull && cell.Type == "EXADATA" {
			return StorageEvidence{Source: SourceCellType, View: source.View, InstanceLocal: source.InstanceLocal}, true
		}
	}
	return StorageEvidence{}, false
}

func datafileStorageEvidence(containerID *uint32, datafiles *asm.DatafileStorageHardwareResult) (StorageEvidence, bool) {
	if containerID == nil || *containerID > 1 || datafiles == nil {
		return StorageEvidence{}, false
	}
	p := datafiles.Provenance
	count := datafiles.ExadataDiskCount
	if !p.Complete || p.Source != "V$ASM_DISK_STAT" || p.Scope != "database_visible_datafile_disk_groups" ||
		p.SourceRole != string(asm.DatabaseInstance) || datafiles.HardwareType != asm.StorageHardwareExadata ||
		count.Null || !numeric.IsUnsignedInteger(count.Text) || strings.TrimLeft(count.Text, "0") == "" {
		return StorageEvidence{}, false
	}
	switch p.OracleMajor {
	case 10, 11, 12, 18, 19, 21, 23:
		return StorageEvidence{Source: SourceDatafileStorage, View: p.Source, InstanceLocal: true}, true
	default:
		return StorageEvidence{}, false
	}
}
