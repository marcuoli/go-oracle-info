package statistics

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestVersionMatrix(t *testing.T) {
	for _, tc := range []struct {
		version           string
		global, automatic string
		table, history    bool
	}{
		{"9.2.0.8.0", "", "", false, false},
		{"10.1.0.5.0", "GET_PARAM", "DBA_SCHEDULER_JOBS", false, false},
		{"10.2.0.5.0", "GET_PARAM", "DBA_SCHEDULER_JOBS", false, false},
		{"11.1.0.7.0", "GET_PREFS", "DBA_AUTOTASK_CLIENT", true, false},
		{"11.2.0.4.0", "GET_PREFS", "DBA_AUTOTASK_CLIENT", true, false},
		{"12.1.0.2.0", "GET_PREFS", "DBA_AUTOTASK_CLIENT", true, false},
		{"12.2.0.1.0", "GET_PREFS", "DBA_AUTOTASK_CLIENT", true, false},
		{"18.14.0.0.0", "GET_PREFS", "DBA_AUTOTASK_CLIENT", true, false},
		{"19.27.0.0.0", "GET_PREFS", "DBA_AUTOTASK_CLIENT", true, true},
		{"19.28.0.0.0", "GET_PREFS", "DBA_AUTOTASK_CLIENT", true, true},
		{"21.3.0.0.0", "GET_PREFS", "DBA_AUTOTASK_CLIENT", true, true},
		{"23.4.0.0.0", "GET_PREFS", "DBA_AUTOTASK_CLIENT", true, true},
		{"23.26.1.0.0", "GET_PREFS", "DBA_AUTOTASK_CLIENT", true, true},
		{"26.0.0.0.0", "", "", false, false},
	} {
		t.Run(tc.version, func(t *testing.T) {
			g, _, ge := GlobalPreferencesStatement(GlobalPreferencesOptions{OracleVersion: tc.version})
			a, _, ae := AutomaticCollectionStatement(AutomaticCollectionOptions{OracleVersion: tc.version})
			table, _, te := TablePreferencesStatement(TablePreferencesOptions{OracleVersion: tc.version, Owner: "Mixed"})
			_, _, hfErr := HighFrequencyPreferencesStatement(HighFrequencyPreferencesOptions{OracleVersion: tc.version, Deployment: HighFrequencyObservationOnly, Names: []string{"AUTO_TASK_STATUS"}})
			if (hfErr == nil) != tc.history || !tc.history && !errors.Is(hfErr, ErrUnsupportedVersion) {
				t.Fatalf("observation release selection: %v", hfErr)
			}
			history := historyOptions(tc.version)
			h, _, he := AutomaticExecutionsStatement(history)
			check := func(sql, want string, err error) {
				t.Helper()
				if want == "" {
					if sql != "" || !errors.Is(err, ErrUnsupportedVersion) {
						t.Fatalf("SQL = %q error = %v, unsupported expected", sql, err)
					}
				} else if err != nil || !strings.Contains(sql, want) {
					t.Fatalf("SQL = %q error = %v; want %s", sql, err, want)
				}
			}
			check(g, tc.global, ge)
			check(a, tc.automatic, ae)
			var tableSource, historySource string
			if tc.table {
				tableSource = "SYS.DBA_TAB_STAT_PREFS"
			}
			if tc.history {
				historySource = "SYS.DBA_AUTO_STAT_EXECUTIONS"
			}
			check(table, tableSource, te)
			check(h, historySource, he)
		})
	}
}

