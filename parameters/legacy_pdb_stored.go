package parameters

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// LegacyPDBStoredOptions binds an OPEN root read to the database, member and
// PDB independently identified by the caller on its direct PDB lease.
type LegacyPDBStoredOptions struct {
	OracleVersion      string
	DatabaseID         int64
	DatabaseUniqueName string
	ContainerID        int64
	ContainerUID       int64
	InstanceID         int64
	PDBName            string
}

// LegacyPDBStoredRequest supplies an admitted scope and caller-owned SQL reference.
type LegacyPDBStoredRequest struct {
	Options   LegacyPDBStoredOptions
	Reference reference.Reference
}

// LegacyPDBStoredRow retains a catalog clause in its original storage format.
// The table contains a PDB UID, not a native per-clause CON_ID or list ordinal.
type LegacyPDBStoredRow struct {
	DatabaseSelector session.Value
	ContainerUID     session.Value
	SID              session.Value
	Name             session.Value
	Value            session.Value
}

// LegacyPDBStoredResult retains root provenance apart from the direct PDB view.
type LegacyPDBStoredResult struct {
	Source  string
	Options LegacyPDBStoredOptions
	Rows    []LegacyPDBStoredRow
}

// ErrLegacyPDBStoredScope indicates that the root could not attest the
// requested OPEN PDB and member.
var ErrLegacyPDBStoredScope = errors.New("legacy PDB stored parameter scope unavailable")

const legacyPDBStoredSource = "SYS.PDB_SPFILE$"
const legacyPDBStoredSQL = `SELECT d.DBID AS DBID, d.DB_UNIQUE_NAME AS DB_UNIQUE_NAME,
       i.INSTANCE_NUMBER AS INST_ID, p.CON_ID AS PDB_CON_ID, p.CON_UID AS PDB_UID,
       p.NAME AS PDB_NAME, s.DB_UNIQ_NAME AS DB_SELECTOR, s.PDB_UID AS STORED_PDB_UID,
       s.SID AS SID, s.NAME AS NAME, s.VALUE$ AS STORED_VALUE
FROM V$DATABASE d CROSS JOIN V$INSTANCE i CROSS JOIN V$PDBS p
LEFT JOIN SYS.PDB_SPFILE$ s ON s.PDB_UID = p.CON_UID
  AND NLSSORT(s.DB_UNIQ_NAME, 'NLS_SORT=BINARY') = NLSSORT(d.DB_UNIQUE_NAME, 'NLS_SORT=BINARY')
WHERE d.CDB = 'YES' AND d.DATABASE_ROLE = 'PRIMARY' AND d.OPEN_MODE = 'READ WRITE'
  AND i.STATUS = 'OPEN' AND i.PARALLEL = 'NO' AND i.VERSION = '12.1.0.2.0'
  AND SYS_CONTEXT('USERENV','CON_ID') = '1'
  AND SYS_CONTEXT('USERENV','SESSION_USER') = 'SYS'
  AND SYS_CONTEXT('USERENV','ISDBA') = 'TRUE'
  AND p.OPEN_MODE = 'READ WRITE'
  AND d.DBID = :1 AND NLSSORT(d.DB_UNIQUE_NAME, 'NLS_SORT=BINARY') = NLSSORT(:2, 'NLS_SORT=BINARY')
  AND i.INSTANCE_NUMBER = :3 AND p.CON_ID = :4 AND p.CON_UID = :5
  AND NLSSORT(p.NAME, 'NLS_SORT=BINARY') = NLSSORT(:6, 'NLS_SORT=BINARY')
ORDER BY NLSSORT(s.NAME, 'NLS_SORT=BINARY'), NLSSORT(s.SID, 'NLS_SORT=BINARY')`

