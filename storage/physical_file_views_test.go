package storage

import (
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"io"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func TestPhysicalFileReleaseProjections(t *testing.T) {
	for _, tc := range []struct {
		release string
		major   int
	}{
		{"9.2.0.8.0", 9}, {"10.1.0.5.0", 10}, {"10.2.0.5.0", 10},
		{"11.1.0.7.0", 11}, {"11.2", 11}, {"11.2.0.1.0", 11}, {"11.2.0.2.0", 11}, {"11.2.0.4.0", 11}, {"12.1.0.1.0", 12},
		{"12.1.0.2.0", 12}, {"12.2.0.1.0", 12}, {"18.19.0.0.0", 18},
		{"19.32.0.0.0", 19}, {"21.21.0.0.0", 21}, {"23.9.0.0.0", 23}, {"23.26.4.0.0", 23},
	} {
		t.Run(tc.release, func(t *testing.T) {
			opts := PhysicalFileOptions{OracleVersion: tc.release, Scope: PhysicalFileNonCDB}
			modern := tc.major >= 12
			hasFlashbackType := modern || tc.release == "11.2.0.2.0" || tc.release == "11.2.0.4.0"
			if modern {
				opts.Scope = PhysicalFileRoot
			}
			control, err := ControlFileMembersStatement(opts)
			if err != nil || !strings.Contains(control, "FROM V$CONTROLFILE v") ||
				strings.Contains(control, "v.IS_RECOVERY_DEST_FILE") != (tc.major >= 10) ||
				strings.Contains(control, "v.FILE_SIZE_BLKS") != (tc.major >= 11) ||
				strings.Contains(control, "v.BLOCK_SIZE") != (tc.major >= 11) {
				t.Fatal(control, err)
			}
			for _, source := range []struct {
				statement func(PhysicalFileOptions) (string, error)
				minimum   int
				view      string
			}{
				{ControlFileMembersStatement, 9, "V$CONTROLFILE"},
				{BlockChangeTrackingStatement, 10, "V$BLOCK_CHANGE_TRACKING"},
				{FlashbackLogFilesStatement, 11, "V$FLASHBACK_DATABASE_LOGFILE"},
			} {
				sql, err := source.statement(opts)
				if tc.major < source.minimum {
					if sql != "" || !errors.Is(err, ErrUnsupportedVersion) {
						t.Fatal(sql, err)
					}
					continue
				}
				if err != nil || !strings.Contains(sql, "FROM "+source.view+" v") ||
					strings.Contains(sql, "v.CON_ID AS CON_ID") != modern ||
					strings.Contains(sql, fileSourceContainerSQL) != modern ||
					!strings.Contains(sql, fileSourceInstanceSQL) {
					t.Fatal(sql, err)
				}
				if source.view == "V$FLASHBACK_DATABASE_LOGFILE" &&
					(strings.Contains(sql, "v.TYPE AS TYPE") != hasFlashbackType || !strings.Contains(sql, "EXTRACT(YEAR FROM CAST(v.FIRST_TIME AS TIMESTAMP))")) {
					t.Fatal(sql)
				}
			}
		})
	}
}

func TestPhysicalFileScopeRejectsBeforeQuery(t *testing.T) {
	db, native := testsql.New(t)
	opts := PhysicalFileOptions{OracleVersion: "23.26.1.0.0", Scope: "pdb"}
	reader := &fixtureReader{}
	ref := sourceRef(t)
	if got, err := ReadControlFileMembers(t.Context(), reader, PhysicalFileRequest{Options: opts, Reference: ref}); got.Rows != nil || !errors.Is(err, ErrUnsupportedScope) || len(reader.calls) != 0 {
		t.Fatal(got, err, reader.calls)
	}
	if got, err := BlockChangeTrackingRows(t.Context(), db, opts); got != nil || !errors.Is(err, ErrUnsupportedScope) {
		t.Fatal(got, err)
	}
	if got, err := FlashbackLogFilesJSON(t.Context(), db, opts, rowset.Limits{}); got != nil || !errors.Is(err, ErrUnsupportedScope) || len(native.Calls()) != 0 {
		t.Fatal(got, err, native.Calls())
	}
	for _, options := range []PhysicalFileOptions{
		{OracleVersion: "11.2.0.4", Scope: PhysicalFileRoot},
		{OracleVersion: "21.3.0.0", Scope: PhysicalFileNonCDB},
		{OracleVersion: "23.26.1.0.0", Scope: PhysicalFileNonCDB},
	} {
		if sql, err := ControlFileMembersStatement(options); sql != "" || !errors.Is(err, ErrUnsupportedScope) {
			t.Fatal(options, sql, err)
		}
	}
}

func TestPhysicalFileRowsKeepNullAbsentAndExactValues(t *testing.T) {
	v := func(s string) session.Value { return session.Value{Text: s} }
	null := session.Value{Null: true}
	old := PhysicalFileOptions{OracleVersion: "9.2.0.8.0", Scope: PhysicalFileNonCDB}
	modern := PhysicalFileOptions{OracleVersion: "19.3.0.0.0", Scope: PhysicalFileRoot}
	legacy, err := DecodeControlFileMembers(session.Result{
		Columns: []string{"INST_ID", "NAME", "STATUS"},
		Rows:    [][]session.Value{{v("1"), v("/db/CF 01.ctl"), null}},
	}, old)
	if err != nil || len(legacy.Rows) != 1 || legacy.Rows[0].Name.Text != "/db/CF 01.ctl" ||
		!legacy.Rows[0].Status.Null || legacy.Rows[0].IsRecoveryDestFile != nil ||
		legacy.Rows[0].BlockSize != nil || legacy.Rows[0].ContainerID != nil || legacy.Provenance.Complete {
		t.Fatal(legacy, err)
	}
	result := session.Result{
		Columns: []string{"INST_ID", "NAME", "STATUS", "IS_RECOVERY_DEST_FILE", "BLOCK_SIZE", "FILE_SIZE_BLKS", "CON_ID", "SOURCE_CON_ID"},
		Rows: [][]session.Value{
			{v("2"), v("+DATA/Control File.ctl"), null, v("NO"), v("16384"), v("9007199254740993"), v("0"), v("1")},
			{v("2"), v("+FRA/cf2.ctl"), v("INVALID"), null, null, v("0"), null, v("1")},
		},
	}
	p, err := controlFileMembersPlan(modern)
	if err != nil {
		t.Fatal(err)
	}
	ref := sourceRef(t)
	reader := &fixtureReader{result: result}
	request := PhysicalFileRequest{Options: modern, Reference: ref}
	fact, err := ReadControlFileMembers(t.Context(), reader, request)
	if err != nil || !fact.Provenance.Complete || fact.Provenance.Source != "V$CONTROLFILE" || fact.Provenance.Scope != "cdb_root" ||
		len(fact.Rows) != 2 || fact.Rows[0].FileSizeBlocks.Text != "9007199254740993" || fact.Rows[0].ContainerID.Text != "0" ||
		fact.Rows[0].ReportingInstanceID.Text != "2" || fact.Rows[0].SourceContainerID.Text != "1" ||
		!fact.Rows[1].BlockSize.Null || !fact.Rows[1].IsRecoveryDestFile.Null || len(reader.calls) != 1 ||
		reader.calls[0].Text != p.sql || reader.calls[0].Reference != ref {
		t.Fatal(fact, err)
	}
	request.Limits.MaxRows = 1
	if got, err := ReadControlFileMembers(t.Context(), reader, request); got.Rows != nil || !errors.Is(err, rowset.ErrCapacity) {
		t.Fatal(got, err)
	}
	result.Rows[1][7] = v("3")
	if got, err := DecodeControlFileMembers(result, modern); got.Rows != nil || !errors.Is(err, ErrInvalidEvidence) {
		t.Fatal(got, err)
	}
	bct, err := DecodeBlockChangeTracking(session.Result{
		Columns: []string{"INST_ID", "STATUS", "FILENAME", "BYTES", "CON_ID", "SOURCE_CON_ID"},
		Rows:    [][]session.Value{{v("2"), v("DISABLED"), null, v("0"), v("0"), v("1")}},
	}, modern)
	if err != nil || len(bct.Rows) != 1 || bct.Rows[0].Status.Text != "DISABLED" ||
		!bct.Rows[0].FileName.Null || bct.Rows[0].Bytes.Text != "0" {
		t.Fatal(bct, err)
	}
}

func TestPhysicalFileJSONKeepsEmptyNullableAndFailuresDistinct(t *testing.T) {
	opts := PhysicalFileOptions{OracleVersion: "23.26.1.0.0", Scope: PhysicalFileRoot}
	p, err := flashbackLogFilesPlan(opts)
	if err != nil {
		t.Fatal(err)
	}
	cols := []string{"INST_ID", "NAME", "LOG_NUMBER", "THREAD_NUMBER", "SEQUENCE_NUMBER", "BYTES", "FIRST_CHANGE_SCN", "FIRST_TIME", "TYPE", "CON_ID", "SOURCE_CON_ID"}
	step := testsql.Step{SQL: p.sql, Columns: cols, Values: [][]driver.Value{
		{int64(2), "+FRA/fb.ctl", "37", "1", "28", "1073741824", "9007199254740999", "2026-12-07T09:10:11", nil, int64(0), int64(1)},
	}}
	empty := testsql.Step{SQL: p.sql, Columns: cols}
	closeFailure := step
	closeFailure.CloseErr = io.ErrUnexpectedEOF
	db, state := testsql.New(t, empty, step, closeFailure)
	var envelope struct {
		Provenance Provenance `json:"provenance"`
		Data       struct {
			Rows [][]any `json:"rows"`
		} `json:"data"`
	}
	got, err := FlashbackLogFilesJSON(t.Context(), db, opts, rowset.Limits{})
	if err != nil || json.Unmarshal(got, &envelope) != nil || envelope.Data.Rows == nil ||
		len(envelope.Data.Rows) != 0 || !envelope.Provenance.Complete {
		t.Fatal(string(got), err)
	}
	got, err = FlashbackLogFilesJSON(t.Context(), db, opts, rowset.Limits{})
	if err != nil || json.Unmarshal(got, &envelope) != nil || len(envelope.Data.Rows) != 1 ||
		envelope.Data.Rows[0][6] != "9007199254740999" || envelope.Data.Rows[0][8] != nil {
		t.Fatal(string(got), err)
	}
	if got, err = FlashbackLogFilesJSON(t.Context(), db, opts, rowset.Limits{}); got != nil || !errors.Is(err, io.ErrUnexpectedEOF) || state.Closed() != 3 {
		t.Fatal(got, err, state.Closed())
	}
	step.Values[0][7] = "2026-12-32T09:10:11"
	db, state = testsql.New(t, step)
	if got, err = FlashbackLogFilesJSON(t.Context(), db, opts, rowset.Limits{}); got != nil || !errors.Is(err, ErrInvalidEvidence) || state.Closed() != 1 {
		t.Fatal(got, err, state.Closed())
	}
}
