package platform_test

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"slices"
	"testing"

	"github.com/marcuoli/go-oracle-info/asm"
	"github.com/marcuoli/go-oracle-info/engineeredsystem"
	"github.com/marcuoli/go-oracle-info/engineeredsystem/catalog"
	"github.com/marcuoli/go-oracle-info/identity"
	"github.com/marcuoli/go-oracle-info/platform"
	"github.com/marcuoli/go-oracle-session/session"
)

const target = "admitted-db"

func TestInventoryMapsOnlyDocumentedDimensions(t *testing.T) {
	for _, tc := range []struct {
		source     platform.Source
		kind       platform.InventoryKind
		service    platform.Service
		hardware   platform.Hardware
		deployment platform.Deployment
		management platform.Management
	}{
		{platform.SourceSiteInventory, platform.InventoryOnPremisesExadata, "", platform.HardwareExadata, platform.DeploymentOnPremises, platform.ManagementCustomer},
		{platform.SourceSiteInventory, platform.InventoryOnPremisesConventional, "", platform.HardwareConventional, platform.DeploymentOnPremises, platform.ManagementCustomer},
		{platform.SourceOCIInventory, platform.InventoryBaseDatabase, platform.ServiceBaseDatabase, "", "", platform.ManagementCoManaged},
		{platform.SourceOCIInventory, platform.InventoryBaseDatabaseCloud, platform.ServiceBaseDatabase, "", platform.DeploymentCloud, platform.ManagementCoManaged},
		{platform.SourceOCIInventory, platform.InventoryBaseDatabaseCloudAtCustomer, platform.ServiceBaseDatabase, "", platform.DeploymentCloudAtCustomer, platform.ManagementCoManaged},
		{platform.SourceOCIInventory, platform.InventoryAutonomousDatabase, platform.ServiceAutonomous, platform.HardwareExadata, "", platform.ManagementOracle},
		{platform.SourceOCIInventory, platform.InventoryCloudAtCustomerVMCluster, platform.ServiceExadata, platform.HardwareExadata, platform.DeploymentCloudAtCustomer, platform.ManagementCoManaged},
		{platform.SourceOCIInventory, platform.InventoryCloudVMCluster, platform.ServiceExadata, platform.HardwareExadata, platform.DeploymentCloud, platform.ManagementCoManaged},
		{platform.SourceApplianceInventory, platform.InventoryODA, "", platform.HardwareODA, "", ""},
		{platform.SourceApplianceInventory, platform.InventorySuperCluster, "", platform.HardwareSuperCluster, "", ""},
		{platform.SourceApplianceInventory, platform.InventoryExadataMachine, "", platform.HardwareExadata, "", ""},
		{platform.SourceOCIInventory, platform.InventoryAutonomousCloud, platform.ServiceAutonomous, platform.HardwareExadata, platform.DeploymentCloud, platform.ManagementOracle},
		{platform.SourceOCIInventory, platform.InventoryAutonomousCloudAtCustomer, platform.ServiceAutonomous, platform.HardwareExadata, platform.DeploymentCloudAtCustomer, platform.ManagementOracle},
	} {
		t.Run(string(tc.kind), func(t *testing.T) {
			record := inventory(tc.source, tc.kind, "inventory-record")
			got := platform.Classify(platform.Observations{TargetID: target, Inventory: []platform.InventoryEvidence{record}})
			checkFinding(t, got.Service, tc.service, record)
			checkFinding(t, got.Hardware, tc.hardware, record)
			checkFinding(t, got.Deployment, tc.deployment, record)
			checkFinding(t, got.Management, tc.management, record)
			if len(got.RejectedInventory) != 0 || len(got.ExadataStorage) != 0 || got.VisibleCellCount != nil {
				t.Fatalf("classification invented visibility or rejected a valid record: %+v", got)
			}
		})
	}
}