func legacyPDBStoredPlan(o LegacyPDBStoredOptions) (selection, error) {
	if o.OracleVersion != "12.1.0.2.0" {
		return selection{}, ErrUnsupportedVersion
	}
	if o.DatabaseID <= 0 || o.ContainerID <= 2 || o.ContainerUID <= 0 ||
		validate([]string{o.DatabaseUniqueName, o.PDBName}, []int64{o.InstanceID}, nil) != nil {
		return selection{}, ErrLegacyPDBStoredScope
	}
	return selection{
		sql: legacyPDBStoredSQL, args: []any{o.DatabaseID, o.DatabaseUniqueName, o.InstanceID, o.ContainerID, o.ContainerUID, o.PDBName},
		schema: []rowset.Column{
			{Name: "DBID", Kind: rowset.Integer}, {Name: "DB_UNIQUE_NAME", Kind: rowset.Text},
			{Name: "INST_ID", Kind: rowset.Integer}, {Name: "PDB_CON_ID", Kind: rowset.Integer},
			{Name: "PDB_UID", Kind: rowset.Integer}, {Name: "PDB_NAME", Kind: rowset.Text},
			{Name: "DB_SELECTOR", Kind: rowset.Text}, {Name: "STORED_PDB_UID", Kind: rowset.Integer},
			{Name: "SID", Kind: rowset.Text}, {Name: "NAME", Kind: rowset.Text}, {Name: "STORED_VALUE", Kind: rowset.Text},
		},
		provenance:     Provenance{Source: legacyPDBStoredSource, OracleMajor: 12, Scope: "open_root_exact_legacy_pdb_uid"},
		classifyAccess: true,
	}, nil
}

// LegacyPDBStoredStatement selects corroborating metadata on an admitted root.
func LegacyPDBStoredStatement(o LegacyPDBStoredOptions) (string, []any, error) {
	plan, err := legacyPDBStoredPlan(o)
	return plan.sql, plan.args, err
}

// DecodeLegacyPDBStored validates the attested root scope and each raw key.
func DecodeLegacyPDBStored(result session.Result, o LegacyPDBStoredOptions) (LegacyPDBStoredResult, error) {
	plan, err := legacyPDBStoredPlan(o)
	if err != nil {
		return LegacyPDBStoredResult{}, err
	}
	return decodeLegacyPDBStored(result, o, plan)
}

func decodeLegacyPDBStored(result session.Result, o LegacyPDBStoredOptions, plan selection) (LegacyPDBStoredResult, error) {
	bad := &Error{Source: legacyPDBStoredSource, cause: ErrInvalidEvidence}
	index, ok := projection.TypedColumns(result, plan.schema)
	if !ok {
		return LegacyPDBStoredResult{}, bad
	}
	if len(result.Rows) == 0 {
		return LegacyPDBStoredResult{}, ErrLegacyPDBStoredScope
	}
	expected := map[string]string{
		"DBID": strconv.FormatInt(o.DatabaseID, 10), "DB_UNIQUE_NAME": o.DatabaseUniqueName,
		"INST_ID": strconv.FormatInt(o.InstanceID, 10), "PDB_CON_ID": strconv.FormatInt(o.ContainerID, 10),
		"PDB_UID": strconv.FormatInt(o.ContainerUID, 10), "PDB_NAME": o.PDBName,
	}
	facts := LegacyPDBStoredResult{Source: legacyPDBStoredSource, Options: o, Rows: make([]LegacyPDBStoredRow, 0, len(result.Rows))}
	seen := map[[2]string]bool{}
	for _, row := range result.Rows {
		get := func(name string) session.Value { return row[index[name]] }
		for column, want := range expected {
			if cell := get(column); cell.Null || cell.Text != want {
				return LegacyPDBStoredResult{}, ErrLegacyPDBStoredScope
			}
		}
		stored := LegacyPDBStoredRow{get("DB_SELECTOR"), get("STORED_PDB_UID"), get("SID"), get("NAME"), get("STORED_VALUE")}
		// An admitted PDB with no clauses still emits one left-join scope row.
		if len(result.Rows) == 1 && stored.DatabaseSelector.Null && stored.ContainerUID.Null &&
			stored.SID.Null && stored.Name.Null && stored.Value.Null {
			break
		}
		key := [2]string{stored.Name.Text, stored.SID.Text}
		if !validLegacyStoredRow(stored, o) || seen[key] {
			return LegacyPDBStoredResult{}, bad
		}
		seen[key] = true
		facts.Rows = append(facts.Rows, stored)
	}
	return facts, nil
}

