package objects

import (
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestCertificationDictionarySelection(t *testing.T) {
	versions := []string{"9.2.0.8", "10.1.0.5", "10.2.0.5", "11.1.0.7", "11.2.0.4", "12.1.0.2", "12.2.0.1", "18.4", "19.32", "21.3", "23.9", "23.26.4"}
	for _, version := range versions {
		sql, args, err := ConstraintsStatement(ConstraintsOptions{OracleVersion: version, Owner: "Mixed Owner", Table: "Mixed Table"})
		if err != nil || !strings.Contains(sql, "FROM DBA_CONSTRAINTS") ||
			!strings.Contains(sql, "STATUS AS STATUS, VALIDATED AS VALIDATED") ||
			strings.Contains(sql, "Mixed") || !reflect.DeepEqual(args, []any{"Mixed Owner", "Mixed Table"}) {
			t.Fatalf("%s: %q %v %v", version, sql, args, err)
		}
		for level, source := range map[IndexUsabilityLevel]string{
			IndexLevel: "DBA_INDEXES", IndexPartitionLevel: "DBA_IND_PARTITIONS", IndexSubpartitionLevel: "DBA_IND_SUBPARTITIONS",
		} {
			sql, args, err := IndexUsabilityStatement(IndexUsabilityOptions{OracleVersion: version, Owner: "Mixed Owner", Level: level})
			if err != nil || !strings.Contains(sql, "FROM "+source+" WHERE") ||
				strings.Contains(sql, "INDEX_OWNER AS INDEX_OWNER") != (level != IndexLevel) ||
				strings.Contains(sql, "SUBPARTITION_NAME AS SUBPARTITION_NAME") != (level == IndexSubpartitionLevel) ||
				!reflect.DeepEqual(args, []any{"Mixed Owner"}) {
				t.Fatalf("%s %s: %q %v %v", version, level, sql, args, err)
			}
		}
		sql, args, err = SynonymsStatement(SynonymsOptions{OracleVersion: version, Owner: "PUBLIC"})
		if err != nil || !strings.Contains(sql, "DB_LINK AS DB_LINK FROM DBA_SYNONYMS") || strings.ContainsAny(sql, "@;") ||
			!reflect.DeepEqual(args, []any{"PUBLIC"}) {
			t.Fatalf("%s: %q %v %v", version, sql, args, err)
		}
	}
	for _, version := range []string{"9.0", "12.9", "19c", "26.0", "0.0"} {
		sql, args, err := SynonymsStatement(SynonymsOptions{OracleVersion: version, Owner: "PUBLIC"})
		if !errors.Is(err, ErrUnsupportedVersion) || sql != "" || args != nil {
			t.Fatal(version, sql, args, err)
		}
	}
}

func TestCertificationConstraintRead(t *testing.T) {
	options := ConstraintsOptions{OracleVersion: "19.32", Owner: "Mixed Owner", Table: "Mixed Table"}
	ref, _ := reference.NewReference("unit", "objects", "constraints", 1)
	input := session.Result{
		Columns: []string{"OWNER", "TABLE_NAME", "CONSTRAINT_NAME", "CONSTRAINT_TYPE", "STATUS", "VALIDATED"},
		Rows: [][]session.Value{
			{{Text: options.Owner}, {Text: options.Table}, {Text: "I"}, {Text: "P"}, {Text: "ENABLED"}, {Text: "NOT VALIDATED"}},
			{{Text: options.Owner}, {Text: options.Table}, {Text: "J"}, {Text: "R"}, {Text: "DISABLED"}, {Text: "VALIDATED"}},
		},
	}
	request := ConstraintsRequest{Options: options, Reference: ref}
	calls := 0
	reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		calls++
		if stmt.Reference != ref || !reflect.DeepEqual(stmt.Args, []any{options.Owner, options.Table}) {
			t.Fatal(stmt)
		}
		return input, nil
	})
	result, err := ReadConstraints(t.Context(), reader, request)
	if err != nil || calls != 1 || !result.Provenance.Complete || len(result.Rows) != 2 ||
		result.Rows[0].Status.Text != "ENABLED" || result.Rows[0].Validated.Text != "NOT VALIDATED" ||
		result.Rows[1].Status.Text != "DISABLED" || result.Rows[1].Validated.Text != "VALIDATED" {
		t.Fatal(result, err, calls)
	}
	input.Rows[1][1].Text = "MIXED TABLE"
	result, err = ReadConstraints(t.Context(), reader, request)
	if !errors.Is(err, ErrInvalidEvidence) || result.Rows != nil {
		t.Fatal(result, err)
	}
	input.Rows = nil
	result, err = ReadConstraints(t.Context(), reader, request)
	if err != nil || !result.Provenance.Complete || result.Rows == nil || len(result.Rows) != 0 {
		t.Fatal(result, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return input, nil
	}
	result, err = ReadConstraints(ctx, reader, request)
	if !errors.Is(err, context.Canceled) || result.Rows != nil {
		t.Fatal(result, err)
	}
}