func TestInventoryRejectsUnboundClaimsAndKeepsConflicts(t *testing.T) {
	wrongTarget := inventory(platform.SourceOCIInventory, platform.InventoryCloudVMCluster, "wrong-target")
	wrongTarget.TargetID = "Admitted-db"
	got := platform.Classify(platform.Observations{
		TargetID: target,
		Inventory: []platform.InventoryEvidence{
			wrongTarget,
			inventory(platform.SourceApplianceInventory, platform.InventoryOnPremisesExadata, "machine-alone"),
			inventory(platform.SourceSiteInventory, platform.InventoryODA, " "),
			inventory(platform.SourceOCIInventory, platform.InventoryKind("EXADATA CLOUD"), "display-name"),
			inventory(platform.SourceOCIInventory, platform.InventoryCloudVMCluster, "cloud-cluster"),
			inventory(platform.SourceOCIInventory, platform.InventoryCloudAtCustomerVMCluster, "customer-cluster"),
			inventory(platform.SourceApplianceInventory, platform.InventorySuperCluster, "rack-inventory"),
		},
	})
	wantRejected := []platform.InventoryRejection{
		{Index: 0, Reason: "target_mismatch"},
		{Index: 1, Reason: "unsupported_source_kind"},
		{Index: 2, Reason: "invalid_reference"},
		{Index: 3, Reason: "unsupported_source_kind"},
	}
	if !slices.Equal(got.RejectedInventory, wantRejected) {
		t.Fatalf("rejections = %+v", got.RejectedInventory)
	}
	if got.Service.State != platform.Known || got.Service.Value != platform.ServiceExadata || len(got.Service.Claims) != 2 {
		t.Fatalf("independent service = %+v", got.Service)
	}
	if got.Hardware.State != platform.Conflict || got.Hardware.Value != "" || len(got.Hardware.Claims) != 3 ||
		got.Hardware.Claims[2].Reference != "rack-inventory" {
		t.Fatalf("hardware conflict lost a claim: %+v", got.Hardware)
	}
	if got.Deployment.State != platform.Conflict || got.Deployment.Value != "" || len(got.Deployment.Claims) != 2 {
		t.Fatalf("deployment conflict = %+v", got.Deployment)
	}
}

func inventory(source platform.Source, kind platform.InventoryKind, ref string) platform.InventoryEvidence {
	return platform.InventoryEvidence{TargetID: target, Source: source, Kind: kind, Reference: ref}
}

func checkFinding[T ~string](t *testing.T, got platform.Finding[T], want T, record platform.InventoryEvidence) {
	t.Helper()
	if want == "" {
		if got.State != platform.Generic || got.Value != "generic" || len(got.Claims) != 0 {
			t.Fatalf("unexpected finding: %+v", got)
		}
		return
	}
	if got.State != platform.Known || got.Value != want || len(got.Claims) != 1 ||
		got.Claims[0] != (platform.Claim[T]{Value: want, Source: record.Source, Reference: record.Reference}) {
		t.Fatalf("finding = %+v, want %q from %+v", got, want, record)
	}
}

