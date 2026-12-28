package identity

import (
	"context"
	"database/sql"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// PDBLoggingOptions identifies the caller-admitted OPEN user PDB. Supply the
// observed numeric Oracle version and exact current container ID and name.
type PDBLoggingOptions struct {
	OracleVersion string
	ContainerID   uint32
	ContainerName string
}

// PDBLoggingRequest supplies the admitted PDB and a caller-owned SQL reference.
// The reader must stay on the connection used to admit the PDB.
type PDBLoggingRequest struct {
	Options   PDBLoggingOptions
	Reference reference.Reference
}

const (
	pdbLoggingSessionID    = "SYS_CONTEXT('USERENV','CON_ID')"
	pdbLoggingSessionName  = "SYS_CONTEXT('USERENV','CON_NAME')"
	pdbLoggingSessionMatch = "TO_NUMBER(" + pdbLoggingSessionID + ") > 2\n" +
		"  AND TO_NUMBER(" + pdbLoggingSessionID + ") = :1\n" +
		"  AND NLSSORT(" + pdbLoggingSessionName + ",'NLS_SORT=BINARY') = NLSSORT(:2,'NLS_SORT=BINARY')"
)

func pdbLoggingPlan(options PDBLoggingOptions, min121PatchSet uint64, source, query string, flags ...rowset.Column) (datasetSelection, error) {
	version, ok := oracleversion.Parse(options.OracleVersion)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	switch version[0] {
	case 12:
		// 12.1 force flags require positive evidence of patch set 12.1.0.2.
		if version[1] != 2 && (version[1] != 1 || version[3] < min121PatchSet) {
			return datasetSelection{}, ErrUnsupportedVersion
		}
	case 18, 19, 21, 23: // 23 includes the observed numeric 23.26 series of 26ai.
	default:
		return datasetSelection{}, ErrUnsupportedVersion
	}
	if options.ContainerID <= 2 || strings.TrimSpace(options.ContainerName) == "" ||
		strings.ContainsRune(options.ContainerName, 0) || !utf8.ValidString(options.ContainerName) {
		return datasetSelection{}, ErrInvalidRequest
	}
	schema := []rowset.Column{{Name: "CON_ID", Kind: rowset.Text}, {Name: "CON_NAME", Kind: rowset.Text}}
	return datasetSelection{
		sql: query, args: []any{int64(options.ContainerID), options.ContainerName},
		schema:     append(schema, flags...),
		provenance: DatasetProvenance{Source: source, OracleMajor: int(version[0]), Scope: "current_open_user_pdb"},
	}, nil
}

func pdbLoggingColumns(result session.Result, p datasetSelection, options PDBLoggingOptions) (map[string]int, error) {
	index, err := datasetColumns(result, p)
	if err != nil || len(result.Rows) > 1 {
		return nil, ErrInvalidEvidence
	}
	if len(result.Rows) == 1 {
		id, name := result.Rows[0][index["CON_ID"]], result.Rows[0][index["CON_NAME"]]
		if id.Null || id.Text != strconv.FormatUint(uint64(options.ContainerID), 10) ||
			name.Null || name.Text != options.ContainerName {
			return nil, ErrInvalidEvidence
		}
	}
	return index, nil
}

func readPDBLogging[T any](ctx context.Context, reader Reader, request PDBLoggingRequest, p datasetSelection, decode func(session.Result, datasetSelection, PDBLoggingOptions) (T, error)) (T, error) {
	var zero T
	if !projection.ValidReader(reader) || request.Reference.Validate() != nil {
		return zero, ErrInvalidRequest
	}
	if err := datasetReadError(ctx, p, nil); err != nil {
		return zero, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return zero, err
	}
	p.provenance.Complete = true
	facts, err := decode(result, p, request.Options)
	if err = datasetReadError(ctx, p, err); err != nil {
		return zero, err
	}
	return facts, nil
}

func pdbLoggingRows(ctx context.Context, q rowset.Queryer, p datasetSelection) (*sql.Rows, error) {
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return rows, nil
}
