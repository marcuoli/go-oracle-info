package storage

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// FlashbackLogFile retains one visible on-disk log catalog entry from Oracle.
// FirstTime is a database-local civil time to second precision. A nil Type
// denotes a projection without the release-qualified TYPE column.
type FlashbackLogFile struct {
	PhysicalFileIdentity
	Name, LogNumber, ThreadNumber, SequenceNumber session.Value
	Bytes, FirstChangeSCN, FirstTime              session.Value
	Type                                          *session.Value
}

// FlashbackLogFilesResult retains the complete visible selection and its provenance.
type FlashbackLogFilesResult struct {
	Provenance Provenance
	Rows       []FlashbackLogFile
}

func flashbackLogFilesPlan(options PhysicalFileOptions) (selection, error) {
	major, err := physicalFileMajor(options, 11)
	if err != nil {
		return selection{}, err
	}
	fields := []storageField{
		storageRaw("NAME"), storageExact("v.LOG#", "LOG_NUMBER"), storageExact("v.THREAD#", "THREAD_NUMBER"),
		storageExact("v.SEQUENCE#", "SEQUENCE_NUMBER"), storageExact("v.BYTES", "BYTES"),
		storageExact("v.FIRST_CHANGE#", "FIRST_CHANGE_SCN"), storageDate("v.FIRST_TIME", "FIRST_TIME"),
	}
	version, _ := oracleversion.Parse(options.OracleVersion)
	// Oracle first exposes TYPE in 11.2.0.2, independently of the 12c CON_ID.
	hasType := major >= 12 || major == 11 && version[1] == 2 && (version[2] > 0 || version[3] >= 2)
	if hasType {
		fields = append(fields, storageRaw("TYPE"))
	}
	p := physicalFileView(major, options.Scope, "V$FLASHBACK_DATABASE_LOGFILE", fields)
	if hasType {
		p.provenance.OptionalColumns = append(p.provenance.OptionalColumns, "TYPE")
	}
	p.sql += " ORDER BY v.THREAD#, v.SEQUENCE#, v.LOG#, v.NAME"
	return p, nil
}

// FlashbackLogFilesStatement selects the documented projection for the admitted scope.
func FlashbackLogFilesStatement(options PhysicalFileOptions) (string, error) {
	p, err := flashbackLogFilesPlan(options)
	return p.sql, err
}

// DecodeFlashbackLogFiles validates the complete shape and preserves exact Oracle values.
func DecodeFlashbackLogFiles(result session.Result, options PhysicalFileOptions) (FlashbackLogFilesResult, error) {
	p, err := flashbackLogFilesPlan(options)
	if err != nil {
		return FlashbackLogFilesResult{}, err
	}
	return decodeFlashbackLogFiles(result, p)
}

func decodeFlashbackLogFiles(result session.Result, p selection) (FlashbackLogFilesResult, error) {
	index, err := physicalFileIndex(result, p)
	if err != nil {
		return FlashbackLogFilesResult{}, err
	}
	rows := make([]FlashbackLogFile, len(result.Rows))
	for i, row := range result.Rows {
		firstTime := row[index["FIRST_TIME"]]
		if !validFileHealthDate(firstTime) {
			return FlashbackLogFilesResult{}, &Error{p.provenance.Source, ErrInvalidEvidence}
		}
		rows[i] = FlashbackLogFile{
			PhysicalFileIdentity: physicalFileIdentity(row, index),
			Name:                 row[index["NAME"]], LogNumber: row[index["LOG_NUMBER"]],
			ThreadNumber: row[index["THREAD_NUMBER"]], SequenceNumber: row[index["SEQUENCE_NUMBER"]],
			Bytes: row[index["BYTES"]], FirstChangeSCN: row[index["FIRST_CHANGE_SCN"]],
			FirstTime: firstTime, Type: optional(row, index, "TYPE"),
		}
	}
	return FlashbackLogFilesResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadFlashbackLogFiles executes once on an admitted reader and retains complete results.
func ReadFlashbackLogFiles(ctx context.Context, reader Reader, request PhysicalFileRequest) (FlashbackLogFilesResult, error) {
	p, err := flashbackLogFilesPlan(request.Options)
	if err != nil {
		return FlashbackLogFilesResult{}, err
	}
	result, err := readBoundedStorage(ctx, reader, request.Reference, request.Limits, p)
	if err != nil {
		return FlashbackLogFilesResult{}, err
	}
	facts, err := decodeFlashbackLogFiles(result, p)
	if err = fileSummaryReadError(ctx, p, err); err != nil {
		return FlashbackLogFilesResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// FlashbackLogFilesRows transfers the actual caller-native cursor.
func FlashbackLogFilesRows(ctx context.Context, q rowset.Queryer, options PhysicalFileOptions) (*sql.Rows, error) {
	p, err := flashbackLogFilesPlan(options)
	if err != nil {
		return nil, err
	}
	return open(ctx, q, p)
}

// FlashbackLogFilesJSON independently consumes a cursor and returns complete bounded JSON.
func FlashbackLogFilesJSON(ctx context.Context, q rowset.Queryer, options PhysicalFileOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := flashbackLogFilesPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeFlashbackLogFiles(result, p)
		return err
	})
}
