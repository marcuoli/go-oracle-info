package platform_test

import (
	"encoding/json/v2"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/identity"
	"github.com/marcuoli/go-oracle-info/platform"
	"github.com/marcuoli/go-oracle-session/session"
)

func autonomousIdentityObservation() platform.Observations {
	container := uint32(7)
	return platform.Observations{
		TargetID:    "target-1",
		ContainerID: &container,
		CloudIdentity: &identity.CloudIdentityResult{
			Provenance: identity.DatasetProvenance{
				Complete: true, OracleMajor: 23, Source: "V$PDBS.CLOUD_IDENTITY", Scope: "open_current_pdb",
			},
			Rows: []identity.CloudIdentityRow{{
				ContainerID:    session.Value{Text: "7"},
				OpenMode:       session.Value{Text: "READ WRITE"},
				CloudService:   session.Value{Text: "OLTP"},
				Region:         session.Value{Text: "sa-saopaulo-1"},
				Infrastructure: session.Value{Text: "Serverless"},
				Service:        session.Value{Text: "ATP"},
			}},
		},
	}
}

func TestIdentifyCloudIdentityFindings(t *testing.T) {
	observation := autonomousIdentityObservation()
	got := platform.Identify(observation)
	legacy := platform.Classify(observation)
	otherFindings := got.Classification
	otherFindings.Deployment = legacy.Deployment
	if !reflect.DeepEqual(otherFindings, legacy) || legacy.Deployment.State != platform.Generic ||
		got.Service.Value != platform.ServiceAutonomous || got.Hardware.Value != platform.HardwareExadata {
		t.Fatalf("changed existing classification: %+v / %+v", got, legacy)
	}
	if got.AutonomousModel.Value != platform.AutonomousServerless ||
		got.Workload.Value != platform.WorkloadATP || got.Region.Value != "sa-saopaulo-1" ||
		got.RegionDetails == nil || got.RegionDetails.Provider != platform.ProviderOCI ||
		got.RegionDetails.Country != "Brazil" || got.RegionDetails.Key != "GRU" || got.RegionDetails.Realm != "OC1" {
		t.Fatalf("missing independent Cloud Identity findings: %+v", got)
	}
	if len(got.Workload.Claims) != 1 || got.Workload.Claims[0] != (platform.Claim[platform.AutonomousWorkload]{
		Value: platform.WorkloadATP, Source: platform.SourceCloudIdentity, Reference: "V$PDBS.CLOUD_IDENTITY.SERVICE",
	}) {
		t.Fatalf("unexpected workload provenance: %+v", got.Workload)
	}

	observation.CloudIdentity.Rows[0].Infrastructure.Text = "Dedicated"
	observation.CloudIdentity.Rows[0].Service.Text = "ADW"
	observation.Inventory = []platform.InventoryEvidence{
		{TargetID: observation.TargetID, Source: platform.SourceOCIInventory, Reference: "record-1", Kind: platform.InventoryAutonomousCloud},
		{TargetID: observation.TargetID, Source: platform.SourceOCIInventory, Reference: "record-2", Kind: platform.InventoryAutonomousCloudAtCustomer},
	}
	got = platform.Identify(observation)
	if got.Deployment.State != platform.Conflict || len(got.Deployment.Claims) != 2 ||
		got.AutonomousModel.Value != platform.AutonomousDedicated || got.Workload.Value != platform.WorkloadADW ||
		got.Region.Value != "sa-saopaulo-1" {
		t.Fatalf("placement conflict affected independent observations: %+v", got)
	}
}

