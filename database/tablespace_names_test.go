package database

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func TestTablespaceNamesReleaseSelectors(t *testing.T) {
	legacy := "SELECT v.TS# AS TABLESPACE_ID, v.NAME AS TABLESPACE_NAME, " +
		"TO_NUMBER(SYS_CONTEXT('USERENV','INSTANCE')) AS INST_ID"
	source := " FROM SYS.V_$TABLESPACE v"
	observer := "TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))"
	modern := legacy + ", v.CON_ID AS CON_ID, " + observer + " AS OBSERVER_CON_ID" + source
	for _, tc := range []struct {
		version   string
		scope     TDEScope
		statement string
		err       error
	}{
		{"9.2.0.8.0", TDENonCDB, legacy + source + " ORDER BY TABLESPACE_ID", nil},
		{"10.1.0.5.0", TDENonCDB, legacy + source + " ORDER BY TABLESPACE_ID", nil},
		{"10.2.0.5.0", TDENonCDB, legacy + source + " ORDER BY TABLESPACE_ID", nil},
		{"11.1.0.7.0", TDENonCDB, legacy + source + " ORDER BY TABLESPACE_ID", nil},
		{"11.2.0.4.0", TDENonCDB, legacy + source + " ORDER BY TABLESPACE_ID", nil},
		{"12.1.0.1.0", TDERoot, modern + " WHERE " + observer + " = 1 ORDER BY CON_ID, TABLESPACE_ID", nil},
		{"12.2.0.1.0", TDEPDB, modern + " WHERE " + observer + " > 2 AND v.CON_ID = " + observer + " ORDER BY CON_ID, TABLESPACE_ID", nil},
		{"18.1.0.0.0", TDENonCDB, modern + " WHERE " + observer + " = 0 AND v.CON_ID = 0 ORDER BY CON_ID, TABLESPACE_ID", nil},
		{"19.3.0.0.0", TDERoot, modern + " WHERE " + observer + " = 1 ORDER BY CON_ID, TABLESPACE_ID", nil},
		{"21.3.0.0.0", TDERoot, modern + " WHERE " + observer + " = 1 ORDER BY CON_ID, TABLESPACE_ID", nil},
		{"23.9.0.0.0", TDERoot, modern + " WHERE " + observer + " = 1 ORDER BY CON_ID, TABLESPACE_ID", nil},
		{"23.26.4.1.0", TDEPDB, modern + " WHERE " + observer + " > 2 AND v.CON_ID = " + observer + " ORDER BY CON_ID, TABLESPACE_ID", nil},
		{"11.2.0.4.0", TDEPDB, "", ErrInvalidRequest},
		{"19.3.0.0.0", "", "", ErrInvalidRequest},
		{"21.3.0.0.0", TDENonCDB, "", ErrUnsupportedVersion},
		{"26.0.0.0.0", TDEPDB, "", ErrUnsupportedVersion},
		{"", TDEPDB, "", ErrUnsupportedVersion},
	} {
		t.Run(tc.version+"/"+string(tc.scope), func(t *testing.T) {
			statement, err := TablespaceNamesStatement(TDEOptions{OracleVersion: tc.version, Scope: tc.scope})
			if !errors.Is(err, tc.err) || statement != tc.statement {
				t.Fatalf("statement %q, err %v", statement, err)
			}
		})
	}
}

