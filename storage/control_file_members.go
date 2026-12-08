package storage

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// ControlFileMember is one name and its metadata from Oracle's control-file view.
// Oracle returns SQL NULL for a valid STATUS. Nil optional fields indicate a
// column absent from the selected release layout.
type ControlFileMember struct {
	PhysicalFileIdentity
	Name, Status              session.Value
	IsRecoveryDestFile        *session.Value
	BlockSize, FileSizeBlocks *session.Value
}

// ControlFileMembersResult retains the complete visible selection and its provenance.
type ControlFileMembersResult struct {
	Provenance Provenance
	Rows       []ControlFileMember
}

func controlFileMembersPlan(options PhysicalFileOptions) (selection, error) {
	major, err := physicalFileMajor(options, 9)
	if err != nil {
		return selection{}, err
	}
	fields := []storageField{storageRaw("NAME"), storageRaw("STATUS")}
	var optionalColumns []string
	if major >= 10 {
		fields = append(fields, storageRaw("IS_RECOVERY_DEST_FILE"))
		optionalColumns = append(optionalColumns, "IS_RECOVERY_DEST_FILE")
	}
	if major >= 11 {
		fields = append(fields, storageExact("v.BLOCK_SIZE", "BLOCK_SIZE"), storageExact("v.FILE_SIZE_BLKS", "FILE_SIZE_BLKS"))
		optionalColumns = append(optionalColumns, "BLOCK_SIZE", "FILE_SIZE_BLKS")
	}
	p := physicalFileView(major, options.Scope, "V$CONTROLFILE", fields)
	p.provenance.OptionalColumns = append(p.provenance.OptionalColumns, optionalColumns...)
	p.sql += " ORDER BY v.NAME"
	return p, nil
}

// ControlFileMembersStatement selects the documented projection for the admitted scope.
func ControlFileMembersStatement(options PhysicalFileOptions) (string, error) {
	p, err := controlFileMembersPlan(options)
	return p.sql, err
}

// DecodeControlFileMembers validates the complete shape and preserves exact Oracle values.
func DecodeControlFileMembers(result session.Result, options PhysicalFileOptions) (ControlFileMembersResult, error) {
	p, err := controlFileMembersPlan(options)
	if err != nil {
		return ControlFileMembersResult{}, err
	}
	return decodeControlFileMembers(result, p)
}

func decodeControlFileMembers(result session.Result, p selection) (ControlFileMembersResult, error) {
	index, err := physicalFileIndex(result, p)
	if err != nil {
		return ControlFileMembersResult{}, err
	}
	rows := make([]ControlFileMember, len(result.Rows))
	for i, row := range result.Rows {
		rows[i] = ControlFileMember{
			PhysicalFileIdentity: physicalFileIdentity(row, index),
			Name:                 row[index["NAME"]], Status: row[index["STATUS"]],
			IsRecoveryDestFile: optional(row, index, "IS_RECOVERY_DEST_FILE"),
			BlockSize:          optional(row, index, "BLOCK_SIZE"), FileSizeBlocks: optional(row, index, "FILE_SIZE_BLKS"),
		}
	}
	return ControlFileMembersResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadControlFileMembers executes once on an admitted reader and retains complete results.
func ReadControlFileMembers(ctx context.Context, reader Reader, request PhysicalFileRequest) (ControlFileMembersResult, error) {
	p, err := controlFileMembersPlan(request.Options)
	if err != nil {
		return ControlFileMembersResult{}, err
	}
	result, err := readBoundedStorage(ctx, reader, request.Reference, request.Limits, p)
	if err != nil {
		return ControlFileMembersResult{}, err
	}
	facts, err := decodeControlFileMembers(result, p)
	if err = fileSummaryReadError(ctx, p, err); err != nil {
		return ControlFileMembersResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ControlFileMembersRows transfers the actual caller-native cursor.
func ControlFileMembersRows(ctx context.Context, q rowset.Queryer, options PhysicalFileOptions) (*sql.Rows, error) {
	p, err := controlFileMembersPlan(options)
	if err != nil {
		return nil, err
	}
	return open(ctx, q, p)
}

// ControlFileMembersJSON independently consumes a cursor and returns complete bounded JSON.
func ControlFileMembersJSON(ctx context.Context, q rowset.Queryer, options PhysicalFileOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := controlFileMembersPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeControlFileMembers(result, p)
		return err
	})
}
