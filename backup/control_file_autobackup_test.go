package backup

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

func TestControlFileAutobackupReleaseAndScope(t *testing.T) {
	for _, test := range []struct {
		version string
		scope   AutobackupScope
		want    error
	}{
		{"9.2.0.8.0", AutobackupNonCDB, ErrUnsupportedVersion},
		{"10.1.0.5.0", AutobackupNonCDB, ErrUnsupportedVersion},
		{"10.2.0.5.0", AutobackupNonCDB, ErrUnsupportedVersion},
		{"11.1.0.7.0", AutobackupNonCDB, ErrUnsupportedVersion},
		{"11.2.0.4.0", AutobackupNonCDB, ErrUnsupportedVersion},
		{"12.1.0.1.0", AutobackupCDBRoot, ErrUnsupportedVersion},
		{"12.1.0.2.0", AutobackupNonCDB, nil},
		{"12.1.0.2.0", AutobackupCDBRoot, nil},
		{"12.2", AutobackupCDBRoot, ErrUnsupportedVersion},
		{"12.2.0.1.0", AutobackupCDBRoot, nil},
		{"18.4.0.0.0", AutobackupNonCDB, nil},
		{"19.33.0.0.0", AutobackupCDBRoot, nil},
		{"19.33.0.0.0", "pdb", ErrUnsupportedAutobackupScope},
		{"21.3.0.0.0", AutobackupNonCDB, ErrUnsupportedAutobackupScope},
		{"21.3.0.0.0", AutobackupCDBRoot, nil},
		{"23.9.0.25.07", AutobackupCDBRoot, nil},
		{"23.9.0.25.07", AutobackupNonCDB, ErrUnsupportedAutobackupScope},
		{"23.26.1.0.0", AutobackupCDBRoot, nil},
		{"26.1.0.0.0", AutobackupCDBRoot, ErrUnsupportedVersion},
	} {
		t.Run(test.version+"/"+string(test.scope), func(t *testing.T) {
			options := ControlFileAutobackupOptions{OracleVersion: test.version, Scope: test.scope}
			statement, args, err := ControlFileAutobackupStatement(options)
			if !errors.Is(err, test.want) {
				t.Fatal(err, test.want)
			}
			if test.want != nil {
				if statement != "" || args != nil {
					t.Fatal("rejected selection published a statement")
				}
				return
			}
			wantScope, wantSource := "v.CON_ID IN (0, 1)", "1"
			if test.scope == AutobackupNonCDB {
				wantScope, wantSource = "v.CON_ID = 0", "0"
			}
			if !strings.Contains(statement, " FROM V$RMAN_CONFIGURATION v WHERE v.NAME = :1 AND "+wantScope) ||
				!strings.Contains(statement, " AS SOURCE_CON_ID") || !strings.HasSuffix(statement, " = :2") ||
				!reflect.DeepEqual(args, []any{"CONTROLFILE AUTOBACKUP", wantSource}) {
				t.Fatalf("wrong scoped selection %q %v", statement, args)
			}
		})
	}
}

