package objects

import (
	"context"
	"database/sql/driver"
	"errors"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func definitionFixture(p datasetSelection, fields ...string) session.Result {
	result := session.Result{Columns: make([]string, len(p.schema))}
	for i, column := range p.schema {
		result.Columns[i] = column.Name
	}
	for at := 0; at < len(fields); at += len(p.schema) - 10 {
		values := []string{"App", "Mixed", "VIEW", "14", "VALID", "Deployed", "Current", "Y", "3", "3"}
		values = append(values, fields[at:at+len(p.schema)-10]...)
		row := make([]session.Value, len(values))
		for i, value := range values {
			row[i] = session.Value{Text: value, Null: value == ""}
		}
		result.Rows = append(result.Rows, row)
	}
	return result
}

func TestProgramSourceCompleteAndBound(t *testing.T) {
	opts := ProgramSourceOptions{
		DefinitionOptions: DefinitionOptions{OracleVersion: "19.33", Owner: "App", Name: "Mixed", ExpectedObjectID: "14",
			ExpectedContainerID: "3", ExpectedEdition: &session.Value{Text: "Deployed"}},
		ObjectType: "PACKAGE BODY",
	}
	p, err := programSourcePlan(opts)
	if err != nil || len(p.args) != 3 || p.args[2] != "PACKAGE BODY" ||
		!strings.Contains(p.sql, "ORDER BY s.LINE") || strings.Contains(p.sql, "DBMS_METADATA") || strings.Contains(p.sql, "Mixed") {
		t.Fatal("unexpected program selection", err)
	}
	const body = "line 🐙\r\n"
	data := definitionFixture(p, "1", "3", strconv.Itoa(utf8.RuneCountInString(body)), body, "2", "3", "", "", "3", "3", "2", "x\n")
	for _, row := range data.Rows {
		row[2].Text = opts.ObjectType
	}
	out, err := DecodeProgramSource(data, opts)
	if err != nil || out.Provenance.Complete || len(out.Rows) != 3 || out.Rows[0].Text.Text != body ||
		!out.Rows[1].Text.Null || out.Rows[2].Identity.CurrentEdition.Text != "Current" || out.Rows[2].Identity.EditionName.Text != "Deployed" {
		t.Fatal("source identity, order, or null was lost", err)
	}
	ref, _ := reference.NewReference("unit", "objects", "source", 1)
	reader := datasetTestReader(func(_ context.Context, statement session.Statement) (session.Result, error) {
		if statement.Text != p.sql || statement.Reference != ref {
			t.Fatal("wrong source statement or reference")
		}
		return data, nil
	})
	req := ProgramSourceRequest{Options: opts, Reference: ref}
	if got, err := ReadProgramSource(t.Context(), reader, req); err != nil || !got.Provenance.Complete || len(got.Rows) != 3 {
		t.Fatal("complete reader lost source", err)
	}
	req.Limits.MaxRows = 2
	if got, err := ReadProgramSource(t.Context(), reader, req); !errors.Is(err, rowset.ErrCapacity) || got.Rows != nil {
		t.Fatal("row capacity was not atomic", err)
	}
	data.Rows = data.Rows[:2]
	if got, err := DecodeProgramSource(data, opts); !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal("accepted missing tail", err)
	}
}

