package parameters

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func legacyStoreTestScope() LegacyPDBStoredOptions {
	return LegacyPDBStoredOptions{OracleVersion: "12.1.0.2.0", DatabaseID: 123, DatabaseUniqueName: "Db", ContainerID: 4, ContainerUID: 234, InstanceID: 1, PDBName: "Pdb"}
}

func legacyStoreTestValue(text string) session.Value { return session.Value{Text: text} }

func TestLegacyPDBStoredSelectsAttestedScope(t *testing.T) {
	o := legacyStoreTestScope()
	sql, args, err := LegacyPDBStoredStatement(o)
	if err != nil || !reflect.DeepEqual(args, []any{int64(123), "Db", int64(1), int64(4), int64(234), "Pdb"}) {
		t.Fatalf("unexpected arguments: %v, %v", args, err)
	}
	for _, pred := range []string{"s.PDB_UID = p.CON_UID", "p.CON_UID = :5", "d.DBID = :1", "i.INSTANCE_NUMBER = :3", "p.CON_ID = :4", "d.DATABASE_ROLE = 'PRIMARY'", "i.PARALLEL = 'NO'", "p.OPEN_MODE = 'READ WRITE'", "SYS_CONTEXT('USERENV','CON_ID') = '1'", "SYS_CONTEXT('USERENV','ISDBA') = 'TRUE'"} {
		if !strings.Contains(sql, pred) {
			t.Errorf("missing %q", pred)
		}
	}
	for _, release := range []string{"9.2.0.8.0", "10.1.0.5.0", "10.2.0.5.0", "11.1.0.7.0", "11.2.0.4.0", "12.1.0.1.0", "12.2.0.1.0", "18.4.0.0.0", "19.32.0.0.0", "21.3.0.0.0", "23.9.0.25.07", "23.26.1.0.0"} {
		o.OracleVersion = release
		if statement, _, err := LegacyPDBStoredStatement(o); statement != "" || !errors.Is(err, ErrUnsupportedVersion) {
			t.Errorf("unexpected legacy source for %s: %v", release, err)
		}
	}
}

func TestDecodeLegacyPDBStoredDistinguishesScopeAndEmpty(t *testing.T) {
	o := legacyStoreTestScope()
	plan, err := legacyPDBStoredPlan(o)
	if err != nil {
		t.Fatal(err)
	}
	result := session.Result{}
	for _, col := range plan.schema {
		result.Columns = append(result.Columns, col.Name)
	}
	empty := session.Value{Null: true}
	identity := []session.Value{legacyStoreTestValue("123"), legacyStoreTestValue("Db"), legacyStoreTestValue("1"), legacyStoreTestValue("4"), legacyStoreTestValue("234"), legacyStoreTestValue("Pdb")}
	result.Rows = [][]session.Value{append(slices.Clone(identity), empty, empty, empty, empty, empty)}
	facts, err := DecodeLegacyPDBStored(result, o)
	if err != nil || facts.Rows == nil || len(facts.Rows) != 0 || facts.Options != o {
		t.Fatalf("complete empty: %#v, %v", facts, err)
	}
	result.Rows = nil
	if _, err := DecodeLegacyPDBStored(result, o); !errors.Is(err, ErrLegacyPDBStoredScope) {
		t.Fatalf("missing scope: %v", err)
	}
	got := append(slices.Clone(identity), legacyStoreTestValue("Db"), legacyStoreTestValue("234"), legacyStoreTestValue("*"), legacyStoreTestValue("p"), empty)
	result.Rows = [][]session.Value{got}
	facts, err = DecodeLegacyPDBStored(result, o)
	if err != nil || len(facts.Rows) != 1 || !facts.Rows[0].Value.Null {
		t.Fatalf("preserve raw Oracle NULL: %#v, %v", facts, err)
	}
	result.Rows = append(result.Rows, slices.Clone(got))
	if _, err := DecodeLegacyPDBStored(result, o); !errors.Is(err, ErrInvalidEvidence) {
		t.Fatalf("duplicate: %v", err)
	}
	result.Rows = result.Rows[:1]
	result.Rows[0][3].Text = "5"
	if _, err := DecodeLegacyPDBStored(result, o); !errors.Is(err, ErrLegacyPDBStoredScope) {
		t.Fatalf("mismatched PDB: %v", err)
	}
}

