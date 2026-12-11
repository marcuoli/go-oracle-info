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

func TestTDEReleaseSelectors(t *testing.T) {
	for _, tc := range []struct {
		version                                    string
		scope                                      TDEScope
		tablespaces, activated, status, containers bool
	}{
		{"9.2.0.8.0", TDENonCDB, false, false, false, false},
		{"10.1.0.5.0", TDENonCDB, false, false, false, false},
		{"10.2.0.5.0", TDENonCDB, false, false, false, false},
		{"11.1.0.7.0", TDENonCDB, true, false, false, false},
		{"11.2.0.4.0", TDENonCDB, true, false, false, false},
		{"12.1.0.2.0", TDEPDB, true, false, false, true},
		{"12.2.0.1.0", TDERoot, true, false, true, true},
		{"18.1.0.0.0", TDENonCDB, true, true, true, true},
		{"19.3.0.0.0", TDERoot, true, true, true, true},
		{"21.3.0.0.0", TDEPDB, true, true, true, true},
		{"23.9.0.0.0", TDERoot, true, true, true, true},
		{"23.26.4.1.0", TDEPDB, true, true, true, true},
		{"23.26.4.1.0", TDENonCDB, false, false, false, false},
		{"26.0.0.0.0", TDEPDB, false, false, false, false},
	} {
		t.Run(tc.version+"/"+string(tc.scope), func(t *testing.T) {
			options := TDEOptions{OracleVersion: tc.version, Scope: tc.scope}
			activation, err := TDEActivationStatement(options)
			if (err == nil) != tc.activated {
				t.Fatalf("activation: %q, %v", activation, err)
			}
			tablespaces, err := EncryptedTablespacesStatement(options)
			if (err == nil) != tc.tablespaces ||
				strings.Contains(tablespaces, "v.STATUS AS STATUS") != tc.status ||
				strings.Contains(tablespaces, "v.CON_ID AS CON_ID") != tc.containers {
				t.Fatalf("tablespaces: %q, %v", tablespaces, err)
			}
			for _, forbidden := range []string{"V$ENCRYPTION_WALLET", "V$ENCRYPTION_KEYS", "MASTERKEYID", "KEY_VERSION", "DBA_DATA_FILES", "FOR UPDATE"} {
				if strings.Contains(activation+tablespaces, forbidden) {
					t.Fatalf("unexpected projection: %s", forbidden)
				}
			}
		})
	}
}

func TestTDEActivationDistinguishesEmptyNullAndScopeFailure(t *testing.T) {
	options := TDEOptions{OracleVersion: "23.26.4.1.0", Scope: TDEPDB}
	result := session.Result{Columns: []string{"MASTERKEY_ACTIVATED", "INST_ID", "CON_ID", "OBSERVER_CON_ID"}}
	ref := coreReference(t)
	reader := datasetTestReader(func(_ context.Context, statement session.Statement) (session.Result, error) {
		if statement.Reference != ref || !strings.Contains(statement.Text, "v.CON_ID = TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))") {
			t.Fatal(statement.Reference, statement.Text)
		}
		return result, nil
	})
	request := TDERequest{Options: options, Reference: ref}
	empty, err := ReadTDEActivation(t.Context(), reader, request)
	if err != nil || !empty.Provenance.Complete || empty.Rows == nil || len(empty.Rows) != 0 {
		t.Fatal(empty, err)
	}

	row := []session.Value{{Null: true}, {Text: "2"}, {Text: "77"}, {Text: "77"}}
	result.Rows = [][]session.Value{row}
	decoded, err := DecodeTDEActivation(result, options)
	if err != nil || decoded.Provenance.Complete || len(decoded.Rows) != 1 ||
		!decoded.Rows[0].MasterKeyActivated.Null || decoded.Rows[0].ContainerID.Text != "77" ||
		decoded.Rows[0].ObserverContainerID.Text != "77" {
		t.Fatal(decoded, err)
	}

	result.Rows = append(result.Rows, []session.Value{{Text: "YES"}, {Text: "2"}, {Text: "78"}, {Text: "77"}})
	rejected, err := ReadTDEActivation(t.Context(), reader, request)
	if !errors.Is(err, ErrInvalidEvidence) || rejected.Rows != nil || rejected.Provenance.Complete {
		t.Fatal(rejected, err)
	}
	request.Options.OracleVersion = "12.2.0.1.0"
	if _, err := ReadTDEActivation(t.Context(), nil, request); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatalf("unsupported selection: %v", err)
	}

	cause := errors.New("private source unavailable")
	reader = func(context.Context, session.Statement) (session.Result, error) { return result, cause }
	request.Options = options
	rejected, err = ReadTDEActivation(t.Context(), reader, request)
	if !errors.Is(err, cause) || rejected.Rows != nil || rejected.Provenance.Complete {
		t.Fatal(rejected, err)
	}
}

func TestEncryptedTablespacesKeepsNativeRowsAndRejectsLateScopeMismatch(t *testing.T) {
	legacy := session.Result{
		Columns: []string{"TABLESPACE_ID", "ENCRYPTIONALG", "ENCRYPTEDTS", "INST_ID"},
		Rows:    [][]session.Value{{{Text: "4096"}, {Null: true}, {Text: "UNKNOWN"}, {Text: "1"}}},
	}
	facts, err := DecodeEncryptedTablespaces(legacy, TDEOptions{OracleVersion: "11.2.0.4.0", Scope: TDENonCDB})
	if err != nil || len(facts.Rows) != 1 || !facts.Rows[0].Algorithm.Null || facts.Rows[0].Status != nil ||
		facts.Rows[0].ContainerID != nil || facts.Rows[0].TablespaceID.Text != "4096" {
		t.Fatal(facts, err)
	}

	options := TDEOptions{OracleVersion: "19.3.0.0.0", Scope: TDERoot}
	cols := []string{"TABLESPACE_ID", "ENCRYPTIONALG", "ENCRYPTEDTS", "STATUS", "INST_ID", "CON_ID", "OBSERVER_CON_ID"}
	rows := [][]driver.Value{{int64(100), "AES256", "YES", nil, int64(1), int64(3), int64(1)}}
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: rows})
	spy := &datasetSpy{db: db}
	cursor, err := EncryptedTablespacesRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err := cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: rows})
	payload, err := EncryptedTablespacesJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || !strings.Contains(string(payload), `[100,"AES256","YES",null,1,3,1]`) {
		t.Fatal(string(payload), err)
	}
	wrong := append([]driver.Value(nil), rows[0]...)
	wrong[4] = int64(2)
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{rows[0], wrong}})
	payload, err = EncryptedTablespacesJSON(t.Context(), db, options, rowset.Limits{})
	if !errors.Is(err, ErrInvalidEvidence) || payload != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err, state.Closed())
	}
}
