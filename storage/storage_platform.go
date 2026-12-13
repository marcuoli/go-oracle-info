package storage

import (
	"strings"

	"github.com/marcuoli/go-oracle-info/engineeredsystem/catalog"
	"github.com/marcuoli/go-oracle-session/session"
)

// AutonomousPDBStorageEvidence holds same-endpoint facts from a caller-admitted
// database identity and authenticated session. The zero value conveys no cloud
// evidence. The caller checks identity, container, privilege and freshness
// before passing live or recorded observations.
type AutonomousPDBStorageEvidence struct {
	ContainerID  uint32
	OpenMode     string
	CloudService string
}

// ExadataEvidenceSource identifies how Exadata was established.
type ExadataEvidenceSource string

const (
	// ExadataVisibleCells identifies a positive, complete visible-cell count.
	ExadataVisibleCells ExadataEvidenceSource = "visible_cells"
	// ExadataAutonomousPDB identifies ASM on an authenticated, open Autonomous PDB.
	ExadataAutonomousPDB ExadataEvidenceSource = "autonomous_pdb"
)

// StoragePlatformResult retains the visible-cell count and the positive
// Exadata evidence, if any. A SQL NULL count denotes no admitted count. A
// zero count records that no cells were visible in the reporting scope.
type StoragePlatformResult struct {
	VisibleCellCount session.Value
	ExadataEvidence  ExadataEvidenceSource
}

// ResolveStoragePlatform classifies admitted storage observations without
// issuing statements. A positive GV$CELL count takes precedence. An open,
// authenticated Autonomous PDB provides independent platform evidence for ASM
// even if the cell read failed or exposed no rows. The result says nothing
// about individual file placement or complete physical RAC membership.
func ResolveStoragePlatform(fileType session.Value, cells catalog.VisibleCellCountResult, autonomous AutonomousPDBStorageEvidence) StoragePlatformResult {
	result := StoragePlatformResult{VisibleCellCount: session.Value{Null: true}}
	if count, available := cells.CompleteCount(); available {
		result.VisibleCellCount = count
		if strings.TrimLeft(count.Text, "0") != "" {
			result.ExadataEvidence = ExadataVisibleCells
			return result
		}
	}
	if fileType.Null || (fileType.Text != "ASM" && fileType.Text != "ASM+FileSystem") || autonomous.ContainerID <= 2 {
		return result
	}
	switch strings.ToUpper(strings.TrimSpace(autonomous.OpenMode)) {
	case "READ WRITE", "READ ONLY", "READ ONLY WITH APPLY":
		switch strings.ToUpper(strings.TrimSpace(autonomous.CloudService)) {
		case "DWCS", "OLTP", "JDCS":
			result.ExadataEvidence = ExadataAutonomousPDB
		}
	}
	return result
}
