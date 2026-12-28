package database

import (
	"context"
	"database/sql"
	"errors"

	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// PDBCountRow preserves source values and SQL NULL without application policy.
type PDBCountRow struct{ Count session.Value }

// PDBCountOptions admits the independently reviewed source selection.
// New projections admit numeric majors 19, 21 and 23. Oracle 26ai uses its
// observed numeric version. Older compatibility selectors remain unchanged.
type PDBCountOptions struct {
	OracleMajor int
	Root        bool
}

// PDBCountRequest supplies admitted options and a caller-owned SQL reference.
type PDBCountRequest struct {
	Options   PDBCountOptions
	Reference reference.Reference
}

// PDBCountResult retains source order and duplicates. Pure Decode does not
// establish transport completion; successful owned Read/JSON does.
type PDBCountResult struct {
	Provenance DatasetProvenance
	Rows       []PDBCountRow
}

// PDBCountStatement selects reviewed SQL with bound values, owning no connection.
func PDBCountStatement(options PDBCountOptions) (string, []any, error) {
	return PDBCountStatementForRelease(options, "")
}

// PDBCountStatementForRelease admits the documented 12.1 and later families
// with matching numeric version and major. Empty version retains PDBCountStatement admission.
func PDBCountStatementForRelease(options PDBCountOptions, version string) (string, []any, error) {
	p, err := pDBCountDatasetPlanForRelease(options, version)
	return p.sql, p.args, err
}

func pDBCountDatasetPlan(options PDBCountOptions) (datasetSelection, error) {
	return pDBCountDatasetPlanForRelease(options, "")
}

func pDBCountDatasetPlanForRelease(options PDBCountOptions, version string) (datasetSelection, error) {
	if version == "" {
		if err := datasetMajor(options.OracleMajor); err != nil {
			return datasetSelection{}, err
		}
	} else if !oracleversion.MatchesFamily(version, options.OracleMajor, 12, 1) {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	if !options.Root {
		return datasetSelection{}, ErrInvalidRequest
	}
	query := PDBCountSQL
	return datasetSelection{sql: query, args: nil, schema: []rowset.Column{{Name: "VALUE", Kind: rowset.Text}}, provenance: DatasetProvenance{Source: "V$PDBS", OracleMajor: options.OracleMajor, Scope: "root_visible_nonseed_pdb_count_not_complete_membership"}}, nil
}

// DecodePDBCount validates the entire shape and every row before returning facts.
func DecodePDBCount(result session.Result, options PDBCountOptions) (PDBCountResult, error) {
	return DecodePDBCountForRelease(result, options, "")
}

// DecodePDBCountForRelease admits the documented 12.1 and later families
// with matching numeric version and major. Empty version retains DecodePDBCount admission.
func DecodePDBCountForRelease(result session.Result, options PDBCountOptions, version string) (PDBCountResult, error) {
	p, err := pDBCountDatasetPlanForRelease(options, version)
	if err != nil {
		return PDBCountResult{}, err
	}
	return decodeDatasetPDBCount(result, p)
}

func decodeDatasetPDBCount(result session.Result, p datasetSelection) (PDBCountResult, error) {
	index, err := datasetColumns(result, p, "VALUE")
	if err != nil {
		return PDBCountResult{}, err
	}
	if len(result.Rows) != 1 {
		return PDBCountResult{}, ErrInvalidEvidence
	}
	rows := make([]PDBCountRow, len(result.Rows))
	for i, r := range result.Rows {
		rows[i] = PDBCountRow{Count: r[index["VALUE"]]}
	}
	return PDBCountResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadPDBCount executes once through an admitted complete bounded reader.
// Query/terminal/close/cancellation/domain failures publish no successful prefix.
func ReadPDBCount(ctx context.Context, reader Reader, request PDBCountRequest) (PDBCountResult, error) {
	return ReadPDBCountForRelease(ctx, reader, request, "")
}

// ReadPDBCountForRelease admits the documented 12.1 and later families
// with matching numeric version and major. Empty version retains ReadPDBCount admission.
func ReadPDBCountForRelease(ctx context.Context, reader Reader, request PDBCountRequest, version string) (PDBCountResult, error) {
	p, err := pDBCountDatasetPlanForRelease(request.Options, version)
	if err != nil {
		return PDBCountResult{}, err
	}
	if !projection.ValidReader(reader) || request.Reference.Validate() != nil {
		return PDBCountResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return PDBCountResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return PDBCountResult{}, err
	}
	facts, err := decodeDatasetPDBCount(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return PDBCountResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// PDBCountRows returns the actual caller-native cursor; its caller owns
// Next/Scan/Err/Close, affinity, cancellation and finite stream budgets.
//
//oracleinfo:json PDBCountJSON forward
func PDBCountRows(ctx context.Context, q rowset.Queryer, options PDBCountOptions) (*sql.Rows, error) {
	return PDBCountRowsForRelease(ctx, q, options, "")
}

// PDBCountRowsForRelease admits the documented 12.1 and later families
// with matching numeric version and major. Empty version retains PDBCountRows admission.
//
//oracleinfo:json PDBCountJSONForRelease validate readDatasetJSON p decodeDatasetPDBCount p
func PDBCountRowsForRelease(ctx context.Context, q rowset.Queryer, options PDBCountOptions, version string) (*sql.Rows, error) {
	p, err := pDBCountDatasetPlanForRelease(options, version)
	if err != nil {
		return nil, err
	}
	r, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return r, nil
}

// PDBCountSQL counts visible non-seed PDBs in root scope.
const PDBCountSQL = `SELECT TO_CHAR(COUNT(*), 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS VALUE FROM V$PDBS WHERE NAME<>'PDB$SEED'`

// RootPDBCountRequest requires an admitted root and an observed numeric version.
// Reported is unused before 12.2. The other references identify visible counts.
type RootPDBCountRequest struct {
	Options                    PDBCountOptions
	OracleVersion              string
	Reported, Containers, PDBs reference.Reference
}

// PDBCountAttempt records root visibility separately from source failure.
type PDBCountAttempt struct {
	Source      string
	Failure     error `json:"-"`
	SeedVisible bool
}

// RootPDBCount distinguishes the reported count from seed-qualified visible
// counts. A nil count is unavailable, never a synthetic zero.
type RootPDBCount struct {
	Count    *session.Value
	Source   string
	Attempts []PDBCountAttempt
}

// ReadRootPDBCount retains earlier diagnostics and never infers unrestricted
// CONTAINER_DATA visibility from the presence of PDB$SEED.
func ReadRootPDBCount(ctx context.Context, r Reader, req RootPDBCountRequest) (RootPDBCount, error) {
	var out RootPDBCount
	major := req.Options.OracleMajor
	if !oracleversion.MatchesFamily(req.OracleVersion, major, 12, 1) {
		return out, ErrUnsupportedVersion
	}
	if !req.Options.Root || validateFactRequest(r, req.Containers) != nil {
		return out, ErrInvalidRequest
	}
	type source struct {
		name, sql string
		ref       reference.Reference
	}
	plans := []source{
		{"V$CONTAINERS.PDB_COUNT", "SELECT PDB_COUNT AS PDB_COUNT FROM V$CONTAINERS WHERE CON_ID = 1", req.Reported},
		{"V$CONTAINERS", "SELECT COUNT(CASE WHEN CON_ID = 2 THEN 1 END) AS VISIBLE_PDB_SEED, COUNT(CASE WHEN CON_ID > 2 THEN 1 END) AS NON_SEED_PDBS FROM V$CONTAINERS", req.Containers},
		{"V$PDBS", "SELECT COUNT(CASE WHEN NAME = 'PDB$SEED' THEN 1 END) AS VISIBLE_PDB_SEED, COUNT(CASE WHEN NAME <> 'PDB$SEED' THEN 1 END) AS NON_SEED_PDBS FROM V$PDBS", req.PDBs},
	}
	start := 0
	if !oracleversion.MatchesFamily(req.OracleVersion, major, 12, 2) {
		start = 1
	}
	if !projection.DistinctReferences([]reference.Reference{req.Reported, req.Containers, req.PDBs}[start:]...) {
		return out, ErrInvalidRequest
	}
	for i := start; i < len(plans); i++ {
		p := plans[i]
		if err := ctx.Err(); err != nil {
			return out, err
		}
		raw, err := r.Query(ctx, session.Statement{Reference: p.ref, Text: p.sql})
		// Record every dispatched source, including a terminal decode failure.
		out.Attempts = append(out.Attempts, PDBCountAttempt{Source: p.name})
		attempt := &out.Attempts[len(out.Attempts)-1]
		if err = errors.Join(err, ctx.Err()); err != nil {
			failure := &ReadError{cause: err}
			attempt.Failure = failure
			if !projection.OnlyDiagnostic(err, "ORA-00904", "ORA-00942", "ORA-01031") {
				return out, failure
			}
			continue
		}
		count, seed, err := rootCountRow(raw, i == 0)
		if err = errors.Join(err, ctx.Err()); err != nil {
			attempt.Failure = &ReadError{cause: err}
			return out, attempt.Failure
		}
		attempt.SeedVisible = seed
		if count != nil {
			out.Count = count
			out.Source = p.name
			return out, nil
		}
	}
	return out, nil
}

func rootCountRow(raw session.Result, reported bool) (*session.Value, bool, error) {
	column := "NON_SEED_PDBS"
	schema := []rowset.Column{{Name: "VISIBLE_PDB_SEED", Kind: rowset.Text}, {Name: column, Kind: rowset.Text}}
	if reported {
		column = "PDB_COUNT"
		schema = []rowset.Column{{Name: column, Kind: rowset.Text}}
	}
	index, err := factColumns(raw, schema)
	if err != nil || len(raw.Rows) > 1 {
		return nil, false, ErrInvalidEvidence
	}
	if reported && len(raw.Rows) == 0 {
		return nil, false, nil
	}
	if len(raw.Rows) != 1 {
		return nil, false, ErrInvalidEvidence
	}
	value := raw.Rows[0][index[column]]
	if reported && value.Null {
		return nil, false, nil
	}
	if value.Null || !numeric.IsUnsignedInteger(value.Text) {
		return nil, false, ErrInvalidEvidence
	}
	if reported {
		return &value, false, nil
	}
	seed := raw.Rows[0][index["VISIBLE_PDB_SEED"]]
	if seed.Null || seed.Text != "0" && seed.Text != "1" {
		return nil, false, ErrInvalidEvidence
	}
	if seed.Text == "0" {
		return nil, false, nil
	}
	return &value, true, nil
}