func TestPreferenceAdmissionAndExactResults(t *testing.T) {
	const ver = "19.33.0.1.0"
	options := GlobalPreferencesOptions{OracleVersion: ver}
	_, args, err := GlobalPreferencesStatement(options)
	if err != nil || len(args) != 20 || slices.Contains(args, any("WAIT_TIME_TO_UPDATE_STATUS")) {
		t.Fatal(args, err)
	}
	for _, name := range []string{"WAIT_TIME_TO_UPDATE_STATUS", "AUTO_TASK_STATUS", "cascade", "CASCADE' OR 1=1"} {
		_, _, err := GlobalPreferencesStatement(GlobalPreferencesOptions{OracleVersion: ver, Names: []string{name}})
		if !errors.Is(err, ErrInvalidRequest) {
			t.Fatal(name, err)
		}
	}
	if _, _, err := HighFrequencyPreferencesStatement(HighFrequencyPreferencesOptions{OracleVersion: ver}); !errors.Is(err, ErrUnsupportedScope) {
		t.Fatal(err)
	}
	if _, args, err := HighFrequencyPreferencesStatement(HighFrequencyPreferencesOptions{
		OracleVersion: ver, Deployment: HighFrequencyAutonomous,
	}); err != nil || !slices.Equal(args, []any{"AUTO_TASK_STATUS", "AUTO_TASK_INTERVAL", "AUTO_TASK_MAX_RUN_TIME"}) {
		t.Fatal(args, err)
	}
	options.Names = []string{"DEGREE", "CASCADE"}
	raw := session.Result{Columns: []string{"PREFERENCE_NAME", "PREFERENCE_VALUE", "SOURCE_CON_ID"}, Rows: [][]session.Value{
		{{Text: "CASCADE"}, {Null: true}, {Text: "62"}},
		{{Text: "DEGREE"}, {Text: "DEFAULT"}, {Text: "62"}},
	}}
	decoded, err := DecodeGlobalPreferences(raw, options)
	if err != nil || decoded.Provenance.Complete || len(decoded.Rows) != 2 || !decoded.Rows[0].Value.Null ||
		decoded.Rows[1].Value.Text != "DEFAULT" || decoded.Rows[1].SourceContainerID.Text != "62" {
		t.Fatal(decoded, err)
	}
	raw.Rows[1][2].Text = "63"
	if got, err := DecodeGlobalPreferences(raw, options); !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	raw.Rows[1] = raw.Rows[0]
	if got, err := DecodeGlobalPreferences(raw, options); !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
}

func TestTableAndExecutionBoundaries(t *testing.T) {
	opt := TablePreferencesOptions{OracleVersion: "19.3.0.0", Owner: "Quoted'Owner", Table: "Mixed"}
	sql, args, err := TablePreferencesStatement(opt)
	if err != nil || !slices.Equal(args, []any{opt.Owner, opt.Table}) ||
		strings.Contains(sql, opt.Owner) || strings.Count(sql, "NLS_SORT=BINARY") != 6 {
		t.Fatal(sql, args, err)
	}
	raw := session.Result{Columns: []string{"OWNER", "TABLE_NAME", "PREFERENCE_NAME", "PREFERENCE_VALUE", "SOURCE_CON_ID"}}
	empty, err := DecodeTablePreferences(raw, opt)
	if err != nil || empty.Rows == nil || len(empty.Rows) != 0 || empty.Provenance.Complete || empty.Provenance.Table != opt.Table {
		t.Fatal(empty, err)
	}
	raw.Rows = [][]session.Value{{{Text: opt.Owner}, {Text: "MIXED"}, {Text: "DEGREE"}, {Text: "2"}, {Text: "3"}}}
	if _, err := DecodeTablePreferences(raw, opt); !errors.Is(err, ErrInvalidEvidence) {
		t.Fatal(err)
	}

	raw.Rows[0][1].Text = opt.Table
	raw.Rows[0][3] = session.Value{Null: true}
	explicit, err := DecodeTablePreferences(raw, opt)
	if err != nil || len(explicit.Rows) != 1 || !explicit.Rows[0].Value.Null ||
		explicit.Rows[0].SourceContainerID.Text != "3" {
		t.Fatal(explicit, err)
	}

	h := historyOptions("19.3.0.0")
	h.Origin = StandardAutomaticExecution
	h.Limit = 1
	sql, args, err = AutomaticExecutionsStatement(h)
	if err != nil || !slices.Equal(args, []any{h.From.Unix(), h.Until.Unix(), "AUTO_TASK", 1}) ||
		!strings.Contains(sql, "SYS_EXTRACT_UTC(e.START_TIME)") || !strings.Contains(sql, "ROWNUM <= :4") {
		t.Fatal(sql, args, err)
	}
	raw = session.Result{Columns: []string{"OPID", "ORIGIN", "STATUS", "START_UTC", "END_UTC", "COMPLETED", "FAILED", "TIMED_OUT", "IN_PROGRESS", "SOURCE_CON_ID"},
		Rows: [][]session.Value{
			{{Text: "9007199254740993"}, {Text: "AUTO_TASK"}, {Text: "IN PROGRESS"}, {Text: "2026-12-01T01:00:00.123456000Z"}, {Null: true},
				{Text: "0"}, {Null: true}, {Text: "0"}, {Text: "1"}, {Text: "4"}},
		}}
	history, err := DecodeAutomaticExecutions(raw, h)
	if err != nil || len(history.Rows) != 1 || history.Rows[0].OperationID.Text != "9007199254740993" ||
		!history.Rows[0].EndUTC.Null || !history.Rows[0].Failed.Null || history.Provenance.Window.Limit != 1 {
		t.Fatal(history, err)
	}
	raw.Rows = append(raw.Rows, raw.Rows[0])
	if got, err := DecodeAutomaticExecutions(raw, h); !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	h.Until = h.From
	if _, _, err := AutomaticExecutionsStatement(h); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(err)
	}
}

