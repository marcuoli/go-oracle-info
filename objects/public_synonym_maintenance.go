package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"slices"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// SynonymObjectMaintenance retains visible dictionary evidence about one endpoint
// of a synonym declaration. MatchCount is exact decimal text, with SQL NULL
// when a direct target was skipped. Type and maintained flag describe a unique
// match only. A nil maintained flag means the column was omitted by the selector.
type SynonymObjectMaintenance struct {
	MatchCount       session.Value
	Type             session.Value
	OracleMaintained *session.Value
}

// PublicSynonymMaintenance retains a PUBLIC synonym declaration and independent
// maintenance evidence for the synonym object and its immediate local target.
type PublicSynonymMaintenance struct {
	Synonym
	OriginContainerID *session.Value
	SynonymObject     SynonymObjectMaintenance
	TargetObject      SynonymObjectMaintenance
}

// PublicSynonymMaintenanceOptions supplies the observed numeric Oracle release.
// An optional exact TargetOwner narrows the declared target owner.
type PublicSynonymMaintenanceOptions struct {
	OracleVersion string
	TargetOwner   string
}

// PublicSynonymMaintenanceRequest supplies the options and caller reference.
type PublicSynonymMaintenanceRequest struct {
	Options   PublicSynonymMaintenanceOptions
	Reference reference.Reference
}

// PublicSynonymMaintenanceResult retains scoped PUBLIC declarations and provenance.
type PublicSynonymMaintenanceResult struct {
	Provenance DatasetProvenance
	Rows       []PublicSynonymMaintenance
}

const publicSynonymObjectsSource = "DBA_SYNONYMS+DBA_OBJECTS"

// The SQL reference admits these object types for CREATE SYNONYM. Implementation
// objects such as PACKAGE BODY, TYPE BODY, indexes and subobjects cannot supply
// the target's maintenance status. Each exact owner/name match is counted
// separately, including a materialized view and a visible same-named table.
var synonymTargetTypes = [...]string{
	"TABLE", "VIEW", "SEQUENCE", "PROCEDURE", "FUNCTION", "PACKAGE",
	"MATERIALIZED VIEW", "JAVA CLASS", "TYPE", "OPERATOR", "SYNONYM",
}

// Retain the dictionary object name in the synonym aggregation and join.
// Grouping and joining only by the derived sort key hid visible PUBLIC
// objects on a qualified Oracle 26ai Autonomous connection.
const publicSynonymObjectQuery = `WITH declared AS (
    SELECT s.OWNER, s.SYNONYM_NAME, s.TABLE_OWNER, s.TABLE_NAME, s.DB_LINK{origin_declaration},
           NLSSORT(s.SYNONYM_NAME, 'NLS_SORT=BINARY') AS SYNONYM_KEY,
           NLSSORT(s.TABLE_OWNER, 'NLS_SORT=BINARY') AS TARGET_OWNER_KEY,
           NLSSORT(s.TABLE_NAME, 'NLS_SORT=BINARY') AS TARGET_NAME_KEY
    FROM SYS.DBA_SYNONYMS s
    WHERE NLSSORT(s.OWNER, 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY'){target_owner_filter}
),
local_targets AS (
    SELECT DISTINCT TARGET_OWNER_KEY, TARGET_NAME_KEY
    FROM declared
    WHERE DB_LINK IS NULL AND TABLE_OWNER IS NOT NULL AND TABLE_NAME IS NOT NULL
),
synonym_objects AS (
    SELECT o.OBJECT_NAME,
           COUNT(*) AS MATCH_COUNT,
           CASE WHEN COUNT(*) = 1 THEN MIN(o.OBJECT_TYPE) END AS OBJECT_TYPE{flag_evidence}
    FROM SYS.DBA_OBJECTS o
    WHERE NLSSORT(o.OWNER, 'NLS_SORT=BINARY') = NLSSORT('PUBLIC', 'NLS_SORT=BINARY')
      AND o.SUBOBJECT_NAME IS NULL AND o.OBJECT_TYPE = 'SYNONYM'
    GROUP BY o.OBJECT_NAME, NLSSORT(o.OBJECT_NAME, 'NLS_SORT=BINARY')
),
target_objects AS (
    SELECT k.TARGET_OWNER_KEY, k.TARGET_NAME_KEY, COUNT(*) AS MATCH_COUNT,
           CASE WHEN COUNT(*) = 1 THEN MIN(o.OBJECT_TYPE) END AS OBJECT_TYPE{flag_evidence}
    FROM SYS.DBA_OBJECTS o
    JOIN local_targets k ON NLSSORT(o.OWNER, 'NLS_SORT=BINARY') = k.TARGET_OWNER_KEY
                       AND NLSSORT(o.OBJECT_NAME, 'NLS_SORT=BINARY') = k.TARGET_NAME_KEY
    WHERE o.SUBOBJECT_NAME IS NULL AND o.OBJECT_TYPE IN {target_types}
    GROUP BY k.TARGET_OWNER_KEY, k.TARGET_NAME_KEY
)
SELECT d.OWNER AS OWNER, d.SYNONYM_NAME AS SYNONYM_NAME,
       d.TABLE_OWNER AS TABLE_OWNER, d.TABLE_NAME AS TABLE_NAME, d.DB_LINK AS DB_LINK,
       NVL(s.MATCH_COUNT, 0) AS SYNONYM_OBJECT_MATCH_COUNT, s.OBJECT_TYPE AS SYNONYM_OBJECT_TYPE,
       CASE WHEN d.DB_LINK IS NULL AND d.TABLE_OWNER IS NOT NULL AND d.TABLE_NAME IS NOT NULL
            THEN NVL(t.MATCH_COUNT, 0) END AS TARGET_OBJECT_MATCH_COUNT,
       t.OBJECT_TYPE AS TARGET_OBJECT_TYPE{origin_select}{flag_select}
FROM declared d
LEFT JOIN synonym_objects s ON s.OBJECT_NAME = d.SYNONYM_NAME
                           AND NLSSORT(s.OBJECT_NAME, 'NLS_SORT=BINARY') = NLSSORT(d.SYNONYM_NAME, 'NLS_SORT=BINARY')
LEFT JOIN target_objects t ON d.DB_LINK IS NULL AND t.TARGET_OWNER_KEY = d.TARGET_OWNER_KEY
                         AND t.TARGET_NAME_KEY = d.TARGET_NAME_KEY
ORDER BY d.SYNONYM_KEY, d.TARGET_OWNER_KEY, d.TARGET_NAME_KEY`