func TestIdentifyDeploymentClaims(t *testing.T) {
	cloudIdentityClaim := platform.Claim[platform.Deployment]{
		Value: platform.DeploymentCloud, Source: platform.SourceCloudIdentity,
		Reference: "V$PDBS.CLOUD_IDENTITY.INFRASTRUCTURE",
	}
	cloudInventoryClaim := platform.Claim[platform.Deployment]{
		Value: platform.DeploymentCloud, Source: platform.SourceOCIInventory, Reference: "inventory",
	}
	customerInventoryClaim := platform.Claim[platform.Deployment]{
		Value: platform.DeploymentCloudAtCustomer, Source: platform.SourceOCIInventory, Reference: "inventory",
	}

	for _, tc := range []struct {
		name           string
		major          int
		infrastructure session.Value
		inventory      platform.InventoryKind
		want           platform.Finding[platform.Deployment]
	}{
		{"19c Serverless", 19, session.Value{Text: "Serverless"}, "", platform.Finding[platform.Deployment]{
			State: platform.Known, Value: platform.DeploymentCloud, Claims: []platform.Claim[platform.Deployment]{cloudIdentityClaim},
		}},
		{"23c Serverless", 23, session.Value{Text: "Serverless"}, "", platform.Finding[platform.Deployment]{
			State: platform.Known, Value: platform.DeploymentCloud, Claims: []platform.Claim[platform.Deployment]{cloudIdentityClaim},
		}},
		{"Dedicated only", 23, session.Value{Text: "Dedicated"}, "", platform.Finding[platform.Deployment]{State: platform.Generic, Value: platform.Deployment(platform.Generic)}},
		{"NULL model", 23, session.Value{Null: true, Text: "Serverless"}, "", platform.Finding[platform.Deployment]{State: platform.Generic, Value: platform.Deployment(platform.Generic)}},
		{"wrong case", 23, session.Value{Text: "serverless"}, "", platform.Finding[platform.Deployment]{State: platform.Generic, Value: platform.Deployment(platform.Generic)}},
		{"corroborated Cloud", 23, session.Value{Text: "Serverless"}, platform.InventoryAutonomousCloud, platform.Finding[platform.Deployment]{
			State: platform.Known, Value: platform.DeploymentCloud,
			Claims: []platform.Claim[platform.Deployment]{cloudInventoryClaim, cloudIdentityClaim},
		}},
		{"conflicting placement", 23, session.Value{Text: "Serverless"}, platform.InventoryAutonomousCloudAtCustomer, platform.Finding[platform.Deployment]{
			State: platform.Conflict, Claims: []platform.Claim[platform.Deployment]{customerInventoryClaim, cloudIdentityClaim},
		}},
		{"Dedicated with verified placement", 23, session.Value{Text: "Dedicated"}, platform.InventoryAutonomousCloudAtCustomer, platform.Finding[platform.Deployment]{
			State: platform.Known, Value: platform.DeploymentCloudAtCustomer, Claims: []platform.Claim[platform.Deployment]{customerInventoryClaim},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			observation := autonomousIdentityObservation()
			observation.CloudIdentity.Provenance.OracleMajor = tc.major
			observation.CloudIdentity.Rows[0].Infrastructure = tc.infrastructure
			observation.CloudIdentity.Rows[0].Region = session.Value{Null: true}
			if tc.inventory != "" {
				observation.Inventory = []platform.InventoryEvidence{{
					TargetID: observation.TargetID, Source: platform.SourceOCIInventory, Reference: "inventory", Kind: tc.inventory,
				}}
			}
			if got := platform.Identify(observation).Deployment; !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("deployment = %+v, want %+v", got, tc.want)
			}
		})
	}
}

func TestIdentifyReplayUsesOnlySafeCloudIdentityFields(t *testing.T) {
	observation := autonomousIdentityObservation()
	row := &observation.CloudIdentity.Rows[0]
	row.DatabaseName.Text = "private-database-name"
	row.DatabaseOCID.Text = "private-database-identifier"
	row.TenantOCID.Text = "private-tenant-identifier"
	row.CompartmentOCID.Text = "private-compartment-identifier"
	row.SessionUser.Text = "private-user-name"
	row.AvailabilityDomain.Text = "private-domain"
	row.PublicDomain.Text = "private-network-domain"
	row.TenantAccountName.Text = "private-account-name"
	row.OutboundAddressesJSON.Text = "private-addresses"
	row.ApplicationsJSON.Text = "private-applications"
	row.AutonomousDataGuardJSON.Text = "private-replication"
	full := platform.Identify(observation)

	observation.CloudIdentity.Rows[0] = identity.CloudIdentityRow{
		ContainerID: row.ContainerID, OpenMode: row.OpenMode, CloudService: row.CloudService,
		Infrastructure: row.Infrastructure, Service: row.Service, Region: row.Region,
	}
	data, err := json.Marshal(observation)
	if err != nil {
		t.Fatal(err)
	}
	var replay platform.Observations
	if err := json.Unmarshal(data, &replay); err != nil {
		t.Fatal(err)
	}
	if got := platform.Identify(replay); !reflect.DeepEqual(got, full) {
		t.Fatalf("sanitized replay changed identification: %+v / %+v", got, full)
	}
	public, err := json.Marshal(full)
	if err != nil || strings.Contains(string(public), "private-") {
		t.Fatalf("identification serialized private Cloud Identity properties: %s, %v", public, err)
	}
}