func TestControlFileAutobackupCompleteAPI(t *testing.T) {
	options := ControlFileAutobackupOptions{OracleVersion: "19.33.0.0.0", Scope: AutobackupCDBRoot}
	ref, _ := reference.NewReference("unit", "backup", "ControlFileAutobackup", 1)
	request := ControlFileAutobackupRequest{Options: options, Reference: ref}
	cols := []string{"NAME", "VALUE", "CON_ID", "SOURCE_CON_ID"}
	on := []session.Value{{Text: "CONTROLFILE AUTOBACKUP"}, {Text: "ON"}, {Text: "0"}, {Text: "1"}}
	off := []session.Value{{Text: "CONTROLFILE AUTOBACKUP"}, {Text: "OFF"}, {Text: "1"}, {Text: "1"}}
	persisted := session.Result{Columns: cols, Rows: [][]session.Value{on}}
	for _, value := range []session.Value{{Text: "ON"}, {Text: "OFF"}, {Text: "UNKNOWN TOKEN"}, {Null: true}} {
		input := session.Result{Columns: cols, Rows: [][]session.Value{{on[0], value, on[2], on[3]}}}
		fact, err := DecodeControlFileAutobackup(input, options)
		if err != nil || fact.Provenance.Complete || len(fact.Rows) != 1 || fact.Rows[0].Value != value {
			t.Fatal(fact, err)
		}
	}
	badScope := []session.Value{on[0], on[1], {Text: "3"}, on[3]}
	badSource := []session.Value{on[0], on[1], on[2], {Text: "4"}}
	badName := []session.Value{{Text: "CONTROLFILE AUTOBACKUP FORMAT"}, on[1], on[2], on[3]}
	for _, bad := range [][][]session.Value{{on, off}, {badScope}, {badSource}, {badName}, {on[:3]}} {
		got, err := DecodeControlFileAutobackup(session.Result{Columns: cols, Rows: bad}, options)
		if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
			t.Fatalf("accepted invalid evidence: %v, %v", got, err)
		}
	}
	statement, args, err := ControlFileAutobackupStatement(options)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	reader := apiReader(func(_ context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref || s.Text != statement || !reflect.DeepEqual(args, s.Args) {
			t.Fatal("owned reader changed the reviewed statement, binds or reference")
		}
		return persisted, nil
	})
	got, err := ReadControlFileAutobackup(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || got.Provenance.Scope != "cdb_root" || len(got.Rows) != 1 || calls != 1 {
		t.Fatal(got, err, calls)
	}
	empty := apiReader(func(context.Context, session.Statement) (session.Result, error) {
		return session.Result{Columns: cols}, nil
	})
	got, err = ReadControlFileAutobackup(t.Context(), empty, request)
	if err != nil || !got.Provenance.Complete || len(got.Rows) != 0 || got.Rows == nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	canceled := apiReader(func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return persisted, nil
	})
	got, err = ReadControlFileAutobackup(ctx, canceled, request)
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	denied := apiReader(func(context.Context, session.Statement) (session.Result, error) { return persisted, cause })
	got, err = ReadControlFileAutobackup(t.Context(), denied, request)
	if !errors.Is(err, cause) || strings.Contains(err.Error(), cause.Error()) || got.Rows != nil {
		t.Fatal(got, err)
	}
	rejected := request
	rejected.Options.Scope = "pdb"
	if _, err := ReadControlFileAutobackup(t.Context(), reader, rejected); !errors.Is(err, ErrUnsupportedAutobackupScope) || calls != 1 {
		t.Fatal(err, calls)
	}

	row := []driver.Value{"CONTROLFILE AUTOBACKUP", nil, int64(0), int64(1)}
	step := testsql.Step{SQL: statement, Columns: cols, Values: [][]driver.Value{row}}
	db, state := testsql.New(t, step)
	spy := &apiSpy{db: db}
	cursor, err := ControlFileAutobackupRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err := cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	bindings := state.Calls()[0].Args
	if len(bindings) != 2 || bindings[0].Value != args[0] || bindings[1].Value != args[1] {
		t.Fatal("borrowed binds changed", bindings)
	}
	db, state = testsql.New(t, step)
	payload, err := ControlFileAutobackupJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	var envelope struct {
		Provenance Provenance `json:"provenance"`
		Data       struct {
			Rows [][]any `json:"rows"`
		} `json:"data"`
	}
	if err := json.Unmarshal(payload, &envelope); err != nil || !envelope.Provenance.Complete ||
		!reflect.DeepEqual(envelope.Data.Rows, [][]any{{"CONTROLFILE AUTOBACKUP", nil, float64(0), float64(1)}}) {
		t.Fatal(string(payload), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{
		{"duplicate", testsql.Step{SQL: statement, Columns: cols, Values: [][]driver.Value{row, row}}, rowset.Limits{}, ErrInvalidEvidence},
		{"terminal", testsql.Step{SQL: statement, Columns: cols, Values: [][]driver.Value{row}, NextErr: cause}, rowset.Limits{}, cause},
		{"close", testsql.Step{SQL: statement, Columns: cols, Values: [][]driver.Value{row}, CloseErr: cause}, rowset.Limits{}, cause},
		{"budget", step, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity},
	} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			payload, err := ControlFileAutobackupJSON(t.Context(), db, options, failure.limits)
			if payload != nil || !errors.Is(err, failure.want) {
				t.Fatal(string(payload), err)
			}
		})
	}
}
