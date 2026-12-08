package storage

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// BlockChangeTrackingFile retains the database-wide tracking status and file data.
// A disabled row can have a SQL NULL file name or size.
type BlockChangeTrackingFile struct {
	PhysicalFileIdentity
	Status, FileName, Bytes session.Value
}

// BlockChangeTrackingResult retains the complete visible selection and its provenance.
type BlockChangeTrackingResult struct {
	Provenance Provenance
	Rows       []BlockChangeTrackingFile
}

func blockChangeTrackingPlan(options PhysicalFileOptions) (selection, error) {
	major, err := physicalFileMajor(options, 10)
	if err != nil {
		return selection{}, err
	}
	fields := []storageField{storageRaw("STATUS"), storageRaw("FILENAME"), storageExact("v.BYTES", "BYTES")}
	return physicalFileView(major, options.Scope, "V$BLOCK_CHANGE_TRACKING", fields), nil
}

// BlockChangeTrackingStatement selects the documented projection for the admitted scope.
func BlockChangeTrackingStatement(options PhysicalFileOptions) (string, error) {
	p, err := blockChangeTrackingPlan(options)
	return p.sql, err
}

// DecodeBlockChangeTracking validates the complete shape and preserves exact Oracle values.
func DecodeBlockChangeTracking(result session.Result, options PhysicalFileOptions) (BlockChangeTrackingResult, error) {
	p, err := blockChangeTrackingPlan(options)
	if err != nil {
		return BlockChangeTrackingResult{}, err
	}
	return decodeBlockChangeTracking(result, p)
}

func decodeBlockChangeTracking(result session.Result, p selection) (BlockChangeTrackingResult, error) {
	index, err := physicalFileIndex(result, p)
	if err != nil {
		return BlockChangeTrackingResult{}, err
	}
	rows := make([]BlockChangeTrackingFile, len(result.Rows))
	for i, row := range result.Rows {
		rows[i] = BlockChangeTrackingFile{
			PhysicalFileIdentity: physicalFileIdentity(row, index),
			Status:               row[index["STATUS"]], FileName: row[index["FILENAME"]], Bytes: row[index["BYTES"]],
		}
	}
	return BlockChangeTrackingResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadBlockChangeTracking executes once on an admitted reader and retains complete results.
func ReadBlockChangeTracking(ctx context.Context, reader Reader, request PhysicalFileRequest) (BlockChangeTrackingResult, error) {
	p, err := blockChangeTrackingPlan(request.Options)
	if err != nil {
		return BlockChangeTrackingResult{}, err
	}
	result, err := readBoundedStorage(ctx, reader, request.Reference, request.Limits, p)
	if err != nil {
		return BlockChangeTrackingResult{}, err
	}
	facts, err := decodeBlockChangeTracking(result, p)
	if err = fileSummaryReadError(ctx, p, err); err != nil {
		return BlockChangeTrackingResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// BlockChangeTrackingRows transfers the actual caller-native cursor.
func BlockChangeTrackingRows(ctx context.Context, q rowset.Queryer, options PhysicalFileOptions) (*sql.Rows, error) {
	p, err := blockChangeTrackingPlan(options)
	if err != nil {
		return nil, err
	}
	return open(ctx, q, p)
}

// BlockChangeTrackingJSON independently consumes a cursor and returns complete bounded JSON.
func BlockChangeTrackingJSON(ctx context.Context, q rowset.Queryer, options PhysicalFileOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := blockChangeTrackingPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeBlockChangeTracking(result, p)
		return err
	})
}