func TestIdentifyRequiresAdmittedCloudIdentity(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*platform.Observations)
	}{
		{"missing target", func(o *platform.Observations) { o.TargetID = "" }},
		{"no observer", func(o *platform.Observations) { o.ContainerID = nil }},
		{"source mismatch", func(o *platform.Observations) { o.CloudIdentity.Provenance.Source = "other" }},
		{"scope mismatch", func(o *platform.Observations) { o.CloudIdentity.Provenance.Scope = "other" }},
		{"unknown release", func(o *platform.Observations) { o.CloudIdentity.Provenance.OracleMajor = 0 }},
		{"unsupported release", func(o *platform.Observations) { o.CloudIdentity.Provenance.OracleMajor = 21 }},
		{"incomplete", func(o *platform.Observations) { o.CloudIdentity.Provenance.Complete = false }},
		{"duplicate rows", func(o *platform.Observations) {
			o.CloudIdentity.Rows = append(o.CloudIdentity.Rows, o.CloudIdentity.Rows[0])
		}},
		{"wrong container", func(o *platform.Observations) { o.CloudIdentity.Rows[0].ContainerID.Text = "8" }},
		{"not OPEN", func(o *platform.Observations) { o.CloudIdentity.Rows[0].OpenMode.Text = "MOUNTED" }},
		{"wrong service case", func(o *platform.Observations) { o.CloudIdentity.Rows[0].CloudService.Text = "oltp" }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			o := autonomousIdentityObservation()
			tc.change(&o)
			got := platform.Identify(o)
			if got.AutonomousModel.State != platform.Generic || got.Workload.State != platform.Generic ||
				got.Region.State != platform.Generic || got.RegionDetails != nil || got.Deployment.State != platform.Generic {
				t.Fatalf("inadmissible evidence was enriched: %+v", got)
			}
		})
	}
}

func TestIdentifyRetainsUnlistedRegionWithoutInferringModelOrWorkload(t *testing.T) {
	o := autonomousIdentityObservation()
	row := &o.CloudIdentity.Rows[0]
	row.Infrastructure.Text = "CLOUD_AT_CUSTOMER"
	row.Service = session.Value{Null: true, Text: "ATP"}
	row.Region.Text = "zz-example-1"
	got := platform.Identify(o)
	if got.Region.State != platform.Known || got.Region.Value != "zz-example-1" ||
		got.RegionDetails != nil || got.AutonomousModel.State != platform.Generic ||
		got.Workload.State != platform.Generic || got.Deployment.State != platform.Generic {
		t.Fatalf("unlisted region, placement label or OLTP token produced unsupported findings: %+v", got)
	}
	row.Region.Text = "https://region.invalid"
	row.Service = session.Value{Text: "OLTP"}
	got = platform.Identify(o)
	if got.Region.State != platform.Generic || got.Workload.State != platform.Generic {
		t.Fatalf("a URL or cloud service token produced an unsupported finding: %+v", got)
	}
	row.Region = session.Value{Null: true, Text: "sa-saopaulo-1"}
	got = platform.Identify(o)
	if got.Region.State != platform.Generic || got.RegionDetails != nil {
		t.Fatalf("SQL NULL was enriched: %+v", got)
	}
}

func TestIsAutonomousServiceMatchesExistingTokensExactly(t *testing.T) {
	for _, token := range []string{"DWCS", "OLTP", "JDCS"} {
		if !platform.IsAutonomousService(token) {
			t.Errorf("rejected admitted token %q", token)
		}
	}
	for _, token := range []string{"", "oltp", " OLTP", "ATP", "Dedicated"} {
		if platform.IsAutonomousService(token) {
			t.Errorf("accepted unrelated token %q", token)
		}
	}
}

func TestLookupOCIRegionUsesExactIDs(t *testing.T) {
	for _, tc := range []struct {
		id     platform.OCIRegionID
		region platform.OCIRegion
	}{
		{"sa-saopaulo-1", platform.OCIRegion{ID: "sa-saopaulo-1", Name: "Brazil East (Sao Paulo)", Key: "GRU", Realm: "OC1", Location: "Sao Paulo, Brazil", Country: "Brazil", Provider: platform.ProviderOCI}},
		{"us-ashburn-1", platform.OCIRegion{ID: "us-ashburn-1", Name: "US East (Ashburn)", Key: "IAD", Realm: "OC1", Location: "Ashburn, VA", Country: "United States", Provider: platform.ProviderOCI}},
		{"eu-jovanovac-1", platform.OCIRegion{ID: "eu-jovanovac-1", Name: "Serbia Central (Jovanovac)", Key: "BEG", Realm: "OC20", Location: "Jovanovac,Serbia", Country: "Serbia", Provider: platform.ProviderOCI}},
	} {
		if got, ok := platform.LookupOCIRegion(tc.id); !ok || got != tc.region {
			t.Errorf("%s: got %+v, %v", tc.id, got, ok)
		}
	}
	for _, id := range []platform.OCIRegionID{"GRU", "SA-SAOPAULO-1", "sa-saopaulo-1 ", "zz-example-1", ""} {
		if got, ok := platform.LookupOCIRegion(id); ok || got != (platform.OCIRegion{}) {
			t.Errorf("unknown ID %q returned %+v, %v", id, got, ok)
		}
	}
}
