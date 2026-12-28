package classification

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

func val(s string) session.Value { return session.Value{Text: s} }

var null = session.Value{Null: true}

func TestReleaseMatrix(t *testing.T) {
	for _, tc := range []struct {
		version        string
		users, objects bool
	}{
		{"9.2", false, false}, {"10.1", false, false}, {"10.2", false, false}, {"11.1", false, false}, {"11.2", false, false},
		{"12.1.0.1", false, true}, {"12.1.0.2", true, true}, {"12.2", true, true}, {"18.3", true, true}, {"19.33", true, true}, {"21.3", true, true}, {"23.4", true, true}, {"23.26.4.1.0", true, true},
	} {
		t.Run(tc.version, func(t *testing.T) {
			c := Context{OracleVersion: tc.version}
			for _, obj := range []bool{false, true} {
				o := Options{Context: c, Names: []string{"Mi'xed"}}
				want := tc.users
				statement := UsersStatement
				if obj {
					o.Owners = []string{"App"}
					want = tc.objects
					statement = ObjectsStatement
				}
				query, args, err := statement(o)
				if err != nil || strings.Contains(query, "ORACLE_MAINTAINED") != want || !strings.Contains(query, "SYS.DBA_") || !strings.Contains(query, "NLS_SORT=BINARY") || strings.Contains(query, o.Names[0]) || args[len(args)-1] != o.Names[0] {
					t.Fatalf("query %q args %v err %v", query, args, err)
				}
				columns := []string{"USERNAME"}
				row := []session.Value{val(o.Names[0])}
				if obj {
					columns = []string{"OWNER", "OBJECT_NAME", "OBJECT_TYPE", "SUBOBJECT_NAME"}
					row = []session.Value{val("App"), val(o.Names[0]), val("TABLE"), null}
				}
				if want {
					columns = append(columns, "ORACLE_MAINTAINED")
					row = append(row, null)
				}
				result := session.Result{Columns: columns, Rows: [][]session.Value{row}}
				var flag *session.Value
				if obj {
					got, err := DecodeObjects(result, o)
					if err != nil || got.Provenance.Complete {
						t.Fatal(err)
					}
					flag = got.Rows[0].OracleMaintained
				} else {
					got, err := DecodeUsers(result, o)
					if err != nil || got.Provenance.Complete {
						t.Fatal(err)
					}
					flag = got.Rows[0].OracleMaintained
				}
				if (flag != nil) != want || flag != nil && !flag.Null {
					t.Fatalf("flag %v", flag)
				}
			}
			if !tc.users {
				if ClassifyUser(c, val("SYS"), null).Class != Internal || ClassifyRole(c, val("DBA"), null).Class != Internal || ClassifyUser(c, val("Unknown"), null).Class != Unverified {
					t.Fatal("legacy catalog")
				}
			}
		})
	}
	for _, version := range []string{"", "9.1", "10.3", "11.3", "12.1", "12.1.0", "12.1.0.3", "19c", "26.0"} {
		if s, _, err := UsersStatement(Options{Context: Context{OracleVersion: version}}); s != "" || !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("admitted %s", version)
		}
	}
}

func TestClassification(t *testing.T) {
	y, n := val("Y"), val("N")
	c := Context{OracleVersion: "19.33", Components: []Component{{Username: "Verified", Reference: "component-record"}}}
	a := c
	a.Autonomous = true
	names, err := InternalUserNames(a)
	if err != nil {
		t.Fatal(err)
	}
	for _, name := range strings.Fields("ADB_APP_STORE ADBSNMP ADMIN DATA_ACCESS_COMMON DCAT_ADMIN DS$ADMIN GGADMIN RMAN$CATALOG WMSYS OLAPSYS OADC_CATALOG_USER OML$METADATA OML$MODELS RMAN$VPC") {
		if ClassifyUser(a, val(name), n).Class != Internal || !slices.Contains(names, name) || ClassifyRole(a, val(name), n).Class != Application || ClassifyUser(c, val(name), n).Class != Application || ClassifyUser(a, val(strings.ToLower(name)), n).Class != Application {
			t.Fatalf("service or kind mismatch %s", name)
		}
	}
	for _, name := range strings.Fields("HR OE SCOTT SYS_C1234 C##USER RMAN GENERATED DBA") {
		if ClassifyUser(a, val(name), n).Class != Application {
			t.Fatalf("overclassified %s", name)
		}
	}
	for _, tc := range []struct {
		got  Finding
		want Class
	}{
		{ClassifyUser(a, val("PUBLIC"), n), Public}, {ClassifyUser(a, val("Verified"), n), Internal},
		{ClassifyRole(a, val("DS$ASSESSMENT_ROLE"), n), Internal}, {ClassifyRole(c, val("DS$ASSESSMENT_ROLE"), n), Application},
		{ClassifyUser(c, val("APP"), val("n")), Unverified}, {ClassifyUser(c, val("APP"), null), Unverified},
		{ClassifyUser(c, val("APP"), y), Internal}, {ClassifyUser(c, val("SYSTEM"), n), Internal},
		{ClassifyObject(c, val("APP"), n, y), Internal}, {ClassifyObject(a, val("RMAN$CATALOG"), n, n), Internal},
		{ClassifyObject(c, val("APP"), n, n), Application}, {ClassifyObject(c, val("APP"), n, null), Unverified},
		{ClassifyObject(c, val("APP"), null, n), Unverified}, {ClassifyObject(c, null, null, y), Internal},
		{ClassifyUser(Context{Autonomous: true, OracleVersion: "21.3"}, val("ADMIN"), n), Unverified},
	} {
		if tc.got.Class != tc.want || tc.got.CatalogVersion != CatalogVersion || tc.got.Reason == "" {
			t.Fatalf("%+v want %s", tc.got, tc.want)
		}
	}
	if got := ClassifyUser(c, val("Verified"), n); got.Reference != "component-record" {
		t.Fatalf("missing component reference %+v", got)
	}
}