func TestAutonomousEvidenceSourcesAreIndependent(t *testing.T) {
	container := uint32(77)
	identityResult := identity.CloudIdentityResult{
		Provenance: identity.DatasetProvenance{Source: "V$PDBS.CLOUD_IDENTITY", Scope: "open_current_pdb", OracleMajor: 23, Complete: true},
		Rows: []identity.CloudIdentityRow{{
			ContainerID: session.Value{Text: "77"}, OpenMode: session.Value{Text: "READ WRITE"},
			CloudService: session.Value{Text: "OLTP"}, Infrastructure: session.Value{Text: "Dedicated"},
		}},
	}
	serviceResult, err := identity.DecodeCloudService(session.Result{
		Columns: []string{"CLOUD_SERVICE"}, Rows: [][]session.Value{{{Text: "OLTP"}}},
	}, identity.CloudServiceOptions{OracleMajor: 23})
	if err != nil {
		t.Fatal(err)
	}
	serviceResult.Provenance.Complete = true
	modeResult, err := identity.DecodePDBOpenMode(session.Result{
		Columns: []string{"OPEN_MODE"}, Rows: [][]session.Value{{{Text: "READ ONLY WITH APPLY"}}},
	}, identity.PDBOpenModeOptions{OracleMajor: 23})
	if err != nil {
		t.Fatal(err)
	}
	modeResult.Provenance.Complete = true

	visible, err := catalog.DecodeVisibleCellCount(session.Result{
		Columns: []string{"VALUE"}, Rows: [][]session.Value{{{Text: "0"}}},
	}, catalog.VisibleCellCountOptions{OracleMajor: 23})
	if err != nil {
		t.Fatal(err)
	}
	visible.Provenance.Complete = true
	observations := platform.Observations{
		TargetID: target, ContainerID: &container, CloudIdentity: &identityResult, VisibleCells: &visible,
	}
	got := platform.Classify(observations)
	if got.Service.State != platform.Known || got.Service.Value != platform.ServiceAutonomous ||
		len(got.Service.Claims) != 1 || got.Service.Claims[0].Source != platform.SourceCloudIdentity ||
		got.Deployment.State != platform.Generic || len(got.ExadataStorage) != 0 ||
		got.VisibleCellCount == nil || got.VisibleCellCount.Null || got.VisibleCellCount.Text != "0" {
		t.Fatalf("rich ADB identity = %+v", got)
	}
	checkAutonomousHardwareClaims(t, got)

	// An independently completed singleton source still proves service when
	// the richer view was denied, incomplete or empty.
	observations.CloudService, observations.PDBOpenMode = &serviceResult, &modeResult
	got = platform.Classify(observations)
	if len(got.Service.Claims) != 2 || got.Service.Claims[1].Source != platform.SourceCloudService {
		t.Fatalf("sibling completion lost a source: %+v", got.Service)
	}
	checkAutonomousHardwareClaims(t, got)
	identityResult.Provenance.Complete = false
	got = platform.Classify(observations)
	if got.Service.State != platform.Known || got.Service.Value != platform.ServiceAutonomous ||
		len(got.Service.Claims) != 1 || got.Service.Claims[0].Source != platform.SourceCloudService ||
		got.Deployment.State != platform.Generic {
		t.Fatalf("independent ADB evidence = %+v", got)
	}
	checkAutonomousHardwareClaims(t, got)

	for _, tc := range []struct {
		name string
		edit func(*platform.Observations, *identity.CloudServiceResult, *identity.PDBOpenModeResult)
	}{
		{"no target binding", func(o *platform.Observations, _ *identity.CloudServiceResult, _ *identity.PDBOpenModeResult) {
			o.TargetID = ""
		}},
		{"no open evidence", func(o *platform.Observations, _ *identity.CloudServiceResult, _ *identity.PDBOpenModeResult) {
			o.PDBOpenMode = nil
		}},
		{"container seed", func(o *platform.Observations, _ *identity.CloudServiceResult, _ *identity.PDBOpenModeResult) {
			id := uint32(2)
			o.ContainerID = &id
		}},
		{"mounted", func(_ *platform.Observations, _ *identity.CloudServiceResult, m *identity.PDBOpenModeResult) {
			m.Rows = []identity.PDBOpenModeRow{{OpenMode: session.Value{Text: "MOUNTED"}}}
		}},
		{"incomplete service", func(_ *platform.Observations, s *identity.CloudServiceResult, _ *identity.PDBOpenModeResult) {
			s.Provenance.Complete = false
		}},
		{"NULL service", func(_ *platform.Observations, s *identity.CloudServiceResult, _ *identity.PDBOpenModeResult) {
			s.Rows = []identity.CloudServiceRow{{Value: session.Value{Null: true}}}
		}},
		{"different source release", func(_ *platform.Observations, _ *identity.CloudServiceResult, m *identity.PDBOpenModeResult) {
			m.Provenance.OracleMajor = 19
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o, s, m := observations, serviceResult, modeResult
			o.CloudService, o.PDBOpenMode = &s, &m
			tc.edit(&o, &s, &m)
			if got := platform.Classify(o); got.Service.State != platform.Generic || got.Hardware.State != platform.Generic {
				t.Fatalf("unqualified ADB evidence became known: %+v", got)
			}
		})
	}
	observations.CloudService, observations.PDBOpenMode = nil, nil
	identityResult.Provenance.Complete = true
	wrongContainer := uint32(78)
	observations.ContainerID = &wrongContainer
	if got := platform.Classify(observations); got.Service.State != platform.Generic || got.Hardware.State != platform.Generic {
		t.Fatalf("foreign CloudIdentity container became known: %+v", got)
	}
}

func checkAutonomousHardwareClaims(t *testing.T, got platform.Classification) {
	t.Helper()
	if got.Hardware.State != platform.Known || got.Hardware.Value != platform.HardwareExadata ||
		len(got.Hardware.Claims) != len(got.Service.Claims) {
		t.Fatalf("missing hardware claims for Autonomous service: %+v", got.Hardware)
	}
	if got.Management.State != platform.Known || got.Management.Value != platform.ManagementOracle || len(got.Management.Claims) != len(got.Service.Claims) {
		t.Fatalf("missing management claims: %+v", got.Management)
	}
	for i, claim := range got.Service.Claims {
		if got.Management.Claims[i] != (platform.Claim[platform.Management]{Value: platform.ManagementOracle, Source: claim.Source, Reference: claim.Reference}) {
			t.Fatalf("management claim %d lost its provenance", i)
		}
		want := platform.Claim[platform.Hardware]{Value: platform.HardwareExadata, Source: claim.Source, Reference: claim.Reference}
		if got.Hardware.Claims[i] != want {
			t.Fatalf("hardware claim %d = %+v, want %+v", i, got.Hardware.Claims[i], want)
		}
	}
}

