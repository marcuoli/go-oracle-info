package platform

import "regexp"

// AutonomousModel identifies the observed Autonomous infrastructure model.
type AutonomousModel string

const (
	AutonomousServerless AutonomousModel = "serverless"
	AutonomousDedicated  AutonomousModel = "dedicated"
)

// AutonomousWorkload is an admitted CLOUD_IDENTITY.SERVICE workload code.
type AutonomousWorkload string

const (
	WorkloadATP  AutonomousWorkload = "ATP"
	WorkloadADW  AutonomousWorkload = "ADW"
	WorkloadAJD  AutonomousWorkload = "AJD"
	WorkloadAPEX AutonomousWorkload = "APEX"
)

// Identification extends the platform classification with independent
// current-PDB Autonomous findings. RegionDetails is present only for a known
// region ID in the embedded OCI catalog.
type Identification struct {
	Classification
	AutonomousModel Finding[AutonomousModel]    `json:"autonomous_model"`
	Workload        Finding[AutonomousWorkload] `json:"workload"`
	Region          Finding[OCIRegionID]        `json:"region"`
	RegionDetails   *OCIRegion                  `json:"region_details,omitempty"`
}

var regionIDPattern = regexp.MustCompile(`^[a-z]{2}(?:-[a-z][a-z0-9]*)+-[1-9][0-9]*$`)

// IsAutonomousService reports whether a raw CLOUD_SERVICE token is one of the
// documented Autonomous tokens admitted by the existing platform classifier.
// It does not establish session scope or identify a workload.
func IsAutonomousService(value string) bool {
	switch value {
	case "DWCS", "OLTP", "JDCS":
		return true
	default:
		return false
	}
}

// Identify classifies caller-admitted evidence without querying Oracle or OCI.
// Saved observations can omit the private CloudIdentity columns. The captured
// provenance, exact PDB ID, OPEN mode and service token still attest to scope.
func Identify(observations Observations) Identification {
	var model AutonomousModel
	var workload AutonomousWorkload
	var region OCIRegionID
	if row := admittedCloudIdentity(observations); row != nil {
		if !row.Infrastructure.Null {
			switch row.Infrastructure.Text {
			case "Serverless":
				model = AutonomousServerless
			case "Dedicated":
				model = AutonomousDedicated
			}
		}
		if !row.Service.Null {
			switch value := AutonomousWorkload(row.Service.Text); value {
			case WorkloadATP, WorkloadADW, WorkloadAJD, WorkloadAPEX:
				workload = value
			}
		}
		if !row.Region.Null && len(row.Region.Text) <= 63 && regionIDPattern.MatchString(row.Region.Text) {
			region = OCIRegionID(row.Region.Text)
		}
	}

	result := Identification{
		Classification:  Classify(observations),
		AutonomousModel: cloudIdentityFinding(model, "INFRASTRUCTURE"),
		Workload:        cloudIdentityFinding(workload, "SERVICE"),
		Region:          cloudIdentityFinding(region, "REGION"),
	}
	if model == AutonomousServerless {
		// Use the admitted model as placement evidence alongside inventory claims.
		result.Deployment = resolve(append(result.Deployment.Claims, Claim[Deployment]{
			Value: DeploymentCloud, Source: SourceCloudIdentity, Reference: cloudIdentitySource + ".INFRASTRUCTURE",
		}))
	}
	if details, ok := LookupOCIRegion(region); ok {
		result.RegionDetails = &details
	}
	return result
}

func cloudIdentityFinding[T ~string](value T, column string) Finding[T] {
	if value == "" {
		return resolve[T](nil)
	}
	return resolve([]Claim[T]{{
		Value: value, Source: SourceCloudIdentity, Reference: cloudIdentitySource + "." + column,
	}})
}