func TestTablespaceNamesBufferedEvidence(t *testing.T) {
	legacy := session.Result{
		Columns: []string{"TABLESPACE_ID", "TABLESPACE_NAME", "INST_ID"},
		Rows:    [][]session.Value{{{Text: "0"}, {Text: "Raw Name"}, {Text: "1"}}},
	}
	facts, err := DecodeTablespaceNames(legacy, TDEOptions{OracleVersion: "9.2.0.8.0", Scope: TDENonCDB})
	if err != nil || facts.Provenance.Complete || len(facts.Rows) != 1 ||
		facts.Rows[0].TablespaceID.Text != "0" || facts.Rows[0].Name.Text != "Raw Name" ||
		facts.Rows[0].ContainerID != nil || facts.Rows[0].ObserverContainerID != nil {
		t.Fatal(facts, err)
	}

	options := TDEOptions{OracleVersion: "19.3.0.0.0", Scope: TDERoot}
	source := session.Result{
		Columns: []string{"TABLESPACE_ID", "TABLESPACE_NAME", "INST_ID", "CON_ID", "OBSERVER_CON_ID"},
		Rows: [][]session.Value{
			{{Text: "0"}, {Null: true}, {Text: "3"}, {Text: "0"}, {Text: "1"}},
			{{Text: "0"}, {Text: "Mixed Case"}, {Text: "3"}, {Text: "5"}, {Text: "1"}},
		},
	}
	ref := coreReference(t)
	request := TDERequest{Options: options, Reference: ref}
	expected, err := TablespaceNamesStatement(options)
	if err != nil {
		t.Fatal(err)
	}
	reader := datasetTestReader(func(_ context.Context, statement session.Statement) (session.Result, error) {
		if statement.Reference != ref || statement.Text != expected {
			t.Fatal(statement)
		}
		return source, nil
	})
	facts, err = ReadTablespaceNames(t.Context(), reader, request)
	if err != nil || !facts.Provenance.Complete || facts.Provenance.Source != "SYS.V_$TABLESPACE" ||
		facts.Provenance.Scope != string(TDERoot) || len(facts.Rows) != 2 ||
		!facts.Rows[0].Name.Null || facts.Rows[0].ContainerID.Text != "0" ||
		facts.Rows[1].Name.Text != "Mixed Case" || facts.Rows[1].ContainerID.Text != "5" ||
		facts.Rows[1].ObserverContainerID.Text != "1" {
		t.Fatal(facts, err)
	}

	source.Rows = nil
	facts, err = ReadTablespaceNames(t.Context(), reader, request)
	if err != nil || !facts.Provenance.Complete || facts.Rows == nil || len(facts.Rows) != 0 {
		t.Fatal(facts, err)
	}

	cause := errors.New("view unavailable")
	denied := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
		return legacy, cause
	})
	facts, err = ReadTablespaceNames(t.Context(), denied, request)
	var diagnostic *DatasetError
	if !errors.Is(err, cause) || !errors.As(err, &diagnostic) || diagnostic.Source != "SYS.V_$TABLESPACE" ||
		facts.Rows != nil || facts.Provenance.Complete {
		t.Fatal(facts, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	canceled := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return source, nil
	})
	facts, err = ReadTablespaceNames(ctx, canceled, request)
	if !errors.Is(err, context.Canceled) || facts.Rows != nil || facts.Provenance.Complete {
		t.Fatal(facts, err)
	}
}

func TestTablespaceNamesNativeCursorAndAtomicJSON(t *testing.T) {
	options := TDEOptions{OracleVersion: "23.26.4.1.0", Scope: TDEPDB}
	columns := []string{"TABLESPACE_ID", "TABLESPACE_NAME", "INST_ID", "CON_ID", "OBSERVER_CON_ID"}
	good := []driver.Value{int64(0), nil, int64(2), int64(77), int64(77)}
	db, state := testsql.New(t, testsql.Step{Columns: columns, Values: [][]driver.Value{good}})
	spy := &datasetSpy{db: db}
	cursor, err := TablespaceNamesRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err := cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}

	db, state = testsql.New(t, testsql.Step{Columns: columns, Values: [][]driver.Value{good}})
	payload, err := TablespaceNamesJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || !strings.Contains(string(payload), "[0,null,2,77,77]") || state.Closed() != 1 {
		t.Fatal(string(payload), err, state.Closed())
	}

	for _, tc := range []struct {
		name     string
		second   []driver.Value
		limits   rowset.Limits
		matchErr error
	}{
		{"foreign container", []driver.Value{int64(1), "OTHER", int64(2), int64(78), int64(77)}, rowset.Limits{}, ErrInvalidEvidence},
		{"malformed ID", []driver.Value{int64(-1), "INVALID", int64(2), int64(77), int64(77)}, rowset.Limits{}, ErrInvalidEvidence},
		{"row budget", good, rowset.Limits{MaxRows: 1}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, state := testsql.New(t, testsql.Step{Columns: columns, Values: [][]driver.Value{good, tc.second}})
			payload, err := TablespaceNamesJSON(t.Context(), db, options, tc.limits)
			if err == nil || (tc.matchErr != nil && !errors.Is(err, tc.matchErr)) ||
				payload != nil || state.Closed() != 1 {
				t.Fatal(string(payload), err, state.Closed())
			}
		})
	}
}