type reader func(context.Context, session.Statement) (session.Result, error)

func (r reader) Query(c context.Context, s session.Statement) (session.Result, error) { return r(c, s) }

func TestProbeCompletion(t *testing.T) {
	ref, err := reference.NewReference("unit", "classification", "users", 1)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Options: Options{Context: Context{OracleVersion: "19.3"}, Names: []string{"App"}}, Reference: ref}
	cols := []string{"USERNAME", "ORACLE_MAINTAINED"}
	row := []session.Value{val("App"), val("N")}
	denied := errors.New("private")
	for _, tc := range []struct {
		rows        [][]session.Value
		cause, want error
		maxRows     int
	}{
		{nil, nil, nil, 1}, {[][]session.Value{row}, nil, nil, 1}, {[][]session.Value{row, row}, nil, rowset.ErrCapacity, 1},
		{[][]session.Value{row}, denied, denied, 1}, {[][]session.Value{row, {val("APP"), null}}, nil, ErrInvalidEvidence, 2},
	} {
		req.Limits = rowset.Limits{MaxRows: tc.maxRows, MaxBytes: 4096}
		got, err := ReadUsers(t.Context(), reader(func(_ context.Context, s session.Statement) (session.Result, error) {
			if s.Reference != ref || s.Args[0] != "App" {
				t.Fatal("caller scope lost")
			}
			return session.Result{Columns: cols, Rows: tc.rows}, tc.cause
		}), req)
		if !errors.Is(err, tc.want) || err != nil && (got.Rows != nil || got.Provenance.Complete || strings.Contains(err.Error(), "private")) || err == nil && (!got.Provenance.Complete || got.Rows == nil) {
			t.Fatalf("%+v %v", got, err)
		}
	}
	ctx, cancel := context.WithCancel(t.Context())
	got, err := ReadUsers(ctx, reader(func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return session.Result{Columns: cols, Rows: [][]session.Value{row}}, nil
	}), req)
	if !errors.Is(err, context.Canceled) || got.Provenance.Complete || got.Rows != nil {
		t.Fatal(got, err)
	}
}

func TestObjectsTransports(t *testing.T) {
	o := Options{Context: Context{OracleVersion: "23.26"}, Names: []string{"T"}}
	if _, _, err := ObjectsStatement(o); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(err)
	}
	o.Owners = []string{"App"}
	sql, _, err := ObjectsStatement(o)
	if err != nil {
		t.Fatal(err)
	}
	step := testsql.Step{SQL: sql, Columns: []string{"OWNER", "OBJECT_NAME", "OBJECT_TYPE", "SUBOBJECT_NAME", "ORACLE_MAINTAINED"}, Values: [][]driver.Value{{"App", "T", "TABLE", nil, nil}}}
	db, state := testsql.New(t, step)
	rows, err := ObjectsRows(t.Context(), db, o)
	if err != nil || state.Closed() != 0 || !rows.Next() || rows.Err() != nil || rows.Close() != nil || state.Closed() != 1 {
		t.Fatalf("cursor %v", err)
	}
	db, state = testsql.New(t, step)
	data, err := ObjectsJSON(t.Context(), db, o, rowset.Limits{})
	if err != nil || !jsontext.Value(data).IsValid() || !strings.Contains(string(data), "null") || state.Closed() != 1 {
		t.Fatal(string(data), err)
	}
	step.Values = append(step.Values, []driver.Value{"APP", "T", "TABLE", nil, "Y"})
	db, state = testsql.New(t, step)
	data, err = ObjectsJSON(t.Context(), db, o, rowset.Limits{})
	if !errors.Is(err, ErrInvalidEvidence) || data != nil || state.Closed() != 1 {
		t.Fatal(string(data), err)
	}
}