func TestAutonomousHardwarePreservesConflicts(t *testing.T) {
	adb := inventory(platform.SourceOCIInventory, platform.InventoryAutonomousDatabase, "adb-resource")
	appliance := inventory(platform.SourceApplianceInventory, platform.InventoryODA, "appliance-record")
	got := platform.Classify(platform.Observations{TargetID: target, Inventory: []platform.InventoryEvidence{adb, appliance}})
	want := []platform.Claim[platform.Hardware]{
		{Value: platform.HardwareODA, Source: appliance.Source, Reference: appliance.Reference},
		{Value: platform.HardwareExadata, Source: adb.Source, Reference: adb.Reference},
	}
	if got.Service.State != platform.Known || got.Hardware.State != platform.Conflict ||
		got.Hardware.Value != "" || !slices.Equal(got.Hardware.Claims, want) || got.Deployment.State != platform.Generic {
		t.Fatalf("contradictory hardware evidence = %+v", got)
	}

	base := inventory(platform.SourceOCIInventory, platform.InventoryBaseDatabase, "base-resource")
	got = platform.Classify(platform.Observations{TargetID: target, Inventory: []platform.InventoryEvidence{adb, base}})
	if got.Service.State != platform.Conflict || got.Hardware.State != platform.Generic ||
		got.Hardware.Value != "generic" || len(got.Hardware.Claims) != 0 || got.Management.State != platform.Conflict || len(got.Management.Claims) != 2 {
		t.Fatalf("conflicted service should supply no derived hardware claim: %+v", got)
	}
}

func TestCellDiscoveryDoesNotFillProductClaims(t *testing.T) {
	count, err := catalog.DecodeVisibleCellCount(session.Result{
		Columns: []string{"VALUE"}, Rows: [][]session.Value{{{Text: "000"}}},
	}, catalog.VisibleCellCountOptions{OracleMajor: 19})
	if err != nil {
		t.Fatal(err)
	}
	count.Provenance.Complete = true

	// Both independently available configuration sources are retained even
	// when the cell identity view is complete empty.
	report := engineeredsystem.Report{
		Sources: []engineeredsystem.Coverage{
			{Source: engineeredsystem.Cells, State: engineeredsystem.Empty, Reason: engineeredsystem.ReasonNoCells, View: "SYS.GV_$CELL"},
			{Source: engineeredsystem.Config, State: engineeredsystem.Available, View: "SYS.GV_$CELL_CONFIG", RowsRead: 1, RowsRetained: 1},
			{Source: engineeredsystem.ConfigInfo, State: engineeredsystem.Available, Reason: engineeredsystem.ReasonCurrentInstanceOnly,
				View: "SYS.V_$CELL_CONFIG_INFO", InstanceLocal: true, RowsRead: 2, RowsRetained: 2},
		},
		Payloads: []engineeredsystem.Payload{{Source: engineeredsystem.Config, XML: "<cell><model>Oracle Exadata</model></cell>"}},
	}
	observations := platform.Observations{TargetID: target, Discovery: &report, VisibleCells: &count}
	got := platform.Classify(observations)
	if len(got.Discovery) != 3 || got.Discovery[0].State != engineeredsystem.Empty ||
		got.Discovery[1].RowsRetained != 1 || !got.Discovery[2].InstanceLocal || got.Discovery[2].RowsRetained != 2 ||
		got.VisibleCellCount == nil || got.VisibleCellCount.Null || got.VisibleCellCount.Text != "000" || len(got.ExadataStorage) != 0 ||
		got.Hardware.State != platform.Generic || got.Deployment.State != platform.Generic || got.Service.State != platform.Generic {
		t.Fatalf("independent coverage or unknown state lost: %+v", got)
	}

	for _, view := range []string{"GV_$CELL", "V_$CELL"} {
		command, available, err := catalog.Cells(catalog.Schema{view: {
			"INST_ID": "NUMBER", "CELL_HASHVAL": "NUMBER", "CELL_PATH": "VARCHAR2", "CELL_TYPE": "VARCHAR2",
		}})
		if err != nil || !available {
			t.Fatalf("%s capability selection failed: %v", view, err)
		}
		for _, cellType := range []string{"BDSQL", "EXADATA", "exadata", ""} {
			local := view == "V_$CELL"
			cells, counts, err := engineeredsystem.DecodeCells(session.Result{
				Columns: []string{"INST_ID", "CELL_HASHVAL", "CELL_PATH", "CELL_TYPE"},
				Rows:    [][]session.Value{{{Text: "1"}, {Text: "51"}, {Text: "cell-path"}, {Text: cellType, Null: cellType == ""}}},
			})
			if err != nil {
				t.Fatal(err)
			}
			cells.Sources = []engineeredsystem.Coverage{
				{Source: engineeredsystem.Cells, State: engineeredsystem.Available, View: command.View, InstanceLocal: local,
					RowsRead: counts.Read, RowsRetained: counts.Retained, RowsRejected: counts.Rejected},
				{Source: engineeredsystem.Config, State: engineeredsystem.Failed, Reason: engineeredsystem.ReasonReadFailed,
					View: "SYS.GV_$CELL_CONFIG", Error: "independent failed read", OmittedUnknown: true},
			}
			count.Rows[0].Count.Text = "900719925474099312345"
			observations.Discovery = &cells
			got := platform.Classify(observations)
			if got.Hardware.State != platform.Generic || got.Deployment.State != platform.Generic ||
				got.VisibleCellCount == nil || got.VisibleCellCount.Text != "900719925474099312345" || got.Discovery[1].State != engineeredsystem.Failed {
				t.Fatalf("%s/%s: %+v", view, cellType, got)
			}
			if cellType == "EXADATA" {
				want := platform.StorageEvidence{Source: platform.SourceCellType, View: command.View, InstanceLocal: local}
				if !slices.Equal(got.ExadataStorage, []platform.StorageEvidence{want}) {
					t.Fatalf("%s failed to preserve positive storage scope: %+v", view, got.ExadataStorage)
				}
				cells.Sources[0].OmittedUnknown = true
				if got := platform.Classify(observations); len(got.ExadataStorage) != 0 {
					t.Fatalf("partial cell source established storage: %+v", got.ExadataStorage)
				}
			} else if len(got.ExadataStorage) != 0 {
				t.Fatalf("%s/%s claimed Exadata storage: %+v", view, cellType, got.ExadataStorage)
			}
		}
	}
	count.Provenance.Limit = 1
	if got := platform.Classify(observations); got.VisibleCellCount != nil {
		t.Fatalf("sampled count admitted: %+v", got.VisibleCellCount)
	}
}

