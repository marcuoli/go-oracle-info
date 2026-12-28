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

func TestRoleIdentitiesReleaseAndScope(t *testing.T) {
	for _, version := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1", "12.1.0.1.0", "12.2", "26.0.0.0.0"} {
		opts := RoleIdentitiesOptions{OracleRelease: version}
		if q, args, err := RoleIdentitiesStatement(opts); !errors.Is(err, ErrRoleCatalogUnavailable) || q != "" || args != nil {
			t.Fatalf("%s: %q, %v, %v", version, q, args, err)
		}
		reader := fixtureReader(func(context.Context, session.Statement) (session.Result, error) {
			t.Fatal("unsupported release reached reader")
			return session.Result{}, nil
		})
		if _, err := ReadRoleIdentities(t.Context(), reader, RoleIdentitiesRequest{Options: opts}); !errors.Is(err, ErrRoleCatalogUnavailable) {
			t.Fatal(version, err)
		}
	}
	for _, version := range []string{"12.1.0.2", "12.2.0.1.0", "18.0", "19.32.0.0.0", "21.0", "23.9.0.0.0", "23.26.1.0.0"} {
		opts := RoleIdentitiesOptions{OracleRelease: version, Names: []string{"localRole", "C##O'R"}}
		q, args, err := RoleIdentitiesStatement(opts)
		if err != nil || !strings.Contains(q, "r.COMMON AS COMMON FROM SYS.DBA_ROLES") ||
			!strings.Contains(q, "NLSSORT(r.ROLE, 'NLS_SORT=BINARY') IN (NLSSORT(:1, 'NLS_SORT=BINARY'),NLSSORT(:2, 'NLS_SORT=BINARY'))") ||
			strings.Contains(q, opts.Names[1]) || !reflect.DeepEqual(args, []any{"localRole", "C##O'R"}) {
			t.Fatalf("%s: %q, %v, %v", version, q, args, err)
		}
		opts.Names = nil
		if q, args, err := RoleIdentitiesStatement(opts); err != nil || len(args) != 0 || strings.Contains(q, " WHERE ") {
			t.Fatalf("unfiltered scope: %q, %v, %v", q, args, err)
		}
	}
	for _, opts := range []RoleIdentitiesOptions{
		{OracleRelease: "26ai"},
		{OracleRelease: "19.3", Names: []string{""}},
		{OracleRelease: "19.3", Names: []string{"a\x00b"}},
		{OracleRelease: "19.3", Names: make([]string, 1001)},
	} {
		if q, args, err := RoleIdentitiesStatement(opts); !errors.Is(err, ErrInvalidRequest) || q != "" || args != nil {
			t.Fatalf("invalid request returned SQL: %q, %v, %v", q, args, err)
		}
	}
}