func validLegacyStoredRow(r LegacyPDBStoredRow, o LegacyPDBStoredOptions) bool {
	return validPersistenceValue(r.Value) && !r.DatabaseSelector.Null && r.DatabaseSelector.Text == o.DatabaseUniqueName &&
		!r.ContainerUID.Null && r.ContainerUID.Text == strconv.FormatInt(o.ContainerUID, 10) &&
		!r.Name.Null && !r.SID.Null && validate([]string{r.Name.Text}, nil, []string{r.SID.Text}) == nil
}

// ReadLegacyPDBStored reads a bounded observation through the caller's admitted root.
func ReadLegacyPDBStored(ctx context.Context, reader Reader, req LegacyPDBStoredRequest) (LegacyPDBStoredResult, error) {
	plan, err := legacyPDBStoredPlan(req.Options)
	if err != nil {
		return LegacyPDBStoredResult{}, err
	}
	result, err := queryParameters(ctx, reader, req.Reference, plan)
	if err != nil {
		return LegacyPDBStoredResult{}, err
	}
	facts, err := decodeLegacyPDBStored(result, req.Options, plan)
	if err = errors.Join(err, ctx.Err()); err != nil {
		return LegacyPDBStoredResult{}, err
	}
	return facts, nil
}

// LegacyPDBStoredRows returns the caller-native cursor, including the scope row
// when an admitted PDB has no matching clauses.
func LegacyPDBStoredRows(ctx context.Context, q rowset.Queryer, o LegacyPDBStoredOptions) (*sql.Rows, error) {
	plan, err := legacyPDBStoredPlan(o)
	if err != nil {
		return nil, err
	}
	return open(ctx, q, plan)
}

// LegacyPDBStoredJSON returns a bounded raw observation with separate root provenance.
func LegacyPDBStoredJSON(ctx context.Context, q rowset.Queryer, o LegacyPDBStoredOptions, limits rowset.Limits) (json.RawMessage, error) {
	plan, err := legacyPDBStoredPlan(o)
	if err != nil {
		return nil, err
	}
	provenance := struct {
		Source  string                 `json:"source"`
		Options LegacyPDBStoredOptions `json:"options"`
	}{legacyPDBStoredSource, o}
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, plan.sql, plan.args...), plan.schema, limits, rowset.EnvelopeOptions{
		Provenance: provenance,
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(result session.Result) error {
			_, err := decodeLegacyPDBStored(result, o, plan)
			return err
		}),
	})
	return payload, projection.WrapEnvelopeError(err, func(stage string, cause error) error {
		if stage == "limits" || stage == "validate" {
			return cause
		}
		failure := &Error{Source: legacyPDBStoredSource, cause: cause}
		if stage == "query" {
			return projection.ClassifySourceError(failure)
		}
		return failure
	})
}

