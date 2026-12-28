package grants

import (
	"context"
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestSchemaPrivilegeSelection(t *testing.T) {
	o := SchemaPrivilegesOptions{OracleVersion: "23.26.4.1.0", Grantees: []string{"PUBLIC", "R'ole"}, Schemas: []string{"Mixed"}}
	sql, args, err := SchemaPrivilegesStatement(o)
	if err != nil || !reflect.DeepEqual(args, []any{"PUBLIC", "R'ole", "Mixed"}) || strings.Contains(sql, "PUBLIC") || strings.Contains(sql, "Mixed") || !strings.Contains(sql, "FROM SYS.DBA_SCHEMA_PRIVS") || !strings.Contains(sql, `AND NLSSORT(p."SCHEMA", 'NLS_SORT=BINARY') IN (NLSSORT(:3`) {
		t.Fatal(sql, args, err)
	}
	for _, v := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1.0.1", "12.1.0.2", "12.2", "18.1", "19.33", "21.3", "23.3", "23.9", "26.0"} {
		o.OracleVersion = v
		if sql, args, err := SchemaPrivilegesStatement(o); !errors.Is(err, ErrUnsupportedVersion) || sql != "" || args != nil {
			t.Fatal(v, sql, err)
		}
		db, state := testsql.New(t)
		if b, err := SchemaPrivilegesJSON(t.Context(), db, o, rowset.Limits{}); b != nil || !errors.Is(err, ErrUnsupportedVersion) || len(state.Calls()) != 0 {
			t.Fatal(v, err)
		}
	}
	for _, o := range []SchemaPrivilegesOptions{{OracleVersion: "23.26"}, {OracleVersion: "23.26", Schemas: []string{""}}, {OracleVersion: "26ai", Grantees: []string{"PUBLIC"}}} {
		if _, _, err := SchemaPrivilegesStatement(o); !errors.Is(err, ErrInvalidRequest) {
			t.Fatal(o, err)
		}
	}
}

func TestSchemaPrivilegeEvidence(t *testing.T) {
	o := SchemaPrivilegesOptions{OracleVersion: "23.26", Grantees: []string{"PUBLIC"}, Schemas: []string{"App"}}
	p, err := schemaPrivilegesPlan(o)
	if err != nil {
		t.Fatal(err)
	}
	row := map[string]string{"GRANTEE": "PUBLIC", "PRIVILEGE": "SELECT ANY TABLE", "SCHEMA": "App", "ADMIN_OPTION": "NO", "INHERITED": "YES"}
	input := classifiedFixture(p, row, row)
	decoded, err := DecodeSchemaPrivileges(input, o)
	if err != nil || decoded.Provenance.Complete || len(decoded.Records) != 2 || !decoded.Records[0].Common.Null || decoded.Records[0].Schema.Text != "App" {
		t.Fatal(decoded, err)
	}
	ref, _ := reference.NewReference("unit", "grants", "schema", 1)
	req := SchemaPrivilegesRequest{Options: o, Reference: ref}
	var failure error
	reader := fixtureReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		if stmt.Reference != ref || stmt.Text != p.sql || !reflect.DeepEqual(stmt.Args, p.args) {
			t.Fatal(stmt)
		}
		return input, failure
	})
	facts, err := ReadSchemaPrivileges(t.Context(), reader, req)
	if err != nil || !facts.Provenance.Complete || len(facts.Records) != 2 {
		t.Fatal(facts, err)
	}
	req.Limits.MaxRows = 1
	if f, err := ReadSchemaPrivileges(t.Context(), reader, req); !errors.Is(err, rowset.ErrCapacity) || f.Records != nil {
		t.Fatal(f, err)
	}
	req.Limits = rowset.Limits{}
	for key, value := range map[string]string{"GRANTEE": "public", "SCHEMA": "APP", "ADMIN_OPTION": "?", "PRIVILEGE": ""} {
		bad := map[string]string{}
		for k, v := range row {
			bad[k] = v
		}
		bad[key] = value
		input = classifiedFixture(p, row, bad)
		if f, err := ReadSchemaPrivileges(t.Context(), reader, req); !errors.Is(err, ErrInvalidEvidence) || f.Records != nil || f.Provenance.Complete {
			t.Fatal(key, f, err)
		}
	}
	input = classifiedFixture(p)
	empty, err := ReadSchemaPrivileges(t.Context(), reader, req)
	if err != nil || !empty.Provenance.Complete || len(empty.Records) != 0 || empty.Provenance.Names[0] != "PUBLIC" {
		t.Fatal(empty, err)
	}
	failure = errors.New("ORA-01031 private detail")
	if f, err := ReadSchemaPrivileges(t.Context(), reader, req); !errors.Is(err, failure) || strings.Contains(err.Error(), "private detail") || f.Provenance.Complete {
		t.Fatal(f, err)
	}
}

func TestSchemaPrivilegeTransports(t *testing.T) {
	o := SchemaPrivilegesOptions{OracleVersion: "23.26.1", Grantees: []string{"PUBLIC"}}
	sql, _, _ := SchemaPrivilegesStatement(o)
	step := testsql.Step{SQL: sql, Columns: strings.Fields("GRANTEE PRIVILEGE SCHEMA ADMIN_OPTION COMMON INHERITED"), Values: [][]driver.Value{{"PUBLIC", "SELECT ANY TABLE", "Docs", "NO", nil, "YES"}}}
	db, state := testsql.New(t, step)
	rows, err := SchemaPrivilegesRows(t.Context(), db, o)
	if err != nil || state.Closed() != 0 || !rows.Next() || rows.Close() != nil || state.Closed() != 1 {
		t.Fatal(err)
	}
	db, state = testsql.New(t, step)
	b, err := SchemaPrivilegesJSON(t.Context(), db, o, rowset.Limits{})
	var e struct {
		Provenance SchemaPrivilegesProvenance `json:"provenance"`
		Data       struct {
			Rows [][]*string `json:"rows"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(b, &e) != nil || !e.Provenance.Complete || len(e.Data.Rows) != 1 || e.Data.Rows[0][4] != nil || state.Closed() != 1 {
		t.Fatal(string(b), err)
	}
	for _, mode := range []string{"scope", "next", "close", "budget"} {
		test := step
		var limits rowset.Limits
		failure := errors.New("late")
		switch mode {
		case "scope":
			test.Values = append(test.Values, []driver.Value{"Other", "SELECT ANY TABLE", "Docs", "NO", nil, "YES"})
		case "next":
			test.NextErr = failure
		case "close":
			test.CloseErr = failure
		case "budget":
			// Exceed the row limit after opening the cursor. A tiny byte limit can fail before open.
			limits.MaxRows = 1
			test.Values = append(test.Values, step.Values[0])
		}
		db, state = testsql.New(t, test)
		if b, err := SchemaPrivilegesJSON(t.Context(), db, o, limits); b != nil || err == nil || state.Closed() != 1 {
			t.Fatal(mode, string(b), err)
		}
	}
}