func TestRoleIdentitiesTypedEvidence(t *testing.T) {
	opts := RoleIdentitiesOptions{OracleRelease: "19.3", Names: []string{"AdminRole", "LocalRole", "UnknownRole"}}
	cols := []string{"ROLE", "ORACLE_MAINTAINED", "COMMON"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{
		{{Text: "AdminRole"}, {Text: "N"}, {Text: "YES"}},
		{{Text: "LocalRole"}, {Text: "Y"}, {Text: "NO"}},
		{{Text: "UnknownRole"}, {Null: true}, {Null: true}},
	}}
	decoded, err := DecodeRoleIdentities(input, opts)
	if err != nil || decoded.Provenance.Complete || decoded.Provenance.Source != "SYS.DBA_ROLES" ||
		decoded.Provenance.OracleRelease != "19.3" || len(decoded.Records) != 3 ||
		decoded.Records[0].OracleMaintained.Text != "N" || decoded.Records[0].Common.Text != "YES" ||
		decoded.Records[1].Common.Text != "NO" || !decoded.Records[2].Common.Null || !decoded.Records[2].OracleMaintained.Null {
		t.Fatalf("unexpected evidence: %+v, %v", decoded, err)
	}
	ref, _ := reference.NewReference("unit", "grants", "RoleIdentities", 1)
	req := RoleIdentitiesRequest{Options: opts, Reference: ref}
	q, args, _ := RoleIdentitiesStatement(opts)
	read := func(ctx context.Context, input session.Result, cause error) (RoleIdentitiesResult, error) {
		return ReadRoleIdentities(ctx, fixtureReader(func(_ context.Context, s session.Statement) (session.Result, error) {
			if q != s.Text || !reflect.DeepEqual(args, s.Args) || ref != s.Reference {
				t.Fatal("selection drift")
			}
			return input, cause
		}), req)
	}
	facts, err := read(t.Context(), session.Result{Columns: cols}, nil)
	if err != nil || !facts.Provenance.Complete || facts.Records == nil || len(facts.Records) != 0 {
		t.Fatalf("expected complete empty: %+v, %v", facts, err)
	}
	denied := errors.New("ORA-01031: insufficient privileges")
	facts, err = read(t.Context(), input, denied)
	if !errors.Is(err, denied) || facts.Records != nil || facts.Provenance.Complete {
		t.Fatalf("denial returned data: %+v, %v", facts, err)
	}
	for _, bad := range [][]session.Value{
		{{Text: "adminrole"}, {Text: "N"}, {Text: "YES"}},
		{{Text: "LocalRole"}, {Text: "NO"}, {Text: "NO"}},
		{{Text: "LocalRole"}, {Text: "N"}, {Text: "Y"}},
		{{Text: "LocalRole"}, {Text: "N"}},
	} {
		corrupt := session.Result{Columns: cols, Rows: [][]session.Value{input.Rows[0], bad}}
		facts, err = read(t.Context(), corrupt, nil)
		if !errors.Is(err, ErrInvalidEvidence) || facts.Records != nil || facts.Provenance.Complete {
			t.Fatalf("malformed late row returned data: %+v, %v", facts, err)
		}
	}
	req.Limits.MaxRows = 2
	facts, err = read(t.Context(), input, nil)
	if !errors.Is(err, rowset.ErrCapacity) || facts.Records != nil {
		t.Fatalf("capacity published data: %+v, %v", facts, err)
	}
}

func TestRoleIdentitiesNativeAndJSON(t *testing.T) {
	opts := RoleIdentitiesOptions{OracleRelease: "23.26.4.1.0"}
	q, _, _ := RoleIdentitiesStatement(opts)
	step := testsql.Step{SQL: q, Columns: []string{"ROLE", "ORACLE_MAINTAINED", "COMMON"},
		Values: [][]driver.Value{{"CommonRole", "N", "YES"}, {"LocalRole", "Y", "NO"}, {"UnknownRole", nil, nil}}}
	db, state := testsql.New(t, step)
	cursor, err := RoleIdentitiesRows(t.Context(), db, opts)
	if err != nil || state.Closed() != 0 || !cursor.Next() {
		t.Fatalf("native cursor not transferred: %v", err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatalf("native close: %v", err)
	}
	db, state = testsql.New(t, step)
	payload, err := RoleIdentitiesJSON(t.Context(), db, opts, rowset.Limits{})
	var got struct {
		Provenance RoleIdentitiesProvenance `json:"provenance"`
		Data       struct {
			Rows [][]any `json:"rows"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(payload, &got) != nil || !got.Provenance.Complete ||
		state.Closed() != 1 || len(got.Data.Rows) != 3 ||
		got.Data.Rows[0][2] != "YES" || got.Data.Rows[1][2] != "NO" || got.Data.Rows[2][2] != nil {
		t.Fatalf("JSON evidence: %s, %v", payload, err)
	}
	step.CloseErr = context.Canceled
	db, state = testsql.New(t, step)
	payload, err = RoleIdentitiesJSON(t.Context(), db, opts, rowset.Limits{})
	if !errors.Is(err, context.Canceled) || payload != nil || state.Closed() != 1 {
		t.Fatalf("JSON published data after close failure: %s, %v", payload, err)
	}
}