func TestDatafileEvidenceStaysWithinAdmittedInstanceScope(t *testing.T) {
	fact, err := asm.DecodeDatafileStorageHardware(session.Result{
		Columns: []string{"HARDWARE_TYPE", "EXADATA_DISK_COUNT"},
		Rows:    [][]session.Value{{{Text: "EXADATA_STORAGE"}, {Text: "900719925474099312345"}}},
	}, "19.32.0.0.0")
	if err != nil {
		t.Fatal(err)
	}
	root := uint32(1)
	observations := platform.Observations{TargetID: target, ContainerID: &root, DatafileStorage: &fact}
	if got := platform.Classify(observations); len(got.ExadataStorage) != 0 {
		t.Fatalf("decode alone established transport completion: %+v", got)
	}
	fact.Provenance.Complete = true
	got := platform.Classify(observations)
	if len(got.ExadataStorage) != 1 || !got.ExadataStorage[0].InstanceLocal ||
		got.ExadataStorage[0].Source != platform.SourceDatafileStorage ||
		got.Hardware.State != platform.Generic || got.Service.State != platform.Generic || got.Deployment.State != platform.Generic {
		t.Fatalf("datafile scope = %+v", got)
	}
	pdb := uint32(77)
	observations.ContainerID = &pdb
	if got := platform.Classify(observations); len(got.ExadataStorage) != 0 {
		t.Fatalf("root/non-CDB-only storage proof was reused in a PDB: %+v", got)
	}
	observations.ContainerID = &root
	fact.ExadataDiskCount.Text = "0"
	if got := platform.Classify(observations); len(got.ExadataStorage) != 0 {
		t.Fatalf("zero matches established Exadata storage: %+v", got)
	}
}