func TestCertificationIndexAndSynonymRawEvidence(t *testing.T) {
	owner := session.Value{Text: "APP"}
	idx := session.Value{Text: "Ix"}
	partition := session.Value{Text: "P1"}
	sub := session.Value{Text: "S1"}
	absent := session.Value{Null: true}
	for _, tc := range []struct {
		level       IndexUsabilityLevel
		keys        []string
		values      []session.Value
		part, child bool
		status      session.Value
	}{
		{IndexLevel, []string{"OWNER", "INDEX_NAME", "STATUS", "PARTITIONED"}, []session.Value{owner, idx, {Text: "N/A"}, {Text: "YES"}}, false, false, session.Value{Text: "N/A"}},
		{IndexPartitionLevel, []string{"INDEX_OWNER", "INDEX_NAME", "PARTITION_NAME", "STATUS", "COMPOSITE"}, []session.Value{owner, idx, partition, absent, {Text: "YES"}}, true, false, absent},
		{IndexSubpartitionLevel, []string{"INDEX_OWNER", "INDEX_NAME", "PARTITION_NAME", "SUBPARTITION_NAME", "STATUS"}, []session.Value{owner, idx, partition, sub, {Text: "UNUSABLE"}}, true, true, session.Value{Text: "UNUSABLE"}},
	} {
		result, err := DecodeIndexUsability(session.Result{Columns: tc.keys, Rows: [][]session.Value{tc.values}},
			IndexUsabilityOptions{OracleVersion: "23.26.4.1.0", Owner: owner.Text, Level: tc.level})
		if err != nil || result.Provenance.Complete || len(result.Rows) != 1 ||
			(result.Rows[0].Partition != nil) != tc.part || (result.Rows[0].Subpartition != nil) != tc.child ||
			result.Rows[0].Status != tc.status {
			t.Fatal(tc.level, result, err)
		}
	}
	options := SynonymsOptions{OracleVersion: "19.32", Owner: "PUBLIC"}
	keys := []string{"OWNER", "SYNONYM_NAME", "TABLE_OWNER", "TABLE_NAME", "DB_LINK"}
	db, _ := testsql.New(t, testsql.Step{Columns: keys, Values: [][]driver.Value{
		{"PUBLIC", "S", "APP", "T", nil},
		{"PUBLIC", "Remote", "OTHER", "R", "LINK"},
	}})
	json, err := SynonymsJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || !strings.Contains(string(json), "null") || !strings.Contains(string(json), "LINK") {
		t.Fatal(string(json), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: keys, Values: [][]driver.Value{
		{"PUBLIC", "S", "APP", "T", nil},
		{"APP", "WrongScope", "APP", "T", nil},
	}})
	json, err = SynonymsJSON(t.Context(), db, options, rowset.Limits{})
	if !errors.Is(err, ErrInvalidEvidence) || json != nil {
		t.Fatal(string(json), err)
	}
}
