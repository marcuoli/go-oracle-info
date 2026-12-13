package storage

import (
	"testing"

	"github.com/marcuoli/go-oracle-info/engineeredsystem/catalog"
	"github.com/marcuoli/go-oracle-session/session"
)

func TestResolveStoragePlatform(t *testing.T) {
	value := func(text string) session.Value { return session.Value{Text: text} }
	unknown := session.Value{Null: true}
	asm := value("ASM")
	adb := AutonomousPDBStorageEvidence{ContainerID: 77, OpenMode: "READ ONLY", CloudService: "OLTP"}
	mounted := adb
	mounted.OpenMode = "MOUNTED"
	root := adb
	root.ContainerID = 1
	ordinary := adb
	ordinary.CloudService = "ordinary"
	capture := func(complete bool, source string, counts ...session.Value) catalog.VisibleCellCountResult {
		result := catalog.VisibleCellCountResult{Provenance: catalog.DatasetProvenance{Complete: complete, Source: source, OracleMajor: 19, Scope: "visible_reporter_cell_row_count_not_physical_hardware_or_rac_proof"}}
		for _, count := range counts {
			result.Rows = append(result.Rows, catalog.VisibleCellCountRow{Count: count})
		}
		return result
	}
	sampled := capture(true, "GV$CELL", value("9"))
	sampled.Provenance.Limit = 1
	wrongScope := capture(true, "GV$CELL", value("9"))
	wrongScope.Provenance.Scope = "other_container"
	unqualifiedVersion := capture(true, "GV$CELL", value("9"))
	unqualifiedVersion.Provenance.OracleMajor = 11
	for _, tc := range []struct {
		name  string
		kind  session.Value
		cells catalog.VisibleCellCountResult
		adb   AutonomousPDBStorageEvidence
		want  StoragePlatformResult
	}{
		{"positive scope precedes cloud", asm, capture(true, "GV$CELL", value("4")), adb, StoragePlatformResult{value("4"), ExadataVisibleCells}},
		{"positive on filesystem", value("FileSystem"), capture(true, "GV$CELL", value("2")), AutonomousPDBStorageEvidence{}, StoragePlatformResult{value("2"), ExadataVisibleCells}},
		{"exact count beyond uint64", asm, capture(true, "GV$CELL", value("18446744073709551616")), adb, StoragePlatformResult{value("18446744073709551616"), ExadataVisibleCells}},
		{"leading zeroes preserved", asm, capture(true, "GV$CELL", value("000")), ordinary, StoragePlatformResult{VisibleCellCount: value("000")}},
		{"sampled count", asm, sampled, adb, StoragePlatformResult{unknown, ExadataAutonomousPDB}},
		{"wrong visible scope", asm, wrongScope, ordinary, StoragePlatformResult{VisibleCellCount: unknown}},
		{"unqualified release", asm, unqualifiedVersion, ordinary, StoragePlatformResult{VisibleCellCount: unknown}},
		{"zero is observed", asm, capture(true, "GV$CELL", value("0")), AutonomousPDBStorageEvidence{}, StoragePlatformResult{VisibleCellCount: value("0")}},
		{"zero with ADB", asm, capture(true, "GV$CELL", value("0")), adb, StoragePlatformResult{value("0"), ExadataAutonomousPDB}},
		{"unavailable with ADB", value("ASM+FileSystem"), catalog.VisibleCellCountResult{}, adb, StoragePlatformResult{unknown, ExadataAutonomousPDB}},
		{"incomplete prefix", asm, capture(false, "GV$CELL", value("9")), ordinary, StoragePlatformResult{VisibleCellCount: unknown}},
		{"different source", asm, capture(true, "V$CELL", value("9")), ordinary, StoragePlatformResult{VisibleCellCount: unknown}},
		{"ambiguous cardinality", asm, capture(true, "GV$CELL", value("0"), value("2")), ordinary, StoragePlatformResult{VisibleCellCount: unknown}},
		{"invalid numeric evidence", asm, capture(true, "GV$CELL", value("-1")), ordinary, StoragePlatformResult{VisibleCellCount: unknown}},
		{"sql null count", asm, capture(true, "GV$CELL", unknown), ordinary, StoragePlatformResult{VisibleCellCount: unknown}},
		{"mounted or unadmitted", asm, catalog.VisibleCellCountResult{}, mounted, StoragePlatformResult{VisibleCellCount: unknown}},
		{"root scope", asm, catalog.VisibleCellCountResult{}, root, StoragePlatformResult{VisibleCellCount: unknown}},
		{"cloud without ASM", value("FileSystem"), catalog.VisibleCellCountResult{}, adb, StoragePlatformResult{VisibleCellCount: unknown}},
		{"cloud without file evidence", unknown, catalog.VisibleCellCountResult{}, adb, StoragePlatformResult{VisibleCellCount: unknown}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := ResolveStoragePlatform(tc.kind, tc.cells, tc.adb); got != tc.want {
				t.Errorf("platform evidence = %+v, want %+v", got, tc.want)
			}
		})
	}
}
