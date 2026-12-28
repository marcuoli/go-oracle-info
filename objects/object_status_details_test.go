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

func TestObjectStatusDetailsSelection(t *testing.T) {
	owner := "Exact Owner"
	for _, version := range []string{"9.2.0.8", "10.1.0.5", "10.2.0.5", "11.1.0.7", "11.2.0.4", "12.1.0.2", "12.2.0.1", "18.4", "19.32", "21.3", "23.9", "23.26.4.1.0"} {
		sql, args, err := ObjectStatusDetailsStatement(ObjectStatusDetailsOptions{OracleVersion: version, Owner: owner})
		if err != nil || !reflect.DeepEqual(args, []any{owner}) || strings.Contains(sql, owner) ||
			!strings.Contains(sql, "FROM DBA_OBJECTS WHERE NLSSORT(OWNER, 'NLS_SORT=BINARY') = NLSSORT(:1, 'NLS_SORT=BINARY')") ||
			!strings.Contains(sql, "SUBOBJECT_NAME AS SUBOBJECT_NAME") ||
			!strings.Contains(sql, "IN (NLSSORT('INVALID', 'NLS_SORT=BINARY'), NLSSORT('N/A', 'NLS_SORT=BINARY'))") {
			t.Fatal(version, sql, args, err)
		}
	}
	for _, version := range []string{"", "9.0", "19c", "26.0"} {
		sql, args, err := ObjectStatusDetailsStatement(ObjectStatusDetailsOptions{OracleVersion: version, Owner: owner})
		if !errors.Is(err, ErrUnsupportedVersion) || sql != "" || args != nil {
			t.Fatal(version, sql, args, err)
		}
	}
	if _, _, err := ObjectStatusDetailsStatement(ObjectStatusDetailsOptions{OracleVersion: "19.3"}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(err)
	}
	old, _, err := InvalidDetailsStatement(InvalidDetailsOptions{OracleMajor: 19, Owners: []string{owner}})
	if err != nil || !strings.Contains(old, "STATUS='INVALID'") || strings.Contains(old, "'N/A'") || strings.Contains(old, "SUBOBJECT_NAME") {
		t.Fatal(old, err)
	}
}

func TestReadObjectStatusDetailsPreservesSubobjectsAndSelection(t *testing.T) {
	owner := session.Value{Text: "Exact Owner"}
	options := ObjectStatusDetailsOptions{OracleVersion: "23.26.4.1.0", Owner: owner.Text}
	ref, _ := reference.NewReference("unit", "objects", "status-details", 1)
	request := ObjectStatusDetailsRequest{Options: options, Reference: ref}
	null := session.Value{Null: true}
	input := session.Result{
		Columns: []string{"OWNER", "OBJECT_TYPE", "OBJECT_NAME", "SUBOBJECT_NAME", "STATUS", "CREATED", "LAST_DDL_TIME"},
		Rows: [][]session.Value{
			{owner, {Text: "TABLE"}, {Text: "LEDGER"}, null, {Text: "INVALID"}, {Text: "2026-12-10T10:21:50"}, null},
			{owner, {Text: "TABLE PARTITION"}, {Text: "LEDGER"}, {Text: "Q1"}, {Text: "N/A"}, null, null},
			{owner, {Text: "TABLE PARTITION"}, {Text: "LEDGER"}, {Text: "Q2"}, {Text: "N/A"}, null, null},
		},
	}
	reader := datasetTestReader(func(_ context.Context, query session.Statement) (session.Result, error) {
		if query.Reference != ref || !reflect.DeepEqual(query.Args, []any{owner.Text}) {
			t.Fatal(query)
		}
		return input, nil
	})
	got, err := ReadObjectStatusDetails(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || len(got.Rows) != 3 ||
		!got.Rows[0].SubobjectName.Null || got.Rows[0].Status.Text != "INVALID" || got.Rows[1].Status.Text != "N/A" ||
		got.Rows[1].ObjectName != got.Rows[2].ObjectName || got.Rows[1].SubobjectName == got.Rows[2].SubobjectName ||
		!got.Rows[0].LastDDLTime.Null {
		t.Fatal(got, err)
	}
	for _, tc := range []struct {
		index int
		value session.Value
	}{{0, session.Value{Text: "EXACT OWNER"}}, {4, session.Value{Text: "VALID"}}, {4, session.Value{Text: "n/a"}}, {4, null}} {
		last := input.Rows[2][tc.index]
		input.Rows[2][tc.index] = tc.value
		got, err = ReadObjectStatusDetails(t.Context(), reader, request)
		if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
			t.Fatal(tc, got, err)
		}
		input.Rows[2][tc.index] = last
	}
	input.Rows = nil
	got, err = ReadObjectStatusDetails(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || got.Rows == nil || len(got.Rows) != 0 {
		t.Fatal(got, err)
	}
	refusal := errors.New("permission refused")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, refusal }
	got, err = ReadObjectStatusDetails(t.Context(), reader, request)
	if !errors.Is(err, refusal) || got.Rows != nil || got.Provenance.Complete {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return input, nil
	}
	got, err = ReadObjectStatusDetails(ctx, reader, request)
	if !errors.Is(err, context.Canceled) || got.Rows != nil || got.Provenance.Complete {
		t.Fatal(got, err)
	}
}

func TestObjectStatusDetailsJSONAllOrNothing(t *testing.T) {
	options := ObjectStatusDetailsOptions{OracleVersion: "19.3", Owner: "A"}
	keys := []string{"OWNER", "OBJECT_TYPE", "OBJECT_NAME", "SUBOBJECT_NAME", "STATUS", "CREATED", "LAST_DDL_TIME"}
	rows := [][]driver.Value{{"A", "TABLE", "T", nil, "INVALID", nil, nil}, {"A", "TABLE PARTITION", "T", "P", "N/A", nil, nil}}
	db, _ := testsql.New(t, testsql.Step{Columns: keys, Values: rows})
	data, err := ObjectStatusDetailsJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || !strings.Contains(string(data), "null") || !strings.Contains(string(data), "N/A") {
		t.Fatal(string(data), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: keys, Values: rows})
	data, err = ObjectStatusDetailsJSON(t.Context(), db, options, rowset.Limits{MaxRows: 1})
	if !errors.Is(err, rowset.ErrCapacity) || data != nil {
		t.Fatal(string(data), err)
	}
	rows[1][4] = "VALID"
	db, _ = testsql.New(t, testsql.Step{Columns: keys, Values: rows})
	data, err = ObjectStatusDetailsJSON(t.Context(), db, options, rowset.Limits{})
	if !errors.Is(err, ErrInvalidEvidence) || data != nil {
		t.Fatal(string(data), err)
	}
}