type readerFunc func(context.Context, session.Statement) (session.Result, error)

func (f readerFunc) Query(ctx context.Context, stmt session.Statement) (session.Result, error) {
	return f(ctx, stmt)
}

type cursorSpy struct {
	*sql.DB
	cursor *sql.Rows
}

func (s *cursorSpy) QueryContext(ctx context.Context, q string, args ...any) (*sql.Rows, error) {
	rows, err := s.DB.QueryContext(ctx, q, args...)
	s.cursor = rows
	return rows, err
}

func TestOwnedAndBorrowedCompletion(t *testing.T) {
	options := AutomaticCollectionOptions{OracleVersion: "19.3.0.0"}
	ref, err := reference.NewReference("unit", "statistics", "automatic", 1)
	if err != nil {
		t.Fatal(err)
	}
	cols := []string{"NAME", "STATUS", "SOURCE_CON_ID"}
	raw := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "auto optimizer stats collection"}, {Null: true}, {Text: "3"}}}}
	calls := 0
	reader := readerFunc(func(ctx context.Context, stmt session.Statement) (session.Result, error) {
		calls++
		if stmt.Reference != ref || !slices.Equal(stmt.Args, []any{"auto optimizer stats collection"}) {
			t.Fatal(stmt)
		}
		return raw, nil
	})
	request := Request[AutomaticCollectionOptions]{Options: options, Reference: ref}
	got, err := ReadAutomaticCollection(t.Context(), reader, request)
	if err != nil || !got.Provenance.Complete || calls != 1 || !got.Rows[0].Status.Null || got.Rows[0].Enabled != nil {
		t.Fatal(got, err, calls)
	}
	request.Options.OracleVersion = "9.2.0.8"
	if _, err := ReadAutomaticCollection(t.Context(), reader, request); !errors.Is(err, ErrUnsupportedVersion) || calls != 1 {
		t.Fatal(err, calls)
	}
	request.Options = options
	reader = func(context.Context, session.Statement) (session.Result, error) {
		return raw, errors.New("ORA-01031: insufficient privileges")
	}
	if got, err := ReadAutomaticCollection(t.Context(), reader, request); !errors.Is(err, ErrSourceInaccessible) || got.Rows != nil {
		t.Fatal(got, err)
	}

	values := [][]driver.Value{{"auto optimizer stats collection", nil, int64(3)}}
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: values})
	spy := &cursorSpy{DB: db}
	cursor, err := AutomaticCollectionRows(t.Context(), spy, options)
	if err != nil || cursor != spy.cursor || !cursor.Next() || state.Closed() != 0 {
		t.Fatal(cursor, err)
	}
	if err := cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: values})
	payload, err := AutomaticCollectionJSON(t.Context(), db, options, rowset.Limits{})
	var envelope struct {
		Provenance Provenance `json:"provenance"`
		Data       struct {
			Rows [][]any `json:"rows"`
		} `json:"data"`
	}
	if err != nil || json.Unmarshal(payload, &envelope) != nil || state.Closed() != 1 ||
		!envelope.Provenance.Complete || len(envelope.Data.Rows) != 1 || envelope.Data.Rows[0][1] != nil {
		t.Fatal(string(payload), err)
	}
	for _, tc := range []struct {
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{
		{testsql.Step{Columns: cols, Values: values, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded},
		{testsql.Step{Columns: cols, Values: values, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded},
		{testsql.Step{Columns: cols, Values: values}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity},
	} {
		db, _ := testsql.New(t, tc.step)
		payload, err := AutomaticCollectionJSON(t.Context(), db, options, tc.limits)
		if payload != nil || !errors.Is(err, tc.want) {
			t.Fatal(string(payload), err)
		}
	}
}

func historyOptions(version string) AutomaticExecutionsOptions {
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	return AutomaticExecutionsOptions{OracleVersion: version, From: start, Until: start.Add(24 * time.Hour), Limit: 10}
}