func TestCorroborateLegacyPDBStoredKeepsRawScopeAndRequiresCompleteAgreement(t *testing.T) {
	o := legacyStoreTestScope()
	val := legacyStoreTestValue
	root := LegacyPDBStoredResult{Source: legacyPDBStoredSource, Options: o}
	add := func(name, sid, value string) {
		root.Rows = append(root.Rows, LegacyPDBStoredRow{val("Db"), val("234"), val(sid), val(name), val(value)})
	}
	add("open_cursors", "*", "734")
	add("open_cursors", "unused", "761")
	add("plsql_ccflags", "*", "''")
	add("plsql_warnings", "*", "'DISABLE:INFORMATIONAL','DISABLE:PERFORMANCE','ENABLE:SEVERE'")
	add("reset", "*", "100")
	direct := SPFileResult{Provenance: source("GV$SPPARAMETER", 12, nil, []int64{1})}
	direct.Provenance.SIDPolicy = "all_stored_clauses"
	zero := val("0")
	row := func(name, sid, ordinal, specified string, value session.Value) SPFileParameter {
		return SPFileParameter{InstanceID: val("1"), ContainerID: &zero, SID: val(sid), Name: val(name), Ordinal: val(ordinal), IsSpecified: val(specified), Value: value}
	}
	null := session.Value{Null: true}
	direct.Rows = []SPFileParameter{
		row("open_cursors", "*", "1", "TRUE", val("734")), row("open_cursors", "unused", "1", "TRUE", val("761")),
		row("plsql_ccflags", "*", "1", "TRUE", null),
		row("plsql_warnings", "*", "1", "TRUE", val("DISABLE:INFORMATIONAL")),
		row("plsql_warnings", "*", "2", "TRUE", val("DISABLE:PERFORMANCE")),
		row("plsql_warnings", "*", "3", "TRUE", val("ENABLE:SEVERE")),
		row("reset", "*", "0", "FALSE", null),
	}
	got, err := CorroborateLegacyPDBStored(t.Context(), o, direct, root)
	if err != nil || len(got) != 3 || len(got["open_cursors"]) != 2 || len(got["plsql_warnings"]) != 3 || !got["plsql_ccflags"][0].Value.Null {
		t.Fatalf("agreement: %#v, %v", got, err)
	}
	got["open_cursors"][0].ContainerID.Text = "99"
	if zero.Text != "0" {
		t.Fatal("result aliases recorded CON_ID")
	}
	conflict := direct
	conflict.Rows = slices.Clone(direct.Rows)
	exact := row("open_cursors", "*", "1", "TRUE", val("733"))
	pdb := val("4")
	exact.ContainerID = &pdb
	conflict.Rows = append(conflict.Rows, exact)
	if got, err := CorroborateLegacyPDBStored(t.Context(), o, conflict, root); err != nil || len(got) != 2 || got["open_cursors"] != nil {
		t.Fatalf("exact-PDB conflict accepted: %#v, %v", got, err)
	}
	direct.Rows[3].Value, direct.Rows[4].Value = direct.Rows[4].Value, direct.Rows[3].Value
	direct.Rows = slices.Delete(direct.Rows, 1, 2)
	got, err = CorroborateLegacyPDBStored(t.Context(), o, direct, root)
	if err != nil || len(got) != 1 || len(got["plsql_ccflags"]) != 1 {
		t.Fatalf("mismatched order/missing SID: %#v, %v", got, err)
	}
	root.Rows = nil
	if got, err := CorroborateLegacyPDBStored(t.Context(), o, direct, root); err != nil || len(got) != 0 {
		t.Fatalf("empty corroboration: %#v, %v", got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err := CorroborateLegacyPDBStored(ctx, o, direct, root); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled corroboration: %v", err)
	}
}

func TestLegacyPDBStoredJSONClassifiesSourceFailure(t *testing.T) {
	for _, test := range []struct {
		code string
		want error
	}{
		{"ORA-01031", ErrSourceInaccessible},
		{"ORA-00942", ErrSourceUnavailable},
	} {
		cause := &session.Error{Code: test.code}
		db, state := testsql.New(t, testsql.Step{QueryErr: cause})
		payload, err := LegacyPDBStoredJSON(t.Context(), db, legacyStoreTestScope(), rowset.Limits{})
		if payload != nil || !errors.Is(err, test.want) || !errors.Is(err, cause) || len(state.Calls()) != 1 {
			t.Fatalf("unexpected source result: %s, %v", payload, err)
		}
	}
}
