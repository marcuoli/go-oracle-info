package oracleinfo_test

import (
	"context"
	"errors"
	"github.com/marcuoli/go-oracle-info/identity"
	"github.com/marcuoli/go-oracle-info/patches"
	"github.com/marcuoli/go-oracle-info/performance"
	"github.com/marcuoli/go-oracle-info/services"
	"github.com/marcuoli/go-oracle-info/storage"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/classification"
	"github.com/marcuoli/go-oracle-info/database"
	"github.com/marcuoli/go-oracle-info/engineeredsystem/catalog"
	"github.com/marcuoli/go-oracle-info/instances"
	"github.com/marcuoli/go-oracle-info/objects"
	"github.com/marcuoli/go-oracle-info/parameters"
	"github.com/marcuoli/go-oracle-info/users"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

type sourceProbe struct {
	calls    []session.Statement
	failures []error
	result   session.Result
}

func (p *sourceProbe) Query(_ context.Context, s session.Statement) (session.Result, error) {
	i := len(p.calls)
	p.calls = append(p.calls, s)
	if i < len(p.failures) {
		return session.Result{}, p.failures[i]
	}
	return p.result, nil
}
func sourceRef(n uint32) reference.Reference {
	ref, err := reference.NewReference("unit", "source", "observe", n)
	if err != nil {
		panic(err)
	}
	return ref
}

func TestCellInventoryResolution(t *testing.T) {
	req := catalog.CellInventoryRequest{OracleMajor: 19, Limit: 8, Primary: sourceRef(1), Legacy: sourceRef(2)}
	invalid := &session.Error{Code: "ORA-00904"}
	for _, e := range []error{errors.New("ORA-00904"), errors.Join(invalid, context.Canceled), errors.Join(invalid, errors.New("close")), &session.Error{Code: "ORA-01031"}} {
		p := &sourceProbe{failures: []error{e}}
		if _, err := catalog.ReadCellInventory(t.Context(), p, req); err == nil || len(p.calls) != 1 {
			t.Fatal(e, p.calls)
		}
	}
	p := &sourceProbe{failures: []error{invalid}, result: session.Result{Columns: []string{"CELL_HASHVAL", "CELL_PATH"}}}
	got, err := catalog.ReadCellInventory(t.Context(), p, req)
	if err != nil || !errors.Is(got.PrimaryFailure, invalid) || !got.Provenance.Complete || len(p.calls) != 2 || strings.Contains(p.calls[1].Text, "CELL_TYPE") || p.calls[1].Reference != req.Legacy {
		t.Fatal(got, err, p.calls)
	}
	p.calls = nil
	p.failures = nil
	p.result.Columns = append(p.result.Columns, "CELL_TYPE")
	if _, err := catalog.ReadCellInventory(t.Context(), p, req); err != nil || len(p.calls) != 1 {
		t.Fatal(err)
	}
}

func TestRootCountResolution(t *testing.T) {
	req := database.RootPDBCountRequest{Options: database.PDBCountOptions{Root: true}, Reported: sourceRef(1), Containers: sourceRef(2), PDBs: sourceRef(3)}
	for _, tc := range []struct {
		major   int
		version string
		queries int
	}{{9, "9.2", 0}, {10, "10.1", 0}, {10, "10.2", 0}, {11, "11.1", 0}, {11, "11.2", 0}, {12, "12.1", 1}, {12, "12.2", 2}, {18, "18.4", 2}, {19, "19.21", 2}, {21, "21.3", 2}, {23, "23.26.4.1", 2}, {26, "26.1", 0}} {
		req.Options.OracleMajor, req.OracleVersion = tc.major, tc.version
		p := &sourceProbe{result: session.Result{Columns: []string{"VISIBLE_PDB_SEED", "NON_SEED_PDBS"}, Rows: [][]session.Value{{{Text: "1"}, {Text: "0"}}}}}
		if tc.queries == 2 {
			p.failures = []error{&session.Error{Code: "ORA-00904"}}
		}
		got, err := database.ReadRootPDBCount(t.Context(), p, req)
		if len(p.calls) != tc.queries || tc.queries == 0 && !errors.Is(err, database.ErrUnsupportedVersion) || tc.queries > 0 && (err != nil || got.Count == nil || got.Count.Text != "0" || len(got.Attempts) != tc.queries) {
			t.Fatal(tc, got, err)
		}
	}
	req.Options.OracleMajor, req.OracleVersion = 12, "12.1"
	p := &sourceProbe{result: session.Result{Columns: []string{"VISIBLE_PDB_SEED", "NON_SEED_PDBS"}, Rows: [][]session.Value{{{Text: "0"}, {Text: "3"}}}}}
	if got, err := database.ReadRootPDBCount(t.Context(), p, req); err != nil || got.Count != nil || len(p.calls) != 2 {
		t.Fatal(got, err)
	}
	p.calls = nil
	p.result.Rows[0][0].Text = "2"
	if _, err := database.ReadRootPDBCount(t.Context(), p, req); err == nil || len(p.calls) != 1 {
		t.Fatal(err)
	}
}

func TestRestrictedParameterResolution(t *testing.T) {
	visible := instances.VisibilityResult{State: instances.Available, Provenance: instances.VisibilityProvenance{Provenance: instances.Provenance{Source: "GV$INSTANCE", OracleMajor: 19, Scope: "current_container_and_whole_database_qualified_instances"}, OracleVersion: "19.21", Complete: true}}
	for _, code := range []string{"ORA-01031", "ORA-00942", "ORA-01109"} {
		denied := &session.Error{Code: code}
		p := &sourceProbe{failures: []error{denied}, result: session.Result{Columns: strings.Fields("INST_ID CON_ID NUM NAME TYPE ORDINAL VALUE DISPLAY_VALUE ISDEFAULT ISSES_MODIFIABLE ISSYS_MODIFIABLE ISPDB_MODIFIABLE ISINSTANCE_MODIFIABLE ISMODIFIED ISADJUSTED ISDEPRECATED ISBASIC DESCRIPTION UPDATE_COMMENT")}}
		hidden, err := parameters.ReadHiddenInventory(t.Context(), p, parameters.HiddenInventoryRequest{OracleMajor: 19, InstanceID: 1, Catalog: sourceRef(1), Visible: sourceRef(2)})
		if !errors.Is(hidden.CatalogFailure, denied) || hidden.Catalog != nil || (code != "ORA-01109" && (err != nil || hidden.Visible == nil || len(p.calls) != 2)) || code == "ORA-01109" && len(p.calls) != 1 {
			t.Fatal(code, hidden, err, len(p.calls))
		}
		p.calls = nil
		got, err := instances.ReadMemberNames(t.Context(), p, instances.MemberNamesRequest{Visible: visible, ContainerID: 3, Scalar: sourceRef(1), Effective: sourceRef(2)})
		if !errors.Is(got.ScalarFailure, denied) || code == "ORA-01031" && (err != nil || got.Effective == nil || len(p.calls) != 2) || code != "ORA-01031" && len(p.calls) != 1 {
			t.Fatal(code, got, err, len(p.calls))
		}
	}
}

func TestLegacyCountOmitsHintBeforeExecution(t *testing.T) {
	p := &sourceProbe{result: session.Result{Columns: []string{"ROW_COUNT"}, Rows: [][]session.Value{{{Text: "123"}}}}}
	req := objects.OptimizedTableCountRequest{Options: objects.TableCountOptions{OracleMajor: 11, Owner: "Test", Table: "T", ParallelDegree: 2}, Reference: sourceRef(1)}
	got, err := objects.ReadOptimizedTableCountForRelease(t.Context(), p, req, "11.2")
	if err != nil || len(p.calls) != 1 || strings.Contains(p.calls[0].Text, "PARALLEL") || got.Metadata != objects.TableCountMetadataUnsupported || len(got.Rows) != 1 || got.Rows[0].Count.Text != "123" {
		t.Fatal(got, err, p.calls)
	}
}

func TestSelectedOwnerPlans(t *testing.T) {
	for _, version := range []string{"11.2.0.4", "12.1.0.1", "12.1.0.2", "19.21", "23.26.4.1"} {
		c := classification.Context{OracleVersion: version}
		const owner = "App"
		owners := []string{owner}
		ref := sourceRef(1)
		stop := errors.New("stop at query")
		p := &sourceProbe{failures: []error{stop, stop, stop, stop, stop, stop}}
		_, e1 := objects.ReadSelectedObjectTotals(t.Context(), p, objects.ClassifiedObjectTotalsRequest{Options: objects.ClassifiedObjectTotalsOptions{Context: c, Owner: owner}, Reference: ref})
		_, e2 := objects.ReadSelectedObjectInventory(t.Context(), p, objects.ClassifiedObjectInventoryRequest{Options: objects.ClassifiedObjectInventoryOptions{Context: c, Owners: owners}, Reference: ref})
		_, e3 := objects.ReadSelectedInvalidObjects(t.Context(), p, objects.ClassifiedInvalidObjectsRequest{Options: objects.ClassifiedInvalidObjectsOptions{Context: c, Owners: owners}, Reference: ref})
		_, e4 := objects.ReadSelectedObjectStatusDetails(t.Context(), p, objects.ClassifiedObjectStatusDetailsRequest{Options: objects.ClassifiedObjectStatusDetailsOptions{Context: c, Owner: owner}, Reference: ref})
		_, e5 := objects.ReadSelectedObjectIdentities(t.Context(), p, objects.ClassifiedObjectIdentitiesRequest{Options: objects.ClassifiedObjectIdentitiesOptions{Context: c, Owners: owners}, Reference: ref})
		_, e6 := objects.ReadSelectedInvalidDetails(t.Context(), p, objects.ClassifiedInvalidDetailsRequest{Options: objects.ClassifiedInvalidDetailsOptions{Context: c, Owners: owners}, Reference: ref})
		for i, e := range []error{e1, e2, e3, e4, e5, e6} {
			if !errors.Is(e, stop) {
				t.Errorf("%s reader %d: %v", version, i, e)
			}
		}
		for _, s := range p.calls {
			if strings.Contains(s.Text, "ORACLE_MAINTAINED") != (version != "11.2.0.4" && version != "12.1.0.1") {
				t.Errorf("%s unexpected classification", version)
			}
		}
	}
}

func TestReviewedFallbackBoundaries(t *testing.T) {
	ctx := t.Context()
	a, b := sourceRef(1), sourceRef(2)
	denied := &session.Error{Code: "ORA-01031"}
	p := &sourceProbe{failures: []error{denied, denied}}
	h, err := parameters.ReadHiddenInventory(ctx, p, parameters.HiddenInventoryRequest{OracleMajor: 19, InstanceID: 1, Catalog: a, Visible: b})
	if err == nil || h.VisibleAttempt == nil || h.CatalogAttempt == nil || h.VisibleAttempt.Source == h.CatalogAttempt.Source || h.VisibleFailure == nil || h.CatalogFailure == nil {
		t.Fatal(h, err)
	}
	visible := instances.VisibilityResult{State: instances.Available, Provenance: instances.VisibilityProvenance{Provenance: instances.Provenance{Source: "GV$INSTANCE", OracleMajor: 19, Scope: "current_container_and_whole_database_qualified_instances"}, OracleVersion: "19.21", Complete: true}}
	req := instances.MemberNamesRequest{Visible: visible, ContainerID: 3, Scalar: a, Effective: b}
	for _, cause := range []error{session.ErrUnavailable, errors.New("close")} {
		p = &sourceProbe{failures: []error{errors.Join(parameters.ErrSourceInaccessible, cause)}}
		names, err := instances.ReadMemberNames(ctx, p, req)
		if !errors.Is(err, cause) || names.EffectiveAttempted || len(p.calls) != 1 {
			t.Fatal(names, err)
		}
	}
	p = &sourceProbe{failures: []error{denied, denied}}
	if names, err := instances.ReadMemberNames(ctx, p, req); err == nil || !names.EffectiveAttempted || names.Effective != nil {
		t.Fatal(names, err)
	}
	var absent ownershipReader
	if _, err := instances.ReadMemberNames(ctx, absent, req); err == nil {
		t.Fatal("nil reader")
	}
	if _, err := database.ReadRootPDBCount(ctx, absent, database.RootPDBCountRequest{Options: database.PDBCountOptions{Root: true, OracleMajor: 12}, OracleVersion: "12.1", Containers: a, PDBs: b}); err == nil {
		t.Fatal("nil reader")
	}
	p = &sourceProbe{result: session.Result{Columns: []string{"CELL_HASHVAL", "CELL_PATH"}}}
	cells, err := catalog.ReadCellInventory(ctx, p, catalog.CellInventoryRequest{OracleMajor: 11, LegacyColumnsVerified: true, Legacy: b, Limit: rowset.UnlimitedRows})
	if err != nil || cells.Provenance.OracleMajor != 11 || len(p.calls) != 1 || strings.Contains(p.calls[0].Text, "CELL_TYPE") {
		t.Fatal(cells, err)
	}
}

func TestResolvedTableInventory(t *testing.T) {
	for _, v := range []string{"9.2", "11.2", "19.21", "23.26.4.1"} {
		req := objects.TableInventoryRequest{OracleVersion: v, Owner: "App", AllowNamesOnly: true, Statistics: sourceRef(1), Names: sourceRef(2)}
		denied := &session.Error{Code: "ORA-00904"}
		p := &sourceProbe{failures: []error{denied}, result: session.Result{Columns: []string{"TABLE_NAME"}, Rows: [][]session.Value{{{Text: "T"}}}}}
		got, err := objects.ReadTableInventory(t.Context(), p, req)
		if err != nil || got.Statistics != nil || !errors.Is(got.StatisticsFailure, denied) || got.Names == nil || len(got.Names.Rows) != 1 || len(p.calls) != 2 {
			t.Fatal(v, got, err)
		}
		for _, failures := range [][]error{nil, {errors.Join(denied, context.Canceled)}, {session.ErrCapacity}} {
			p.calls = nil
			p.failures = failures
			if _, err := objects.ReadTableInventory(t.Context(), p, req); err == nil || len(p.calls) != 1 {
				t.Fatal(v, err)
			}
		}
	}
}

func TestOptionalVerifierSelection(t *testing.T) {
	for _, request := range []bool{false, true} {
		for _, tc := range []struct {
			v                         string
			major                     int
			valid, maintained, labels bool
		}{
			{"11.1.0.7.0", 11, false, false, false}, {"11.2.0.4.0", 11, true, false, true},
			{"12.1", 12, false, false, false}, {"12.1.0.1.0", 12, true, false, false},
			{"12.1.0.2.0", 12, true, true, true}, {"19.3.0.0.0", 12, false, false, false},
		} {
			o, err := users.InventoryOptionsForRelease(users.Options{OracleVersion: tc.v, OracleMajor: tc.major, IncludePasswordVersions: request})
			if !tc.valid {
				if !errors.Is(err, users.ErrUnsupportedVersion) {
					t.Fatal(tc, err)
				}
				continue
			}
			if err != nil {
				t.Fatal(tc, err)
			}
			sql, _, err := users.InventoryStatement(o)
			if err != nil || strings.Contains(sql, "t.ORACLE_MAINTAINED") != tc.maintained || strings.Contains(sql, "t.PASSWORD_VERSIONS") != (request && tc.labels) {
				t.Fatal(tc, sql, err)
			}
		}
	}
}

func TestReleaseSelectedSources(t *testing.T) {
	for _, c := range []struct {
		v                           string
		edition, history, pl, local bool
	}{
		{"11.1.0.7", false, false, true, false}, {"11.2.0.1", false, false, true, false}, {"11.2.0.2", true, true, true, false}, {"12.1", true, false, true, false}, {"12.2", true, false, true, false}, {"18.4", true, true, true, true}, {"19.3", true, true, true, true}, {"21.3", true, true, true, true}, {"23.26", true, true, true, true},
	} {
		a, e := services.DefinitionsRequestForRelease(c.v, sourceRef(1))
		b, f := patches.HistoryOptionsForRelease(c.v)
		d, g := identity.DatabaseInfoOptionsForRelease(c.v)
		h, i := storage.TempfileOptionsForRelease(c.v)
		if errors.Join(e, f, g, i) != nil || a.Options.IncludeEdition != c.edition || b.IncludeBundleSeries != c.history || d.IncludeSupplementalPL != c.pl || h.IncludeLocal != c.local {
			t.Fatal(c, a, b, d, h, e, f, g, i)
		}
	}
	for _, v := range []string{"9.2", "10.1", "10.2", "26ai", "26.1", ""} {
		_, a := services.DefinitionsRequestForRelease(v, sourceRef(1))
		_, b := patches.HistoryOptionsForRelease(v)
		_, c := identity.DatabaseInfoOptionsForRelease(v)
		_, d := storage.TempfileOptionsForRelease(v)
		if a == nil || b == nil || c == nil || d == nil {
			t.Fatal(v)
		}
	}
}
func TestGlobalAccessScope(t *testing.T) {
	for _, code := range []string{"ORA-00942", "ORA-01031", "ORA-00904"} {
		cause := &session.Error{Code: code}
		r := &sourceProbe{failures: []error{cause}}
		_, err := performance.ReadGlobalTracedSessions(t.Context(), r, performance.GlobalTracedSessionsRequest{Options: performance.GlobalTracedSessionsOptions{OracleVersion: "19.3.0.0.0"}, Reference: sourceRef(1)})
		if performance.GlobalTracedSessionsAccessDenied(err) != (code != "ORA-00904") || performance.GlobalTracedSessionsAccessDenied(cause) || performance.GlobalTracedSessionsAccessDenied(errors.Join(err, errors.New("close"))) {
			t.Fatal(code, err)
		}
	}
}

type bindFailure int

func (bindFailure) Error() string { return "typed failure" }
func TestLocalBindCapability(t *testing.T) {
	code := func(e error) (int, bool) { v, ok := e.(bindFailure); return int(v), ok }
	pure := errors.Join(bindFailure(904), bindFailure(942), bindFailure(1031), bindFailure(12801))
	if !performance.GlobalBindCaptureAllowsLocal(pure, code) {
		t.Fatal("pure capability join")
	}
	for _, e := range []error{nil, (*session.Error)(nil), errors.New("ORA-00942"), errors.Join(pure, bindFailure(1017)), errors.Join(pure, context.Canceled), errors.Join(pure, errors.New("close"))} {
		if performance.GlobalBindCaptureAllowsLocal(e, code) {
			t.Fatal(e)
		}
	}
}

func TestRootPDBCountRetainsFailedSeedAfterMissingColumn(t *testing.T) {
	missing := &session.Error{Code: "ORA-00904"}
	p := &sourceProbe{
		failures: []error{missing},
		result: session.Result{
			Columns: []string{"VISIBLE_PDB_SEED", "NON_SEED_PDBS"},
			Rows:    [][]session.Value{{{Text: "2"}, {Text: "3"}}},
		},
	}
	got, err := database.ReadRootPDBCount(t.Context(), p, database.RootPDBCountRequest{
		Options: database.PDBCountOptions{Root: true, OracleMajor: 19}, OracleVersion: "19.3.0.0.0",
		Reported: sourceRef(1), Containers: sourceRef(2), PDBs: sourceRef(3),
	})
	if !errors.Is(err, database.ErrInvalidEvidence) || got.Count != nil || got.Source != "" || len(p.calls) != 2 || len(got.Attempts) != 2 {
		t.Fatal(got, err, len(p.calls))
	}
	first, last := got.Attempts[0], got.Attempts[1]
	if first.Source != "V$CONTAINERS.PDB_COUNT" || !errors.Is(first.Failure, missing) ||
		last.Source != "V$CONTAINERS" || last.Failure != err || last.SeedVisible {
		t.Fatal(got.Attempts)
	}
}
