package objects

import (
	"context"
	"database/sql/driver"
	"encoding/json/jsontext"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestPublicSynonymMaintenanceReleaseSelection(t *testing.T) {
	for _, tc := range []struct {
		version string
		modern  bool
	}{
		{"9.2.0.8", false}, {"10.1.0.5", false}, {"10.2.0.5", false}, {"11.1.0.7", false}, {"11.2.0.4", false},
		{"12.1.0.1", false}, {"12.1", false}, {"12.1.0.2", true}, {"12.2.0.1", true},
		{"18.4", true}, {"19.3", true}, {"21.3", true}, {"23.9", true}, {"23.26.4.1.0", true},
	} {
		options := PublicSynonymMaintenanceOptions{OracleVersion: tc.version, TargetOwner: "Case Owner"}
		got, args, err := PublicSynonymMaintenanceStatement(options)
		if err != nil || !slices.Equal(args, []any{"PUBLIC", "Case Owner"}) ||
			strings.Contains(got, "Case Owner") || strings.ContainsAny(got, "@;") ||
			strings.Contains(got, "ORIGIN_CON_ID") != tc.modern || strings.Contains(got, "ORACLE_MAINTAINED") != tc.modern ||
			!strings.Contains(got, "FROM SYS.DBA_SYNONYMS s") || strings.Count(got, "FROM SYS.DBA_OBJECTS o") != 2 ||
			!strings.Contains(got, "'OPERATOR'") || !strings.Contains(got, "SELECT o.OBJECT_NAME,") ||
			!strings.Contains(got, "GROUP BY o.OBJECT_NAME, NLSSORT(o.OBJECT_NAME, 'NLS_SORT=BINARY')") ||
			!strings.Contains(got, "s.OBJECT_NAME = d.SYNONYM_NAME") ||
			!strings.Contains(got, "NLSSORT(s.OBJECT_NAME, 'NLS_SORT=BINARY') = NLSSORT(d.SYNONYM_NAME, 'NLS_SORT=BINARY')") ||
			!strings.Contains(got, "d.DB_LINK IS NULL AND t.TARGET_OWNER_KEY") ||
			!strings.Contains(got, "CASE WHEN COUNT(*) = 1 THEN MIN") ||
			strings.Contains(got, "PACKAGE BODY") || strings.Contains(got, "TYPE BODY") {
			t.Fatalf("%s: %q %v %v", tc.version, got, args, err)
		}
		before, _, err := SynonymsStatement(SynonymsOptions{OracleVersion: tc.version, Owner: "PUBLIC"})
		if err != nil || strings.Contains(before, "DBA_OBJECTS") || strings.Contains(before, "ORIGIN_CON_ID") {
			t.Fatal("legacy declaration query changed", before, err)
		}
	}
	for _, version := range []string{"9.0", "19c", "26.0"} {
		got, args, err := PublicSynonymMaintenanceStatement(PublicSynonymMaintenanceOptions{OracleVersion: version})
		if !errors.Is(err, ErrUnsupportedVersion) || got != "" || args != nil {
			t.Fatal(version, got, args, err)
		}
	}
}

var publicSynonymModernColumns = []string{
	"OWNER", "SYNONYM_NAME", "TABLE_OWNER", "TABLE_NAME", "DB_LINK", "SYNONYM_OBJECT_MATCH_COUNT",
	"SYNONYM_OBJECT_TYPE", "TARGET_OBJECT_MATCH_COUNT", "TARGET_OBJECT_TYPE", "ORIGIN_CON_ID",
	"SYNONYM_ORACLE_MAINTAINED", "TARGET_ORACLE_MAINTAINED",
}

func TestPublicSynonymMaintenanceViews(t *testing.T) {
	owner := session.Value{Text: "PUBLIC"}
	dest := session.Value{Text: "Case Owner"}
	nilValue := session.Value{Null: true}
	rows := session.Result{Columns: publicSynonymModernColumns, Rows: [][]session.Value{
		{owner, {Text: "Both"}, dest, {Text: "P"}, nilValue, {Text: "1"}, {Text: "SYNONYM"}, {Text: "1"}, {Text: "PACKAGE"}, {Text: "1"}, {Text: "Y"}, {Text: "N"}},
		{owner, {Text: "Hidden"}, dest, {Text: "T"}, nilValue, {Text: "0"}, nilValue, {Text: "0"}, nilValue, {Text: "1"}, nilValue, nilValue},
		{owner, {Text: "Ambiguous"}, dest, {Text: "MV"}, nilValue, {Text: "1"}, {Text: "SYNONYM"}, {Text: "2"}, nilValue, {Text: "1"}, {Text: "U"}, nilValue},
		{owner, {Text: "Operator"}, dest, {Text: "OP"}, nilValue, {Text: "1"}, {Text: "SYNONYM"}, {Text: "1"}, {Text: "OPERATOR"}, {Text: "1"}, {Text: "N"}, {Text: "Y"}},
		{owner, {Text: "Remote"}, dest, {Text: "T"}, {Text: "DBLINK"}, {Text: "1"}, {Text: "SYNONYM"}, nilValue, nilValue, {Text: "1"}, nilValue, nilValue},
		{owner, {Text: "Chain"}, dest, {Text: "NEXT"}, nilValue, {Text: "1"}, {Text: "SYNONYM"}, {Text: "1"}, {Text: "SYNONYM"}, {Text: "1"}, nilValue, {Text: "Y"}},
	}}
	opts := PublicSynonymMaintenanceOptions{OracleVersion: "23.26.4.1.0", TargetOwner: dest.Text}
	ref, err := reference.NewReference("unit", "objects", "public_synonym_maintenance", 1)
	if err != nil {
		t.Fatal(err)
	}
	request := PublicSynonymMaintenanceRequest{Options: opts, Reference: ref}
	reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		if stmt.Reference != ref || !slices.Equal(stmt.Args, []any{"PUBLIC", dest.Text}) {
			t.Fatal(stmt)
		}
		return rows, nil
	})
	got, err := ReadPublicSynonymMaintenance(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || len(got.Rows) != 6 {
		t.Fatal(got, err)
	}
	both, hidden, ambiguous := got.Rows[0], got.Rows[1], got.Rows[2]
	operator, remote, chain := got.Rows[3], got.Rows[4], got.Rows[5]
	if both.SynonymObject.OracleMaintained.Text != "Y" || both.TargetObject.OracleMaintained.Text != "N" ||
		both.OriginContainerID.Text != "1" || hidden.TargetObject.MatchCount.Text != "0" ||
		hidden.TargetObject.OracleMaintained == nil || !hidden.TargetObject.OracleMaintained.Null ||
		ambiguous.TargetObject.MatchCount.Text != "2" || !ambiguous.TargetObject.Type.Null ||
		ambiguous.SynonymObject.OracleMaintained.Text != "U" ||
		operator.TargetObject.Type.Text != "OPERATOR" || operator.TargetObject.OracleMaintained.Text != "Y" ||
		!remote.TargetObject.MatchCount.Null || remote.DBLink.Text != "DBLINK" ||
		chain.TargetObject.Type.Text != "SYNONYM" || chain.TargetObject.OracleMaintained.Text != "Y" {
		t.Fatal(got.Rows)
	}
	rows.Rows[4][2].Text = "CASE OWNER"
	got, err = ReadPublicSynonymMaintenance(t.Context(), reader, request)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	rows.Rows = nil
	got, err = ReadPublicSynonymMaintenance(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || got.Rows == nil || len(got.Rows) != 0 {
		t.Fatal(got, err)
	}
	denied := errors.New("ORA-00942")
	reader = func(context.Context, session.Statement) (session.Result, error) { return rows, denied }
	got, err = ReadPublicSynonymMaintenance(t.Context(), reader, request)
	if !errors.Is(err, denied) || got.Rows != nil {
		t.Fatal(got, err)
	}
}

func TestPublicSynonymMaintenanceModernJSON(t *testing.T) {
	options := PublicSynonymMaintenanceOptions{OracleVersion: "23.26.4.1.0", TargetOwner: "APP"}
	db, state := testsql.New(t, testsql.Step{Columns: publicSynonymModernColumns, Values: [][]driver.Value{
		{"PUBLIC", "Local", "APP", "Orders", nil, int64(1), "SYNONYM", int64(1), "TABLE", "3", "Y", "N"},
		{"PUBLIC", "Missing", "APP", "Items", nil, int64(1), "SYNONYM", int64(0), nil, "7", "N", nil},
		{"PUBLIC", "Remote", "APP", "Prices", "REMOTE", int64(1), "SYNONYM", nil, nil, nil, nil, nil},
	}})
	assertObjectDatasetJSON(t, db, func(q rowset.Queryer) (jsontext.Value, error) {
		return PublicSynonymMaintenanceJSON(t.Context(), q, options, rowset.Limits{})
	}, DatasetProvenance{Source: "DBA_SYNONYMS+DBA_OBJECTS", OracleMajor: 23, Scope: "connected_container_public_synonym_object_maintenance", Owner: "PUBLIC", Owners: []string{"APP"}, Complete: true},
		publicSynonymModernColumns, [][]any{
			{"PUBLIC", "Local", "APP", "Orders", nil, float64(1), "SYNONYM", float64(1), "TABLE", "3", "Y", "N"},
			{"PUBLIC", "Missing", "APP", "Items", nil, float64(1), "SYNONYM", float64(0), nil, "7", "N", nil},
			{"PUBLIC", "Remote", "APP", "Prices", "REMOTE", float64(1), "SYNONYM", nil, nil, nil, nil, nil},
		}, 5, 7)
	if state.Closed() != 1 {
		t.Fatal("modern JSON did not close its cursor")
	}
}

func TestPublicSynonymMaintenanceLegacyAndNativeTransports(t *testing.T) {
	options := PublicSynonymMaintenanceOptions{OracleVersion: "11.2.0.4"}
	fixture := testsql.Step{Columns: publicSynonymModernColumns[:9], Values: [][]driver.Value{
		{"PUBLIC", "S", "APP", "T", nil, int64(1), "SYNONYM", int64(1), "TABLE"},
	}}
	db, state := testsql.New(t, fixture)
	cursor, err := PublicSynonymMaintenanceRows(t.Context(), db, options)
	if err != nil {
		t.Fatal(err)
	}
	cols, err := cursor.Columns()
	if err != nil || !slices.Equal(cols, fixture.Columns) || !cursor.Next() {
		t.Fatal(cols, err)
	}
	if err := cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, fixture)
	assertObjectDatasetJSON(t, db, func(q rowset.Queryer) (jsontext.Value, error) {
		return PublicSynonymMaintenanceJSON(t.Context(), q, options, rowset.Limits{})
	}, DatasetProvenance{Source: "DBA_SYNONYMS+DBA_OBJECTS", OracleMajor: 11, Scope: "connected_container_public_synonym_object_maintenance", Owner: "PUBLIC", Complete: true},
		fixture.Columns, [][]any{{"PUBLIC", "S", "APP", "T", nil, float64(1), "SYNONYM", float64(1), "TABLE"}}, 5, 7)
	if state.Closed() != 1 {
		t.Fatal("legacy JSON did not close its cursor")
	}
	raw := session.Result{Columns: fixture.Columns, Rows: [][]session.Value{
		{{Text: "PUBLIC"}, {Text: "S"}, {Text: "APP"}, {Text: "T"}, {Null: true}, {Text: "1"}, {Text: "SYNONYM"}, {Text: "1"}, {Text: "TABLE"}},
	}}
	decoded, err := DecodePublicSynonymMaintenance(raw, options)
	if err != nil || decoded.Provenance.Complete || len(decoded.Rows) != 1 ||
		decoded.Rows[0].OriginContainerID != nil || decoded.Rows[0].TargetObject.OracleMaintained != nil {
		t.Fatal(decoded, err)
	}
	raw.Rows[0][8].Text = "PACKAGE BODY"
	if value, err := DecodePublicSynonymMaintenance(raw, options); !errors.Is(err, ErrInvalidEvidence) || value.Rows != nil {
		t.Fatal(value, err)
	}
	fixture.Values = append(fixture.Values, []driver.Value{"PUBLIC", "R", "APP", "T", "LINK", int64(1), "SYNONYM", int64(1), "TABLE"})
	db, state = testsql.New(t, fixture)
	common, err := PublicSynonymMaintenanceJSON(t.Context(), db, options, rowset.Limits{})
	if !errors.Is(err, ErrInvalidEvidence) || common != nil || state.Closed() != 1 {
		t.Fatal(string(common), state.Closed(), err)
	}
}