func publicSynonymMaintenancePlan(options PublicSynonymMaintenanceOptions) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	args := []any{"PUBLIC"}
	provenance := DatasetProvenance{
		Source: publicSynonymObjectsSource, OracleMajor: major,
		Scope: "connected_container_public_synonym_object_maintenance", Owner: "PUBLIC",
	}
	filter := ""
	if options.TargetOwner != "" {
		if _, err := QuoteIdentifier(options.TargetOwner); err != nil {
			return datasetSelection{}, ErrInvalidRequest
		}
		filter = " AND NLSSORT(s.TABLE_OWNER, 'NLS_SORT=BINARY') = NLSSORT(:2, 'NLS_SORT=BINARY')"
		args = append(args, options.TargetOwner)
		provenance.Owners = []string{options.TargetOwner}
	}
	schema := []rowset.Column{
		{Name: "OWNER", Kind: rowset.Text},
		{Name: "SYNONYM_NAME", Kind: rowset.Text},
		{Name: "TABLE_OWNER", Kind: rowset.Text},
		{Name: "TABLE_NAME", Kind: rowset.Text},
		{Name: "DB_LINK", Kind: rowset.Text},
		{Name: "SYNONYM_OBJECT_MATCH_COUNT", Kind: rowset.Integer},
		{Name: "SYNONYM_OBJECT_TYPE", Kind: rowset.Text},
		{Name: "TARGET_OBJECT_MATCH_COUNT", Kind: rowset.Integer},
		{Name: "TARGET_OBJECT_TYPE", Kind: rowset.Text},
	}
	originDeclaration, originSelect, flagEvidence, flagSelect := "", "", "", ""
	version, _ := oracleversion.Parse(options.OracleVersion)
	// The reviewed 12.1 multitenant layout is admitted at 12.1.0.2 and later.
	if major > 12 || major == 12 && (version[1] == 2 || version[2] > 0 || version[3] >= 2) {
		originDeclaration = ", s.ORIGIN_CON_ID"
		originSelect = ", d.ORIGIN_CON_ID AS ORIGIN_CON_ID"
		flagEvidence = ", CASE WHEN COUNT(*) = 1 THEN MIN(o.ORACLE_MAINTAINED) END AS ORACLE_MAINTAINED"
		flagSelect = ", s.ORACLE_MAINTAINED AS SYNONYM_ORACLE_MAINTAINED, t.ORACLE_MAINTAINED AS TARGET_ORACLE_MAINTAINED"
		schema = append(schema,
			rowset.Column{Name: "ORIGIN_CON_ID", Kind: rowset.Text},
			rowset.Column{Name: "SYNONYM_ORACLE_MAINTAINED", Kind: rowset.Text},
			rowset.Column{Name: "TARGET_ORACLE_MAINTAINED", Kind: rowset.Text},
		)
	}
	sql := strings.NewReplacer(
		"{target_owner_filter}", filter, "{origin_declaration}", originDeclaration,
		"{origin_select}", originSelect, "{flag_evidence}", flagEvidence, "{flag_select}", flagSelect,
		"{target_types}", "('"+strings.Join(synonymTargetTypes[:], "', '")+"')",
	).Replace(publicSynonymObjectQuery)
	return datasetSelection{sql: sql, args: args, schema: schema, provenance: provenance}, nil
}

// PublicSynonymMaintenanceStatement selects PUBLIC declarations and matching
// object metadata with exact binary keys. DB_LINK is retained as declaration data.
func PublicSynonymMaintenanceStatement(options PublicSynonymMaintenanceOptions) (string, []any, error) {
	p, err := publicSynonymMaintenancePlan(options)
	return p.sql, p.args, err
}

