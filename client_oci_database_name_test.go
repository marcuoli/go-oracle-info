package oracleinfo_test

import (
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"testing"

	info "github.com/marcuoli/go-oracle-info"
	"github.com/marcuoli/go-oracle-info/identity"
	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
)

func TestOCIDatabaseNameFacade(t *testing.T) {
	for _, tc := range []struct {
		name string
		rows [][]driver.Value
		want identity.Text
	}{
		{"name", [][]driver.Value{{" AdbMixedCase "}}, identity.Text{State: identity.Available, Value: " AdbMixedCase "}},
		{"null", [][]driver.Value{{nil}}, identity.Text{State: identity.Null}},
		{"empty", nil, identity.Text{State: identity.NoRows}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			step := testsql.Step{Columns: []string{"DATABASE_NAME"}, Values: tc.rows}
			db, state := testsql.New(t, append(versionSteps("19"), step)...)
			got, err := info.New(db).OCIDatabaseName(t.Context())
			if err != nil || got != tc.want || state.Closed() != 3 {
				t.Fatal(got, err, state.Closed())
			}
		})
	}
	step := testsql.Step{Columns: []string{"DATABASE_NAME"}, Values: [][]driver.Value{{"ADB01"}}}
	db, _ := testsql.New(t, append(versionSteps("19"), step)...)
	spy := &nativeSpy{db: db}
	rows, err := info.New(spy).OCIDatabaseNameRows(t.Context())
	if err != nil || rows != spy.last || !rows.Next() {
		t.Fatal(rows, err)
	}
	if err := rows.Close(); err != nil {
		t.Fatal(err)
	}
	db, _ = testsql.New(t, append(versionSteps("23"), step)...)
	payload, err := info.New(db).OCIDatabaseNameJSON(t.Context())
	var envelope struct {
		Data rowset.Table `json:"data"`
	}
	if err != nil || json.Unmarshal(payload, &envelope) != nil || len(envelope.Data.Rows) != 1 ||
		len(envelope.Data.Rows[0]) != 1 || envelope.Data.Rows[0][0] != "ADB01" {
		t.Fatal(string(payload), err)
	}
}

func TestOCIDatabaseNameFacadeRejectsUnqualifiedReleaseAndFailedCursor(t *testing.T) {
	db, state := testsql.New(t, versionSteps("21")...)
	if name, err := info.New(db).OCIDatabaseName(t.Context()); name != (identity.Text{}) || !errors.Is(err, identity.ErrUnsupportedVersion) || state.Closed() != 2 {
		t.Fatal(name, err, state.Closed())
	}
	sentinel := errors.New("late cursor failure")
	step := testsql.Step{Columns: []string{"DATABASE_NAME"}, Values: [][]driver.Value{{"ADB01"}}, NextErr: sentinel}
	db, state = testsql.New(t, append(versionSteps("19"), step)...)
	if name, err := info.New(db).OCIDatabaseName(t.Context()); name != (identity.Text{}) || !errors.Is(err, sentinel) || state.Closed() != 3 {
		t.Fatal(name, err, state.Closed())
	}
}
