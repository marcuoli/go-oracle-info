package platform

import (
	_ "embed"
	"encoding/json/v2"
)

// OCIRegionID is the exact Oracle region identifier, such as sa-saopaulo-1.
type OCIRegionID string

// CloudProvider identifies the authority for cataloged cloud region details.
type CloudProvider string

const ProviderOCI CloudProvider = "oci"

// OCIRegion holds public Oracle Infrastructure region metadata. It does not
// attest to the infrastructure placement of a database.
type OCIRegion struct {
	ID       OCIRegionID   `json:"id"`
	Name     string        `json:"name"`
	Key      string        `json:"key"`
	Realm    string        `json:"realm"`
	Location string        `json:"location"`
	Country  string        `json:"country"`
	Provider CloudProvider `json:"provider"`
}

//go:embed data/oci_regions.json
var ociRegionData []byte

var ociRegions = indexOCIRegions()

func indexOCIRegions() map[OCIRegionID]OCIRegion {
	var catalog struct {
		Regions []OCIRegion `json:"regions"`
	}
	if err := json.Unmarshal(ociRegionData, &catalog); err != nil {
		panic("invalid embedded OCI region catalog: " + err.Error())
	}
	regions := make(map[OCIRegionID]OCIRegion, len(catalog.Regions))
	for _, region := range catalog.Regions {
		if _, duplicate := regions[region.ID]; duplicate {
			panic("duplicate embedded OCI region: " + string(region.ID))
		}
		region.Provider = ProviderOCI
		regions[region.ID] = region
	}
	return regions
}

// LookupOCIRegion returns details only for an exact identifier in the embedded
// Oracle regions table. It performs no network or environment lookups.
func LookupOCIRegion(id OCIRegionID) (OCIRegion, bool) {
	region, ok := ociRegions[id]
	return region, ok
}