func TestConventionalNeedsAttestationAndConflictsWithExadata(t *testing.T) {
	generic := inventory(platform.SourceOCIInventory, platform.InventoryKind("db_system"), "generic-system")
	got := platform.Classify(platform.Observations{TargetID: target, Inventory: []platform.InventoryEvidence{generic}})
	if got.Service.State != platform.Generic || got.Hardware.State != platform.Generic ||
		got.Deployment.State != platform.Generic || len(got.RejectedInventory) != 1 {
		t.Fatalf("generic OCI DbSystem established a product: %+v", got)
	}

	conventional := inventory(platform.SourceSiteInventory, platform.InventoryOnPremisesConventional, "conventional-attestation")
	exadata := inventory(platform.SourceSiteInventory, platform.InventoryOnPremisesExadata, "exadata-attestation")
	got = platform.Classify(platform.Observations{TargetID: target, Inventory: []platform.InventoryEvidence{conventional, exadata}})
	if got.Hardware.State != platform.Conflict || got.Hardware.Value != "" || len(got.Hardware.Claims) != 2 ||
		got.Hardware.Claims[0].Value != platform.HardwareConventional || got.Hardware.Claims[1].Value != platform.HardwareExadata ||
		got.Service.State != platform.Generic || got.Management.State != platform.Known || got.Management.Value != platform.ManagementCustomer ||
		got.Deployment.State != platform.Known || got.Deployment.Value != platform.DeploymentOnPremises {
		t.Fatalf("contradictory site inventory did not remain dimension-specific: %+v", got)
	}
}

func TestGenericClassificationJSON(t *testing.T) {
	for _, obs := range []platform.Observations{
		{},
		{TargetID: target, Inventory: []platform.InventoryEvidence{inventory(platform.SourceApplianceInventory, platform.InventoryOnPremisesConventional, "untrusted")}},
		{TargetID: "other", Inventory: []platform.InventoryEvidence{inventory(platform.SourceSiteInventory, platform.InventoryOnPremisesExadata, "foreign")}},
	} {
		data, err := json.Marshal(platform.Classify(obs))
		if err != nil {
			t.Fatal(err)
		}
		var fields map[string]jsontext.Value
		if err := json.Unmarshal(data, &fields); err != nil {
			t.Fatal(err)
		}
		for _, name := range []string{"service", "hardware", "deployment", "management"} {
			var f platform.Finding[string]
			if err := json.Unmarshal(fields[name], &f); err != nil || f.State != platform.Generic || f.Value != "generic" || len(f.Claims) != 0 {
				t.Fatalf("%s fallback: %s (%v)", name, data, err)
			}
		}
	}
}

// The four-dimension API must not append an empty management finding
// when an older three-dimension classification is read and saved again.
func TestHistoricalClassificationRoundTrip(t *testing.T) {
	const old = `{"service":{"state":"known","value":"self_managed_database","claims":[{"value":"self_managed_database","source":"site_inventory","reference":"site"}]},"hardware":{"state":"unknown"},"deployment":{"state":"unknown"}}`
	var prior platform.Classification
	if err := json.Unmarshal([]byte(old), &prior); err != nil {
		t.Fatal(err)
	}
	if prior.Service.Value != platform.ServiceSelfManaged || prior.Hardware.State != platform.Unknown || prior.Deployment.State != platform.Unknown || prior.Management.State != "" {
		t.Fatalf("historical findings changed: %+v", prior)
	}
	data, err := json.Marshal(prior)
	if err != nil || string(data) != old {
		t.Fatalf("historical classification changed: %s (%v)", data, err)
	}
}

func TestIndependentManagementClaims(t *testing.T) {
	site := inventory(platform.SourceSiteInventory, platform.InventoryOnPremisesConventional, "site")
	adb := inventory(platform.SourceOCIInventory, platform.InventoryAutonomousDatabase, "adb")
	got := platform.Classify(platform.Observations{TargetID: target, Inventory: []platform.InventoryEvidence{site, adb}})
	if got.Management.State != platform.Conflict || got.Management.Value != "" || len(got.Management.Claims) != 2 || got.Hardware.State != platform.Conflict {
		t.Fatalf("conflicting responsibilities hidden: %+v", got)
	}
	base := inventory(platform.SourceOCIInventory, platform.InventoryBaseDatabase, "base")
	cluster := inventory(platform.SourceOCIInventory, platform.InventoryCloudVMCluster, "cluster")
	got = platform.Classify(platform.Observations{TargetID: target, Inventory: []platform.InventoryEvidence{base, cluster}})
	if got.Service.State != platform.Conflict || got.Management.State != platform.Known || got.Management.Value != platform.ManagementCoManaged || len(got.Management.Claims) != 2 {
		t.Fatalf("independent responsibilities lost: %+v", got)
	}
}
