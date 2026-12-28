package objects

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func assertObjectDatasetJSON(t *testing.T, db *sql.DB, read func(rowset.Queryer) (jsontext.Value, error),
	want DatasetProvenance, names []string, rows [][]any, integers ...int) {
	t.Helper()
	data, err := read(db)
	var envelope struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       rowset.Table      `json:"data"`
	}
	columns := make([]rowset.Column, len(names))
	for i, name := range names {
		columns[i] = rowset.Column{Name: name, Kind: rowset.Text}
	}
	for _, i := range integers {
		columns[i].Kind = rowset.Integer
	}
	if err != nil || json.Unmarshal(data, &envelope) != nil ||
		!reflect.DeepEqual(envelope.Provenance, want) || !slices.Equal(envelope.Data.Columns, columns) ||
		!reflect.DeepEqual(envelope.Data.Rows, rows) {
		t.Fatalf("unexpected JSON: %s (%v)", data, err)
	}
}

func TestNameProvenanceSelection(t *testing.T) {
	for _, version := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1", "12.2", "18.4", "19.3", "21.3", "23.9", "23.26.4.1.0"} {
		const owner, table = "Mixed Owner", "Mixed Table"
		c := ConstraintsOptions{OracleVersion: version, Owner: owner, Table: table}
		sql, args, err := ConstraintNameProvenanceStatement(c)
		if err != nil || !strings.Contains(sql, "GENERATED AS GENERATED, INDEX_OWNER AS INDEX_OWNER, INDEX_NAME AS INDEX_NAME FROM DBA_CONSTRAINTS") ||
			!strings.Contains(sql, "NLSSORT(TABLE_NAME, 'NLS_SORT=BINARY')=NLSSORT(:2, 'NLS_SORT=BINARY')") ||
			strings.Contains(sql, table) || !slices.Equal(args, []any{owner, table}) {
			t.Fatalf("%s constraint selection: %q %v %v", version, sql, args, err)
		}
		sql, args, err = IndexNameProvenanceStatement(IndexNameProvenanceOptions{OracleVersion: version, Owner: owner})
		if err != nil || !strings.Contains(sql, "GENERATED AS GENERATED, TABLE_OWNER AS TABLE_OWNER, TABLE_NAME AS TABLE_NAME, INDEX_TYPE AS INDEX_TYPE, UNIQUENESS AS UNIQUENESS FROM DBA_INDEXES") ||
			!strings.Contains(sql, "NLSSORT(OWNER, 'NLS_SORT=BINARY')=NLSSORT(:1, 'NLS_SORT=BINARY')") ||
			strings.Contains(sql, owner) || !slices.Equal(args, []any{owner}) {
			t.Fatalf("%s index selection: %q %v %v", version, sql, args, err)
		}
		sql, _, err = ConstraintsStatement(c)
		if err != nil || strings.Contains(sql, "GENERATED") {
			t.Fatal("legacy constraint SQL changed", sql, err)
		}
		for _, level := range []IndexUsabilityLevel{IndexLevel, IndexPartitionLevel, IndexSubpartitionLevel} {
			sql, _, err = IndexUsabilityStatement(IndexUsabilityOptions{OracleVersion: version, Owner: owner, Level: level})
			if err != nil || strings.Contains(sql, "GENERATED") {
				t.Fatal("legacy index SQL changed", sql, err)
			}
		}
	}
	for _, version := range []string{"9.0", "19c", "26.0"} {
		sql, args, err := ConstraintNameProvenanceStatement(ConstraintsOptions{OracleVersion: version, Owner: "APP"})
		if !errors.Is(err, ErrUnsupportedVersion) || sql != "" || args != nil {
			t.Fatal(version, sql, args, err)
		}
		sql, args, err = IndexNameProvenanceStatement(IndexNameProvenanceOptions{OracleVersion: version, Owner: "APP"})
		if !errors.Is(err, ErrUnsupportedVersion) || sql != "" || args != nil {
			t.Fatal(version, sql, args, err)
		}
	}
}

