// Package oracleversion parses observed numeric Oracle versions for source selection.
package oracleversion

import (
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/numeric"
)

// Parse accepts two to five numeric components. Missing components are zero;
// selectors that need a patch-set boundary must require positive evidence for it.
func Parse(text string) ([5]uint64, bool) {
	var version [5]uint64
	if len(text) > 128 {
		return version, false
	}
	parts := strings.Split(text, ".")
	if len(parts) < 2 || len(parts) > len(version) {
		return version, false
	}
	for i, part := range parts {
		if !numeric.IsUnsignedInteger(part) {
			return [5]uint64{}, false
		}
		n, err := strconv.ParseUint(part, 10, 32)
		if err != nil {
			return [5]uint64{}, false
		}
		version[i] = n
	}
	return version, true
}

// AutonomousServiceMajor selects the documented 19c and 26ai service
// families. Oracle AI Database 26ai uses the numeric 23.26 series.
// The caller still has to verify deployment and session scope.
func AutonomousServiceMajor(text string) (int, bool) {
	version, ok := Parse(text)
	if !ok || (version[0] != 19 && (version[0] != 23 || version[1] != 26)) {
		return 0, false
	}
	return int(version[0]), true
}

// LegacyFactMajor admits the reviewed numeric releases for instance visibility
// and scalar system parameters. Oracle Database 26ai uses the numeric 23 series.
func LegacyFactMajor(text string) (int, bool) {
	numbers, ok := Parse(text)
	if !ok {
		return 0, false
	}
	switch numbers[0] {
	case 9:
		return 9, numbers[1] == 2
	case 10, 11, 12:
		return int(numbers[0]), numbers[1] == 1 || numbers[1] == 2
	case 18, 19, 21, 23:
		return int(numbers[0]), true
	default:
		return 0, false
	}
}

// MatchesFamily requires a reviewed numeric family and matching independent
// major. The field-specific introduction boundary is applied only after
// LegacyFactMajor excludes unknown families, including a synthetic major 26.
func MatchesFamily(version string, major, firstMajor, firstMinor int) bool {
	observed, ok := LegacyFactMajor(version)
	if !ok || observed != major || major < firstMajor {
		return false
	}
	if major > firstMajor {
		return true
	}
	parts, _ := Parse(version)
	return parts[1] >= uint64(firstMinor)
}

// AtLeast11202 is the patch-set boundary for the optional service edition
// and the 11g branch of registry history. Unknown patch sets omit both.
func AtLeast11202(version string) bool {
	v, ok := Parse(version)
	return ok && (v[0] > 11 || v[0] == 11 && v[1] == 2 && (v[2] > 0 || v[3] >= 2))
}
