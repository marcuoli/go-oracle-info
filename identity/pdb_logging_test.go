package identity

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

func TestPDBLoggingReleaseSelection(t *testing.T) {
	for _, tc := range []struct {
		version      string
		force        bool
		supplemental bool
	}{
		{"9.2.0.8.0", false, false},
		{"10.1.0.5.0", false, false},
		{"10.2.0.5.0", false, false},
		{"11.1.0.7.0", false, false},
		{"11.2.0.4.0", false, false},
		{"12.1", false, true},
		{"12.1.0.1.0", false, true},
		{"12.1.0.2.0", true, true},
		{"12.2.0.1.0", true, true},
		{"18.0.0.0.0", true, true},
		{"19.3.0.0.0", true, true},
		{"21.3.0.0.0", true, true},
		{"23.9.0.25.07", true, true},
		{"23.26.4.1.0", true, true},
		{"12.3.0.0.0", false, false},
		{"26.1.0.0.0", false, false},
		{"26ai", false, false},
		{"19.3x.0.0.0", false, false},
	} {
		t.Run(tc.version, func(t *testing.T) {
			options := PDBLoggingOptions{OracleVersion: tc.version, ContainerID: 77, ContainerName: "ExactPdb"}
			for _, source := range []struct {
				view      string
				admitted  bool
				statement func(PDBLoggingOptions) (string, []any, error)
				fields    []string
			}{
				{"SYS.DBA_PDBS", tc.force, PDBForceLoggingStatement, []string{
					"p.PDB_ID = TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))",
					"NLSSORT(p.PDB_NAME,'NLS_SORT=BINARY') = NLSSORT(SYS_CONTEXT('USERENV','CON_NAME'),'NLS_SORT=BINARY')",
					"p.FORCE_LOGGING AS FORCE_LOGGING", "p.FORCE_NOLOGGING AS FORCE_NOLOGGING",
				}},
				{"SYS.DBA_SUPPLEMENTAL_LOGGING", tc.supplemental, PDBSupplementalLoggingStatement, []string{
					"SYS_CONTEXT('USERENV','CON_ID') AS CON_ID", "SYS_CONTEXT('USERENV','CON_NAME') AS CON_NAME",
					"s.MINIMAL AS MINIMAL",
				}},
			} {
				query, args, err := source.statement(options)
				if !source.admitted {
					if query != "" || args != nil || !errors.Is(err, ErrUnsupportedVersion) {
						t.Fatalf("unsupported %s selected SQL: %v", source.view, err)
					}
					continue
				}
				if err != nil || !reflect.DeepEqual(args, []any{int64(77), "ExactPdb"}) || strings.Contains(query, "ExactPdb") {
					t.Fatalf("invalid selection for %s: %v", source.view, err)
				}
				parts := append(source.fields,
					"FROM "+source.view,
					"TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID')) > 2",
					"TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID')) = :1",
					"NLSSORT(SYS_CONTEXT('USERENV','CON_NAME'),'NLS_SORT=BINARY') = NLSSORT(:2,'NLS_SORT=BINARY')")
				for _, part := range parts {
					if !strings.Contains(query, part) {
						t.Errorf("%s missing %s", source.view, part)
					}
				}
			}
		})
	}
}

func TestReadPDBLoggingIndependentOutcomes(t *testing.T) {
	options := PDBLoggingOptions{OracleVersion: "23.26.4.1.0", ContainerID: 77, ContainerName: "ExactPdb"}
	ref, err := reference.NewReference("unit", "identity", "PDBLogging", 1)
	if err != nil {
		t.Fatal(err)
	}
	request := PDBLoggingRequest{Options: options, Reference: ref}
	calls := 0
	denied := errors.New("ORA-01031: insufficient privileges")
	forceColumns := strings.Fields("CON_ID CON_NAME FORCE_LOGGING FORCE_NOLOGGING")
	supplementalColumns := strings.Fields("CON_ID CON_NAME MINIMAL")
	forceResult := session.Result{Columns: forceColumns, Rows: [][]session.Value{{
		{Text: "77"}, {Text: "ExactPdb"}, {Null: true}, {Text: "UNFAMILIAR"},
	}}}
	reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		calls++
		if stmt.Reference != ref || !reflect.DeepEqual(stmt.Args, []any{int64(77), "ExactPdb"}) {
			t.Fatalf("different statement reference or binds: %+v", stmt)
		}
		switch stmt.Text {
		case pdbForceLoggingSQL:
			return forceResult, nil
		case pdbSupplementalLoggingSQL:
			return session.Result{Columns: supplementalColumns}, denied
		default:
			t.Fatal("unexpected statement")
			return session.Result{}, nil
		}
	})
	force, err := ReadPDBForceLogging(t.Context(), reader, request)
	if err != nil || !force.Provenance.Complete || force.Provenance.Source != "SYS.DBA_PDBS" ||
		force.Provenance.Scope != "current_open_user_pdb" || len(force.Rows) != 1 || calls != 1 {
		t.Fatal(force, err, calls)
	}
	if got := force.Rows[0]; got.ContainerID != 77 || got.ContainerName != "ExactPdb" ||
		!got.ForceLogging.Null || got.ForceNoLogging.Text != "UNFAMILIAR" {
		t.Fatal(got)
	}
	supplemental, err := ReadPDBSupplementalLogging(t.Context(), reader, request)
	if !errors.Is(err, denied) || supplemental.Provenance.Complete || supplemental.Rows != nil || calls != 2 {
		t.Fatal(supplemental, err, calls)
	}
	request.Options.OracleVersion = "12.1.0.1.0"
	if got, err := ReadPDBForceLogging(t.Context(), reader, request); !errors.Is(err, ErrUnsupportedVersion) || got.Rows != nil || calls != 2 {
		t.Fatal(got, err, calls)
	}
	request.Options.ContainerID = 2
	if got, err := ReadPDBSupplementalLogging(t.Context(), reader, request); !errors.Is(err, ErrInvalidRequest) || got.Rows != nil || calls != 2 {
		t.Fatal(got, err, calls)
	}
	request.Options = options
	reader = func(context.Context, session.Statement) (session.Result, error) {
		return session.Result{Columns: supplementalColumns}, nil
	}
	supplemental, err = ReadPDBSupplementalLogging(t.Context(), reader, request)
	if err != nil || !supplemental.Provenance.Complete || supplemental.Provenance.Source != "SYS.DBA_SUPPLEMENTAL_LOGGING" ||
		supplemental.Rows == nil || len(supplemental.Rows) != 0 {
		t.Fatal(supplemental, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) {
		cancel()
		return forceResult, nil
	}
	if got, err := ReadPDBForceLogging(ctx, reader, request); !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
}

