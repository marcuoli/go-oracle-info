package objects

import (
	"context"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// TableSnapshotOptions supplies the observed numeric server release.
type TableSnapshotOptions struct{ OracleVersion string }

// TableSnapshotRequest supplies the caller's statement reference.
type TableSnapshotRequest struct {
	Options   TableSnapshotOptions
	Reference reference.Reference
}

// TableSnapshot binds a local SCN to a database incarnation and container.
// ContainerID is blank before 12c. PDBGUID is present only inside a user PDB.
// DatabaseName is DB_UNIQUE_NAME from 10g and NAME on Oracle9i Release 2.
// Historical user PDB reads also require its current incarnation and resetlogs SCN.
// The fields do not establish cross-database equivalence or undo retention.
type TableSnapshot struct {
	SCN             string
	DBID            string
	ResetlogsSCN    string
	DatabaseName    string
	ContainerID     string
	PDBGUID         string
	PDBIncarnation  string
	PDBResetlogsSCN string
}

type tableSnapshotMode uint8

const (
	tableCurrentScope tableSnapshotMode = iota
	tableCaptureSnapshot
	tableVerifySnapshot
)

// ErrPDBIncarnationUnavailable means the admitted PDB's current incarnation
// was not visible. The caller cannot certify a historical table read from it.
var ErrPDBIncarnationUnavailable = errors.New("current Oracle PDB incarnation is unavailable")

func exactOracleNumber(expression string) string {
	return "TO_CHAR(" + expression + ", 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''')"
}

func tableSnapshotSelection(version string, mode tableSnapshotMode) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(version)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	name := "d.NAME"
	if major >= 10 {
		name = "d.DB_UNIQUE_NAME"
	}
	observer := "CAST(NULL AS VARCHAR2(32))"
	guid := observer
	from := " FROM V$DATABASE d"
	if major >= 12 {
		const conID = "TO_NUMBER(SYS_CONTEXT('USERENV', 'CON_ID'))"
		observer = exactOracleNumber(conID)
		guid = "(SELECT RAWTOHEX(p.GUID) FROM V$PDBS p WHERE p.CON_ID = " + conID + " AND p.CON_ID > 2)"
	}
	scn := "CAST(NULL AS VARCHAR2(32))"
	source := "V$DATABASE"
	if mode == tableCaptureSnapshot {
		scn = exactOracleNumber("DBMS_FLASHBACK.GET_SYSTEM_CHANGE_NUMBER")
		source += "/DBMS_FLASHBACK.GET_SYSTEM_CHANGE_NUMBER"
	}
	query := "SELECT " + scn + " AS SCN, " + exactOracleNumber("d.DBID") + " AS DBID, " +
		exactOracleNumber("d.RESETLOGS_CHANGE#") + " AS RESETLOGS_SCN, " + name + " AS DATABASE_NAME, " +
		observer + " AS CONTAINER_ID, " + guid + " AS PDB_GUID"
	names := strings.Fields("SCN DBID RESETLOGS_SCN DATABASE_NAME CONTAINER_ID PDB_GUID")
	if mode != tableCurrentScope && major >= 12 {
		// A PDB OPEN RESETLOGS can change this incarnation while leaving
		// V$DATABASE.RESETLOGS_CHANGE# and the PDB GUID unchanged.
		query += ", " + exactOracleNumber("i.PDB_INCARNATION#") + " AS PDB_INCARNATION, " +
			exactOracleNumber("i.BEGIN_RESETLOGS_SCN") + " AS PDB_RESETLOGS_SCN"
		from += " LEFT JOIN V$PDB_INCARNATION i ON i.CON_ID = TO_NUMBER(SYS_CONTEXT('USERENV', 'CON_ID'))" +
			" AND i.CON_ID > 2 AND i.STATUS = 'CURRENT'"
		source += "/V$PDB_INCARNATION"
		names = append(names, "PDB_INCARNATION", "PDB_RESETLOGS_SCN")
	}
	query += from
	schema := make([]rowset.Column, len(names))
	for i, name := range names {
		schema[i] = rowset.Column{Name: name, Kind: rowset.Text}
	}
	return datasetSelection{sql: query, schema: schema, provenance: DatasetProvenance{
		Source: source, OracleMajor: major, Scope: "connected_database_incarnation_and_container",
	}}, nil
}

// TableSnapshotStatement selects the current local SCN and scope without enabling
// session flashback or changing transaction state.
func TableSnapshotStatement(options TableSnapshotOptions) (string, error) {
	p, err := tableSnapshotSelection(options.OracleVersion, tableCaptureSnapshot)
	return p.sql, err
}