// CorroborateLegacyPDBStored returns only documented direct-PDB clauses whose
// complete name/SID/ordinal groups agree with separately collected root evidence.
// The caller verifies both observations describe the same configuration and
// physical database/member. Returned rows preserve the original source CON_ID.
func CorroborateLegacyPDBStored(ctx context.Context, o LegacyPDBStoredOptions, direct SPFileResult, root LegacyPDBStoredResult) (map[string][]SPFileParameter, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if _, err := legacyPDBStoredPlan(o); err != nil {
		return nil, err
	}
	if root.Source != legacyPDBStoredSource || root.Options != o {
		return nil, ErrLegacyPDBStoredScope
	}
	provenance := direct.Provenance
	if !pdbOverrideSource(provenance, "GV$SPPARAMETER", 12) || len(provenance.SIDs) != 0 ||
		!slices.Equal(provenance.Instances, []int64{o.InstanceID}) {
		return nil, ErrInvalidEvidence
	}
	rootClauses := map[string]map[string]session.Value{}
	for _, row := range root.Rows {
		if !validLegacyStoredRow(row, o) {
			return nil, ErrInvalidEvidence
		}
		if rootClauses[row.Name.Text] == nil {
			rootClauses[row.Name.Text] = map[string]session.Value{}
		}
		bySID := rootClauses[row.Name.Text]
		if _, duplicate := bySID[row.SID.Text]; duplicate {
			return nil, ErrInvalidEvidence
		}
		bySID[row.SID.Text] = row.Value
	}
	// Use the existing per-instance, raw ordinal and SID validation.
	member := PersistenceMember{InstanceID: o.InstanceID, Scope: PersistencePDB, Stored: direct}
	groups, reason, err := persistenceGroups(ctx, member)
	if err != nil {
		return nil, err
	}
	target := strconv.FormatInt(o.ContainerID, 10)
	if reason != "" || !pdbOverrideGroupsInScope(groups, provenance, target) {
		return nil, ErrInvalidEvidence
	}
	result := map[string][]SPFileParameter{}
	for key, group := range groups {
		// Exact PDB rows already belong to the documented path. Do not
		// corroborate a zero-scope group that could contradict them.
		if key.container == "0" && groups[persistenceKey{key.name, target}] == nil &&
			agreeLegacyStored(rootClauses[key.name], group.stored) {
			result[key.name] = clonePersistenceStored(group.stored)
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	return result, nil
}

func agreeLegacyStored(root map[string]session.Value, rows []SPFileParameter) bool {
	if len(root) == 0 || !explicitPDBClause(rows) {
		return false
	}
	direct := map[string][]SPFileParameter{}
	for _, row := range rows {
		// A legacy group must be entirely positive. Mixed or reset rows
		// cannot establish whether the internal table represents active state.
		if row.IsSpecified.Text != "TRUE" {
			return false
		}
		direct[row.SID.Text] = append(direct[row.SID.Text], row)
	}
	if len(root) != len(direct) {
		return false
	}
	for sid, clauses := range direct {
		raw, ok := root[sid]
		values, valid := legacyStoredValues(raw)
		if !ok || !valid || len(values) != len(clauses) {
			return false
		}
		for _, row := range clauses {
			ordinal, _ := persistenceOrdinal(row.Ordinal.Text)
			if ordinal < 1 || ordinal > int64(len(values)) || row.Value != values[ordinal-1] {
				return false
			}
		}
	}
	return true
}

// Accept the native scalar integer and quoted string/list encodings. Quotes
// inside an element are doubled. Unknown formats never corroborate an override.
func legacyStoredValues(raw session.Value) ([]session.Value, bool) {
	if raw.Null || raw.Text == "" {
		return nil, false
	}
	if _, err := strconv.ParseInt(raw.Text, 10, 64); err == nil {
		return []session.Value{raw}, true
	}
	var values []session.Value
	for rest := raw.Text; ; {
		if rest == "" || rest[0] != '\'' {
			return nil, false
		}
		var value strings.Builder
		rest = rest[1:]
		for {
			before, after, found := strings.Cut(rest, "'")
			if !found {
				return nil, false
			}
			value.WriteString(before)
			rest = after
			if !strings.HasPrefix(rest, "'") {
				break
			}
			value.WriteByte('\'')
			rest = rest[1:]
		}
		values = append(values, session.Value{Text: value.String(), Null: value.Len() == 0})
		if rest == "" {
			return values, true
		}
		if rest[0] != ',' {
			return nil, false
		}
		rest = rest[1:]
	}
}