func TestPDBForceLoggingJSON(t *testing.T) {
	options := PDBLoggingOptions{OracleVersion: "19.3", ContainerID: 3, ContainerName: "CasePdb"}
	names := []string{"CON_ID", "CON_NAME", "FORCE_LOGGING", "FORCE_NOLOGGING"}
	columns := []rowset.Column{
		{Name: "CON_ID", Kind: rowset.Text}, {Name: "CON_NAME", Kind: rowset.Text},
		{Name: "FORCE_LOGGING", Kind: rowset.Text}, {Name: "FORCE_NOLOGGING", Kind: rowset.Text},
	}
	for _, tc := range []struct {
		name string
		row  []driver.Value
		want [][]any
	}{
		{"distinct flags", []driver.Value{"3", "CasePdb", "YES", "NO"}, [][]any{{"3", "CasePdb", "YES", "NO"}}},
		{"null flag", []driver.Value{"3", "CasePdb", nil, "YES"}, [][]any{{"3", "CasePdb", nil, "YES"}}},
		{"wrong ID", []driver.Value{"4", "CasePdb", "YES", "NO"}, nil},
		{"wrong name", []driver.Value{"3", "CASEPDB", "YES", "NO"}, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			db, state := testsql.New(t, testsql.Step{Columns: names, Values: [][]driver.Value{tc.row}})
			data, err := PDBForceLoggingJSON(t.Context(), db, options, rowset.Limits{})
			if state.Closed() != 1 {
				t.Fatal("JSON did not close its cursor")
			}
			if tc.want == nil {
				if !errors.Is(err, ErrInvalidEvidence) || data != nil {
					t.Fatalf("published mismatched identity: %s, %v", data, err)
				}
				return
			}
			var envelope struct {
				Provenance DatasetProvenance `json:"provenance"`
				Data       rowset.Table      `json:"data"`
			}
			want := DatasetProvenance{Source: "SYS.DBA_PDBS", OracleMajor: 19, Scope: "current_open_user_pdb", Complete: true}
			if err != nil || json.Unmarshal(data, &envelope) != nil || envelope.Provenance != want ||
				!reflect.DeepEqual(envelope.Data.Columns, columns) || !reflect.DeepEqual(envelope.Data.Rows, tc.want) {
				t.Fatalf("unexpected JSON: %s, %v", data, err)
			}
		})
	}
}

func TestPDBLoggingDecodeAndCursor(t *testing.T) {
	options := PDBLoggingOptions{OracleVersion: "19.3.0.0.0", ContainerID: 3, ContainerName: "CasePdb"}
	cols := []string{"CON_ID", "CON_NAME", "MINIMAL"}
	good := []session.Value{{Text: "3"}, {Text: "CasePdb"}, {Null: true}}
	for _, rows := range [][][]session.Value{
		{{{Text: "4"}, {Text: "CasePdb"}, {Text: "YES"}}},
		{{{Text: "3"}, {Text: "CASEPDB"}, {Text: "YES"}}},
		{{{Text: "3"}, {Null: true}, {Text: "YES"}}},
		{good, good},
	} {
		got, err := DecodePDBSupplementalLogging(session.Result{Columns: cols, Rows: rows}, options)
		if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
			t.Fatal(got, err)
		}
	}
	decoded, err := DecodePDBSupplementalLogging(session.Result{Columns: cols, Rows: [][]session.Value{good}}, options)
	if err != nil || decoded.Provenance.Complete || len(decoded.Rows) != 1 || !decoded.Rows[0].Minimal.Null {
		t.Fatal(decoded, err)
	}

	values := [][]driver.Value{{"3", "CasePdb", nil}}
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: values})
	spy := &datasetSpy{db: db}
	cursor, err := PDBSupplementalLoggingRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}

	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: values})
	data, err := PDBSupplementalLoggingJSON(t.Context(), db, options, rowset.Limits{})
	var envelope struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Rows [][]any `json:"rows"`
		} `json:"data"`
	}
	if err != nil || state.Closed() != 1 || json.Unmarshal(data, &envelope) != nil ||
		!envelope.Provenance.Complete || !reflect.DeepEqual(envelope.Data.Rows, [][]any{{"3", "CasePdb", nil}}) {
		t.Fatal(string(data), err)
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{
		{"3", "CasePdb", "YES"}, {"14", "CasePdb", "NO"},
	}})
	data, err = PDBSupplementalLoggingJSON(t.Context(), db, options, rowset.Limits{})
	if !errors.Is(err, ErrInvalidEvidence) || data != nil || state.Closed() != 1 {
		t.Fatal(string(data), err, state.Closed())
	}
}