func TestViewDefinitionNativeLong(t *testing.T) {
	opts := DefinitionOptions{OracleVersion: "23.26.4.1.0", Owner: "App", Name: "Mixed"}
	p, err := viewDefinitionPlan(opts)
	if err != nil || !strings.Contains(p.sql, "v.TEXT AS TEXT") || strings.Contains(p.sql, "TEXT_VC") || len(p.args) != 2 {
		t.Fatal("wrong native LONG selection", err)
	}
	body := strings.Repeat("xy", 2500) + "é"
	data := definitionFixture(p, strconv.Itoa(len(body)), "AL32UTF8", "N", "Y", "CURRENT_USER", "",
		"NO", "NO", "NO", "", "", "", "", "0", body)
	got, err := DecodeViewDefinition(data, opts)
	if err != nil || got.Provenance.Complete || got.Rows[0].Text.Text != body ||
		got.Rows[0].Bequeath.Text != "CURRENT_USER" || got.Rows[0].ReadOnly.Text != "Y" || !got.Rows[0].DefaultCollation.Null {
		t.Fatal("definition flags or complete LONG lost", err)
	}
	last := len(data.Columns) - 1
	data.Rows[0][last].Text = body[:4000]
	if got, err := DecodeViewDefinition(data, opts); !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal("truncated LONG accepted", err)
	}
	data.Rows[0][last].Text = body
	data.Rows[0][9].Text = "1"
	if got, err := DecodeViewDefinition(data, opts); !errors.Is(err, ErrDefinitionOrigin) || got.Rows != nil {
		t.Fatal("root-origin LONG in a child accepted", err)
	}
	data.Rows[0][9].Text = "3"
	data.Rows[0][11].Text = "WE8MSWIN1252"
	if got, err := DecodeViewDefinition(data, opts); !errors.Is(err, ErrDefinitionEncoding) || got.Rows != nil {
		t.Fatal("unverified encoding accepted", err)
	}
	data.Rows[0][11].Text = "AL32UTF8"
	data.Rows[0][last] = session.Value{Null: true}
	data.Rows[0][10] = session.Value{Text: "0"}
	if got, err := DecodeViewDefinition(data, opts); err != nil || !got.Rows[0].Text.Null {
		t.Fatal("SQL NULL not preserved", err)
	}
	data.Rows[0][last].Null, data.Rows[0][last].Text = false, body
	data.Rows[0][10].Text = strconv.Itoa(len(body))
	cells := make([]driver.Value, len(data.Columns))
	for i, value := range data.Rows[0] {
		if !value.Null {
			cells[i] = value.Text
		}
	}
	step := testsql.Step{SQL: p.sql, Columns: data.Columns, Values: [][]driver.Value{cells}}
	db, state := testsql.New(t, step)
	rows, err := ViewDefinitionRows(t.Context(), db, opts)
	if err != nil || state.Closed() != 0 || !rows.Next() || rows.Close() != nil || state.Closed() != 1 {
		t.Fatal("cursor ownership changed", err)
	}
	db, state = testsql.New(t, step)
	if payload, err := ViewDefinitionJSON(t.Context(), db, opts, rowset.Limits{}); err != nil || len(payload) == 0 || state.Closed() != 1 {
		t.Fatal("complete JSON failed", err)
	}
	step.CloseErr = errors.New("synthetic close failure")
	db, state = testsql.New(t, step)
	if payload, err := ViewDefinitionJSON(t.Context(), db, opts, rowset.Limits{}); err == nil || payload != nil || state.Closed() != 1 {
		t.Fatal("JSON escaped terminal failure", err)
	}
}

func TestViewColumnsVisibleAliasOrder(t *testing.T) {
	opts := DefinitionOptions{OracleVersion: "19.3", Owner: "App", Name: "Mixed"}
	p, err := viewColumnsPlan(opts)
	if err != nil || !strings.Contains(p.sql, "c.COLUMN_ID IS NOT NULL ORDER BY c.COLUMN_ID") {
		t.Fatal("missing ordered visible columns", err)
	}
	data := definitionFixture(p, "1", "Mixed Case", "", "2", "3", "ALIAS", "BINARY", "2")
	got, err := DecodeViewColumns(data, opts)
	if err != nil || got.Provenance.Complete || len(got.Rows) != 2 || got.Rows[0].Name.Text != "Mixed Case" ||
		got.Rows[1].Name.Text != "ALIAS" || got.Rows[1].Collation.Text != "BINARY" {
		t.Fatal("aliases lost", err)
	}
	data.Rows[1][10].Text = "1"
	if got, err := DecodeViewColumns(data, opts); !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal("non-unique column order accepted", err)
	}
	data.Rows = nil
	ref, _ := reference.NewReference("unit", "objects", "view_columns", 1)
	reader := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
		return data, nil
	})
	if got, err := ReadViewColumns(t.Context(), reader, ViewColumnsRequest{Options: opts, Reference: ref}); err != nil || !got.Provenance.Complete || len(got.Rows) != 0 {
		t.Fatal("empty coverage lost", err)
	}
}

func TestDictionaryDefinitionReleaseAdmission(t *testing.T) {
	for _, version := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1.0.1", "12.1.0.2", "12.2", "18.4", "19.3", "19.33", "21.3", "23.26", "26.0", ""} {
		opts := DefinitionOptions{OracleVersion: version, Owner: "App", Name: "Mixed"}
		views := version == "12.2" || version == "18.4" || version == "19.3" || version == "19.33" || version == "21.3" || version == "23.26"
		programAdmitted := views || version == "12.1.0.1" || version == "12.1.0.2"
		wants := []bool{programAdmitted, views, views}
		program, _, programErr := ProgramSourceStatement(ProgramSourceOptions{DefinitionOptions: opts, ObjectType: "PROCEDURE"})
		view, _, viewErr := ViewDefinitionStatement(opts)
		columns, _, columnsErr := ViewColumnsStatement(opts)
		for i, sql := range []string{program, view, columns} {
			err := []error{programErr, viewErr, columnsErr}[i]
			want := wants[i]
			if want && (err != nil || sql == "") || !want && (sql != "" || !errors.Is(err, ErrUnsupportedVersion)) {
				t.Fatal(version, i, err)
			}
		}
	}
}
