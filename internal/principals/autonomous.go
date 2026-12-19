// Package principals holds the exact service exceptions shared by grant SQL,
// historical replay and current classification.
package principals

import "iter"

type Exception struct {
	Kind         string
	Name         string
	AddedAfterV1 bool
}

var autonomous = [...]Exception{
	{"USER", "ADB_APP_STORE", false},
	{"USER", "ADBSNMP", false},
	{"USER", "ADMIN", false},
	{"USER", "DATA_ACCESS_COMMON", false},
	{"USER", "DCAT_ADMIN", false},
	{"USER", "DS$ADMIN", false},
	{"USER", "GGADMIN", false},
	{"USER", "RMAN$CATALOG", false},
	{"ROLE", "DS$ASSESSMENT_ROLE", false},
	{"USER", "WMSYS", true},
	{"USER", "OLAPSYS", true},
	{"USER", "OADC_CATALOG_USER", true},
	{"USER", "OML$METADATA", true},
	{"USER", "OML$MODELS", true},
	{"USER", "RMAN$VPC", true},
}

// Autonomous yields values in the original SQL order. The V1 catalog is
// retained for decoding previously sealed decisions.
func Autonomous() iter.Seq[Exception] {
	return func(yield func(Exception) bool) {
		for _, entry := range autonomous {
			if !yield(entry) {
				return
			}
		}
	}
}