// DecodePublicSynonymMaintenance validates the selection without asserting transport completion.
func DecodePublicSynonymMaintenance(result session.Result, options PublicSynonymMaintenanceOptions) (PublicSynonymMaintenanceResult, error) {
	p, err := publicSynonymMaintenancePlan(options)
	if err != nil {
		return PublicSynonymMaintenanceResult{}, err
	}
	rows, err := decodePublicSynonymMaintenance(result, p)
	if err != nil {
		return PublicSynonymMaintenanceResult{}, err
	}
	return PublicSynonymMaintenanceResult{Provenance: p.provenance, Rows: rows}, nil
}

func decodePublicSynonymMaintenance(result session.Result, p datasetSelection) ([]PublicSynonymMaintenance, error) {
	cols, err := datasetColumns(result, p, "SYNONYM_OBJECT_MATCH_COUNT", "TARGET_OBJECT_MATCH_COUNT")
	if err != nil {
		return nil, err
	}
	facts := make([]PublicSynonymMaintenance, len(result.Rows))
	for i, row := range result.Rows {
		declaration := synonymDictionaryRow(row, cols)
		fact := PublicSynonymMaintenance{
			Synonym: declaration, OriginContainerID: optionalDictionaryValue(row, cols, "ORIGIN_CON_ID"),
			SynonymObject: SynonymObjectMaintenance{
				MatchCount: row[cols["SYNONYM_OBJECT_MATCH_COUNT"]], Type: row[cols["SYNONYM_OBJECT_TYPE"]],
				OracleMaintained: optionalDictionaryValue(row, cols, "SYNONYM_ORACLE_MAINTAINED"),
			},
			TargetObject: SynonymObjectMaintenance{
				MatchCount: row[cols["TARGET_OBJECT_MATCH_COUNT"]], Type: row[cols["TARGET_OBJECT_TYPE"]],
				OracleMaintained: optionalDictionaryValue(row, cols, "TARGET_ORACLE_MAINTAINED"),
			},
		}
		if !validPublicSynonymMaintenance(fact, p.provenance) {
			return nil, ErrInvalidEvidence
		}
		facts[i] = fact
	}
	return facts, nil
}

func validPublicSynonymMaintenance(fact PublicSynonymMaintenance, provenance DatasetProvenance) bool {
	if fact.Owner.Null || fact.Owner.Text != provenance.Owner || !dictionaryIdentity(fact.Name) {
		return false
	}
	if len(provenance.Owners) != 0 && (fact.TargetOwner.Null || fact.TargetOwner.Text != provenance.Owners[0]) {
		return false
	}
	if origin := fact.OriginContainerID; origin != nil && !origin.Null && !numeric.IsUnsignedInteger(origin.Text) {
		return false
	}
	direct := fact.DBLink.Null && !fact.TargetOwner.Null && !fact.TargetName.Null
	return validSynonymMaintenanceObject(fact.SynonymObject, true) &&
		(fact.SynonymObject.Type.Null || fact.SynonymObject.Type.Text == "SYNONYM") &&
		validSynonymMaintenanceObject(fact.TargetObject, direct) &&
		(fact.TargetObject.Type.Null || slices.Contains(synonymTargetTypes[:], fact.TargetObject.Type.Text))
}

func validSynonymMaintenanceObject(object SynonymObjectMaintenance, lookedUp bool) bool {
	if object.MatchCount.Null == lookedUp {
		return false
	}
	if lookedUp && strings.TrimLeft(object.MatchCount.Text, "0") == "1" {
		return dictionaryIdentity(object.Type)
	}
	return object.Type.Null && (object.OracleMaintained == nil || object.OracleMaintained.Null)
}

// ReadPublicSynonymMaintenance executes one complete read on the admitted handle.
func ReadPublicSynonymMaintenance(ctx context.Context, reader Reader, request PublicSynonymMaintenanceRequest) (PublicSynonymMaintenanceResult, error) {
	p, err := publicSynonymMaintenancePlan(request.Options)
	if err != nil {
		return PublicSynonymMaintenanceResult{}, err
	}
	rows, err := readScopedDictionary(ctx, reader, request.Reference, p, decodePublicSynonymMaintenance)
	if err != nil {
		return PublicSynonymMaintenanceResult{}, err
	}
	p.provenance.Complete = true
	return PublicSynonymMaintenanceResult{Provenance: p.provenance, Rows: rows}, nil
}

// PublicSynonymMaintenanceRows returns the caller's native cursor.
func PublicSynonymMaintenanceRows(ctx context.Context, q rowset.Queryer, options PublicSynonymMaintenanceOptions) (*sql.Rows, error) {
	p, err := publicSynonymMaintenancePlan(options)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// PublicSynonymMaintenanceJSON owns a separate bounded cursor and returns complete JSON.
func PublicSynonymMaintenanceJSON(ctx context.Context, q rowset.Queryer, options PublicSynonymMaintenanceOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := publicSynonymMaintenancePlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodePublicSynonymMaintenance(result, p)
		return err
	})
}