func TestNameProvenanceTypedFacts(t *testing.T) {
	owner, table := session.Value{Text: "App"}, session.Value{Text: "Orders"}
	null := session.Value{Null: true}
	constraint := session.Result{
		Columns: []string{"OWNER", "TABLE_NAME", "CONSTRAINT_NAME", "CONSTRAINT_TYPE", "STATUS", "VALIDATED", "GENERATED", "INDEX_OWNER", "INDEX_NAME"},
		Rows: [][]session.Value{
			{owner, table, {Text: "PK"}, {Text: "P"}, {Text: "ENABLED"}, {Text: "VALIDATED"}, {Text: "USER NAME"}, owner, {Text: "Backing PK"}},
			{owner, table, {Text: "C1"}, {Text: "C"}, {Text: "ENABLED"}, {Text: "VALIDATED"}, {Text: "GENERATED NAME"}, null, null},
			{owner, table, {Text: "C2"}, {Text: "C"}, {Text: "DISABLED"}, {Text: "NOT VALIDATED"}, null, null, null},
		},
	}
	opts := ConstraintsOptions{OracleVersion: "19.3", Owner: owner.Text, Table: table.Text}
	decoded, err := DecodeConstraintNameProvenance(constraint, opts)
	if err != nil || decoded.Provenance.Complete || len(decoded.Rows) != 3 ||
		decoded.Rows[0].Generated.Text != "USER NAME" || decoded.Rows[0].IndexOwner != owner ||
		decoded.Rows[0].IndexName.Text != "Backing PK" || decoded.Rows[1].Generated.Text != "GENERATED NAME" ||
		!decoded.Rows[1].IndexName.Null || !decoded.Rows[2].Generated.Null {
		t.Fatal(decoded, err)
	}

	index := session.Result{
		Columns: []string{"OWNER", "INDEX_NAME", "STATUS", "PARTITIONED", "GENERATED", "TABLE_OWNER", "TABLE_NAME", "INDEX_TYPE", "UNIQUENESS"},
		Rows: [][]session.Value{
			{owner, {Text: "Ix"}, {Text: "N/A"}, {Text: "YES"}, {Text: "Y"}, {Text: "Foreign Owner"}, table, {Text: "NORMAL"}, {Text: "NONUNIQUE"}},
			{owner, {Text: "Ix2"}, {Text: "VALID"}, {Text: "NO"}, {Text: "N"}, owner, table, {Text: "NORMAL"}, {Text: "UNIQUE"}},
			{owner, {Text: "Ix3"}, {Text: "VALID"}, {Text: "NO"}, {Text: "unfamiliar"}, owner, table, {Text: "NORMAL"}, {Text: "UNIQUE"}},
			{owner, {Text: "Ix4"}, {Text: "VALID"}, {Text: "NO"}, null, owner, table, {Text: "NORMAL"}, {Text: "UNIQUE"}},
		},
	}
	iopts := IndexNameProvenanceOptions{OracleVersion: "23.26.4.1.0", Owner: owner.Text}
	ref, _ := reference.NewReference("unit", "objects", "index_names", 1)
	request := IndexNameProvenanceRequest{Options: iopts, Reference: ref}
	reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		if stmt.Reference != ref || !slices.Equal(stmt.Args, []any{owner.Text}) {
			t.Fatal(stmt)
		}
		return index, nil
	})
	got, err := ReadIndexNameProvenance(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || len(got.Rows) != 4 ||
		got.Rows[0].Generated.Text != "Y" || got.Rows[0].Partitioned == nil ||
		got.Rows[0].Partitioned.Text != "YES" || got.Rows[0].Partition != nil ||
		got.Rows[0].TableOwner.Text != "Foreign Owner" || got.Rows[0].Table != table ||
		got.Rows[1].Generated.Text != "N" || got.Rows[2].Generated.Text != "unfamiliar" ||
		!got.Rows[3].Generated.Null {
		t.Fatal(got, err)
	}
	index.Rows[3][0].Text = "APP"
	got, err = ReadIndexNameProvenance(t.Context(), reader, request)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	index.Rows = nil
	got, err = ReadIndexNameProvenance(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || got.Rows == nil || len(got.Rows) != 0 {
		t.Fatal(got, err)
	}
	denied := errors.New("ORA-01031: insufficient privileges")
	reader = func(context.Context, session.Statement) (session.Result, error) { return index, denied }
	got, err = ReadIndexNameProvenance(t.Context(), reader, request)
	if !errors.Is(err, denied) || got.Rows != nil {
		t.Fatal(got, err)
	}
}

func TestNameProvenanceNativeCursorAndJSON(t *testing.T) {
	options := ConstraintsOptions{OracleVersion: "9.2", Owner: "App"}
	columns := []string{"OWNER", "TABLE_NAME", "CONSTRAINT_NAME", "CONSTRAINT_TYPE", "STATUS", "VALIDATED", "GENERATED", "INDEX_OWNER", "INDEX_NAME"}
	fixture := testsql.Step{Columns: columns, Values: [][]driver.Value{
		{"App", "T", "C", "C", "ENABLED", "VALIDATED", nil, nil, nil},
	}}
	db, _ := testsql.New(t, fixture)
	rows, err := ConstraintNameProvenanceRows(t.Context(), db, options)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil || !slices.Equal(names, columns) || !rows.Next() {
		t.Fatal(names, err)
	}
	values := make([]sql.NullString, len(columns))
	destinations := make([]any, len(columns))
	for i := range values {
		destinations[i] = &values[i]
	}
	if err := rows.Scan(destinations...); err != nil || values[6].Valid || values[7].Valid || values[8].Valid {
		t.Fatal(values, err)
	}
	if rows.Next() || rows.Err() != nil || rows.Close() != nil {
		t.Fatal("unexpected cursor completion", rows.Err())
	}
	db, _ = testsql.New(t, fixture)
	assertObjectDatasetJSON(t, db, func(q rowset.Queryer) (jsontext.Value, error) {
		return ConstraintNameProvenanceJSON(t.Context(), q, options, rowset.Limits{})
	}, DatasetProvenance{Source: "DBA_CONSTRAINTS", OracleMajor: 9, Scope: "connected_container_exact_owner_dba_dictionary", Owner: "App", Complete: true},
		columns, [][]any{{"App", "T", "C", "C", "ENABLED", "VALIDATED", nil, nil, nil}})
	explicit := testsql.Step{Columns: columns, Values: [][]driver.Value{
		{"App", "Orders", "Named PK", "P", "ENABLED", "VALIDATED", "USER NAME", "Index Owner", "Backing Index"},
		{"App", "Orders", "Generated Check", "C", "DISABLED", "NOT VALIDATED", "GENERATED NAME", nil, nil},
	}}
	db, _ = testsql.New(t, explicit)
	assertObjectDatasetJSON(t, db, func(q rowset.Queryer) (jsontext.Value, error) {
		return ConstraintNameProvenanceJSON(t.Context(), q, ConstraintsOptions{OracleVersion: "19.3", Owner: "App", Table: "Orders"}, rowset.Limits{})
	}, DatasetProvenance{Source: "DBA_CONSTRAINTS", OracleMajor: 19, Scope: "connected_container_exact_owner_dba_dictionary", Owner: "App", Table: "Orders", Complete: true},
		columns, [][]any{
			{"App", "Orders", "Named PK", "P", "ENABLED", "VALIDATED", "USER NAME", "Index Owner", "Backing Index"},
			{"App", "Orders", "Generated Check", "C", "DISABLED", "NOT VALIDATED", "GENERATED NAME", nil, nil},
		})
	indexColumns := []string{"OWNER", "INDEX_NAME", "STATUS", "PARTITIONED", "GENERATED", "TABLE_OWNER", "TABLE_NAME", "INDEX_TYPE", "UNIQUENESS"}
	db, _ = testsql.New(t, testsql.Step{Columns: indexColumns, Values: [][]driver.Value{
		{"App", "Ix", "N/A", "YES", "Y", "Foreign Owner", "Orders", "NORMAL", "NONUNIQUE"},
		{"App", "Ix2", "VALID", "NO", nil, "App", "Items", "BITMAP", "UNIQUE"},
	}})
	assertObjectDatasetJSON(t, db, func(q rowset.Queryer) (jsontext.Value, error) {
		return IndexNameProvenanceJSON(t.Context(), q, IndexNameProvenanceOptions{OracleVersion: "19.3", Owner: "App"}, rowset.Limits{})
	}, DatasetProvenance{Source: "DBA_INDEXES", OracleMajor: 19, Scope: "connected_container_exact_owner_dba_dictionary", Owner: "App", Complete: true},
		indexColumns, [][]any{
			{"App", "Ix", "N/A", "YES", "Y", "Foreign Owner", "Orders", "NORMAL", "NONUNIQUE"},
			{"App", "Ix2", "VALID", "NO", nil, "App", "Items", "BITMAP", "UNIQUE"},
		})
	db, _ = testsql.New(t, testsql.Step{Columns: indexColumns, Values: [][]driver.Value{
		{"App", "Ix", "VALID", "NO", "Y", "App", "T", "NORMAL", "NONUNIQUE"},
		{"APP", "Ix2", "VALID", "NO", "N", "App", "T", "NORMAL", "NONUNIQUE"},
	}})
	data, err := IndexNameProvenanceJSON(t.Context(), db, IndexNameProvenanceOptions{OracleVersion: "19.3", Owner: "App"}, rowset.Limits{})
	if !errors.Is(err, ErrInvalidEvidence) || data != nil {
		t.Fatal(string(data), err)
	}
}
