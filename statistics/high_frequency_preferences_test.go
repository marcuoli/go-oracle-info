package statistics

import (
	"context"
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestHighFrequencyObservation(t *testing.T) {
	const name = "AUTO_TASK_INTERVAL"
	opts := HighFrequencyPreferencesOptions{OracleVersion: "19.28.0.0.0", Deployment: HighFrequencyObservationOnly, Names: []string{name}}
	stmt, args, err := HighFrequencyPreferencesStatement(opts)
	if err != nil || !strings.Contains(stmt, "SYS.DBMS_STATS.GET_PREFS(") || !slices.Equal(args, []any{name}) {
		t.Fatal(stmt, args, err)
	}
	cols := []string{"PREFERENCE_NAME", "PREFERENCE_VALUE", "SOURCE_CON_ID"}
	raw := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: name}, {Null: true}, {Text: "60"}}}}
	decoded, err := DecodeHighFrequencyPreferences(raw, opts)
	if err != nil || decoded.Provenance.Complete || len(decoded.Rows) != 1 || !decoded.Rows[0].Value.Null || decoded.Provenance.Deployment != opts.Deployment {
		t.Fatal(decoded, err)
	}
	ref, err := reference.NewReference("unit", "statistics", "observe", 1)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	reader := readerFunc(func(_ context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Text != stmt || s.Reference != ref || !slices.Equal(s.Args, args) {
			t.Fatal(s)
		}
		return raw, nil
	})
	request := Request[HighFrequencyPreferencesOptions]{Options: opts, Reference: ref}
	got, err := ReadHighFrequencyPreferences(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || !got.Rows[0].Value.Null || got.Rows[0].SourceContainerID.Text != "60" || calls != 1 {
		t.Fatal(got, err)
	}
	for _, deployment := range []HighFrequencyDeployment{"", "typo"} {
		request.Options.Deployment = deployment
		if _, err := ReadHighFrequencyPreferences(t.Context(), reader, request); !errors.Is(err, ErrUnsupportedScope) || calls != 1 {
			t.Fatal(deployment, err, calls)
		}
	}
	step := testsql.Step{Columns: cols, Values: [][]driver.Value{{name, nil, int64(60)}}}
	db, state := testsql.New(t, step)
	spy := &cursorSpy{DB: db}
	cursor, err := HighFrequencyPreferencesRows(t.Context(), spy, opts)
	if err != nil || cursor != spy.cursor || !cursor.Next() {
		t.Fatal(err)
	}
	if err := cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err)
	}
	db, state = testsql.New(t, step)
	b, err := HighFrequencyPreferencesJSON(t.Context(), db, opts, rowset.Limits{})
	var result struct {
		Provenance Provenance `json:"provenance"`
		Data       struct {
			Rows [][]any `json:"rows"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(b, &result) != nil || !result.Provenance.Complete || result.Provenance.Deployment != opts.Deployment || len(result.Data.Rows) != 1 || result.Data.Rows[0][1] != nil || state.Closed() != 1 {
		t.Fatal(string(b), err)
	}
}