func snapshotInteger(text string, positive bool) bool {
	return len(text) <= 20 && numeric.IsUnsignedInteger(text) && (!positive || strings.Trim(text, "0") != "")
}

func validTableSnapshot(s TableSnapshot, major int, mode tableSnapshotMode) bool {
	capture := mode == tableCaptureSnapshot
	noIncarnation := s.PDBIncarnation == "" && s.PDBResetlogsSCN == ""
	if !dictionaryIdentity(session.Value{Text: s.DatabaseName}) || !snapshotInteger(s.DBID, true) ||
		!snapshotInteger(s.ResetlogsSCN, false) || (capture && !snapshotInteger(s.SCN, true)) || (!capture && s.SCN != "") {
		return false
	}
	if major < 12 {
		return s.ContainerID == "" && s.PDBGUID == "" && noIncarnation
	}
	if !snapshotInteger(s.ContainerID, false) {
		return false
	}
	switch s.ContainerID {
	case "0", "1", "2":
		return s.PDBGUID == "" && noIncarnation
	}
	data, err := hex.DecodeString(s.PDBGUID)
	if err != nil || len(data) != 16 {
		return false
	}
	if mode == tableCurrentScope {
		return noIncarnation
	}
	return snapshotInteger(s.PDBIncarnation, false) && snapshotInteger(s.PDBResetlogsSCN, false)
}

func decodeTableSnapshot(raw session.Result, p datasetSelection, mode tableSnapshotMode) (TableSnapshot, error) {
	i, err := datasetColumns(raw, p)
	if err != nil || len(raw.Rows) != 1 {
		return TableSnapshot{}, ErrInvalidEvidence
	}
	row := raw.Rows[0]
	value := func(key string) string {
		if at, ok := i[key]; ok {
			return row[at].Text
		}
		return ""
	}
	out := TableSnapshot{
		SCN: value("SCN"), DBID: value("DBID"), ResetlogsSCN: value("RESETLOGS_SCN"),
		DatabaseName: value("DATABASE_NAME"), ContainerID: value("CONTAINER_ID"), PDBGUID: value("PDB_GUID"),
		PDBIncarnation: value("PDB_INCARNATION"), PDBResetlogsSCN: value("PDB_RESETLOGS_SCN"),
	}
	if out.PDBGUID != "" && mode != tableCurrentScope {
		if out.PDBIncarnation == "" || out.PDBResetlogsSCN == "" {
			return TableSnapshot{}, ErrPDBIncarnationUnavailable
		}
	}
	if !validTableSnapshot(out, p.provenance.OracleMajor, mode) {
		return TableSnapshot{}, ErrInvalidEvidence
	}
	return out, nil
}

// DecodeTableSnapshot validates exact local identity; it cannot certify transport.
func DecodeTableSnapshot(raw session.Result, options TableSnapshotOptions) (TableSnapshot, error) {
	p, err := tableSnapshotSelection(options.OracleVersion, tableCaptureSnapshot)
	if err != nil {
		return TableSnapshot{}, err
	}
	return decodeTableSnapshot(raw, p, tableCaptureSnapshot)
}

// ReadTableSnapshot captures an endpoint-local SCN with its scope.
func ReadTableSnapshot(ctx context.Context, reader Reader, request TableSnapshotRequest) (TableSnapshot, error) {
	p, err := tableSnapshotSelection(request.Options.OracleVersion, tableCaptureSnapshot)
	if err != nil {
		return TableSnapshot{}, err
	}
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
		return TableSnapshot{}, ErrInvalidRequest
	}
	raw, err := readAggregateSource(ctx, p, func(p datasetSelection) (session.Result, error) {
		return reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	})
	if err != nil {
		return TableSnapshot{}, err
	}
	out, err := decodeTableSnapshot(raw, p, tableCaptureSnapshot)
	if err = datasetReadError(ctx, p, err); err != nil {
		return TableSnapshot{}, err
	}
	return out, nil
}

// TableSnapshotRows returns the caller-owned native cursor.
func TableSnapshotRows(ctx context.Context, q rowset.Queryer, options TableSnapshotOptions) (*sql.Rows, error) {
	p, err := tableSnapshotSelection(options.OracleVersion, tableCaptureSnapshot)
	if err != nil {
		return nil, err
	}
	return rowset.Query(ctx, q, p.sql)
}

// TableSnapshotJSON returns bounded local SCN and endpoint identity evidence.
func TableSnapshotJSON(ctx context.Context, q rowset.Queryer, options TableSnapshotOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := tableSnapshotSelection(options.OracleVersion, tableCaptureSnapshot)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(raw session.Result) error {
		_, err := decodeTableSnapshot(raw, p, tableCaptureSnapshot)
		return err
	})
}
