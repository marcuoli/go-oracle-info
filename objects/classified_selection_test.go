package objects

import (
	"context"
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/classification"
	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

func TestClassifiedStatisticsBeforeLimit(t *testing.T) {
	for _, version := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1.0.1", "12.1.0.2", "12.2", "18.3", "19.3", "21.0", "23.4", "23.26"} {
		c := classification.Context{OracleVersion: version}
		major, user, object, err := c.Release()
		if err != nil {
			t.Fatal(err)
		}
		o := ClassifiedOldestStatisticsOptions{Context: c, Limit: 10}
		sql, _, err := ClassifiedOldestStatisticsStatement(o)
		if major < 11 {
			if sql != "" || !errors.Is(err, ErrUnsupportedVersion) {
				t.Fatal(version, err)
			}
			continue
		}
		if !user && !errors.Is(err, ErrStatisticsOwnersRequired) {
			t.Fatal(version, err)
		}
		o.Owners = []string{"App"}
		sql, args, err := ClassifiedOldestStatisticsStatement(o)
		plan, planErr := classifiedOldestStatisticsPlan(o)
		if planErr != nil || plan.provenance.OracleMaintainedFilter != (user || object) {
			t.Fatalf("filter provenance %s %+v %v", version, plan.provenance, planErr)
		}
		inner, _, ok := strings.Cut(sql, ") WHERE STATISTICS_RANK<=")
		if err != nil || !ok || !strings.Contains(inner, "FROM SYS.DBA_TAB_STATISTICS s WHERE ") || !strings.Contains(inner, " NOT IN (") || strings.Contains(inner, "SYS.DBA_USERS") != user || strings.Contains(inner, "SYS.DBA_OBJECTS") != object || args[0] != "App" || args[len(args)-1] != 10 {
			t.Fatalf("%s %v %s", version, err, sql)
		}
	}
	c := classification.Context{OracleVersion: "23.26", Autonomous: true, Components: []classification.Component{{Username: "Mi'xed", Reference: "verified"}}}
	o := ClassifiedOldestStatisticsOptions{Context: c, Limit: 10}
	query, args, err := ClassifiedOldestStatisticsStatement(o)
	if err != nil || !slices.Contains(args, any("RMAN$CATALOG")) || !slices.Contains(args, any("Mi'xed")) || strings.Contains(query, "RMAN$CATALOG") || strings.Contains(query, "Mi'xed") || !strings.Contains(query, "TABLE SUBPARTITION") {
		t.Fatal(query, args, err)
	}
	row := []session.Value{{Text: "App"}, {Text: "T"}, {Null: true}, {Null: true}, {Text: "TABLE"}, {Text: "1"}, {Null: true}, {Null: true}, {Null: true}}
	result := session.Result{Columns: statisticsNames(23), Rows: [][]session.Value{row}}
	read := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		if stmt.Text != query || !slices.Equal(stmt.Args, args) {
			t.Fatal("different selection")
		}
		return result, nil
	})
	req := ClassifiedOldestStatisticsRequest{Options: o, Reference: coreReference(t)}
	got, err := ReadClassifiedOldestStatistics(t.Context(), read, req)
	if err != nil || !got.Provenance.Complete || len(got.Rows) != 1 {
		t.Fatal(got, err)
	}
	bad := slices.Clone(row)
	bad[0].Text = "RMAN$CATALOG"
	result.Rows = append(result.Rows, bad)
	if got, err := ReadClassifiedOldestStatistics(t.Context(), read, req); !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil || got.Provenance.Complete {
		t.Fatal(got, err)
	}
	o.Context.Autonomous = false
	_, args, err = ClassifiedOldestStatisticsStatement(o)
	if err != nil || slices.Contains(args, any("RMAN$CATALOG")) {
		t.Fatal(args, err)
	}
}

func TestClassifiedObjectSelectors(t *testing.T) {
	c := classification.Context{OracleVersion: "19.33", Autonomous: true}
	totals := ClassifiedObjectTotalsOptions{Context: c, Owner: "App"}
	invalid := ClassifiedInvalidObjectsOptions{Context: c, Owners: []string{"App", "ADMIN"}}
	for _, which := range []string{"totals", "invalid"} {
		sql, args, err := ClassifiedObjectTotalsStatement(totals)
		boundary := " GROUP BY "
		if which == "invalid" {
			sql, args, err = ClassifiedInvalidObjectsStatement(invalid)
			boundary = " ORDER BY "
		}
		source, _, ok := strings.Cut(sql, boundary)
		if err != nil || !ok || !strings.Contains(source, "SYS.DBA_OBJECTS o WHERE ") || !strings.Contains(source, "o.ORACLE_MAINTAINED") || !strings.Contains(source, "u.ORACLE_MAINTAINED") || !slices.Contains(args, any("RMAN$CATALOG")) {
			t.Fatal(sql, err)
		}
	}
	if _, _, err := ClassifiedInvalidObjectsStatement(ClassifiedInvalidObjectsOptions{Context: c}); !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(err)
	}
	r := coreResult("OWNER,OBJECT_TYPE,OBJECT_NAME,STATUS", session.Value{Text: "ADMIN"}, session.Value{Text: "VIEW"}, session.Value{Text: "V"}, session.Value{Text: "INVALID"})
	if got, err := DecodeClassifiedInvalidObjects(r, invalid); !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
}

func TestClassifiedObjectScopeParity(t *testing.T) {
	for _, version := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1.0.1", "12.1.0.2", "12.2", "18.3", "19.3", "21.3", "23.4", "23.26"} {
		t.Run(version, func(t *testing.T) {
			c := classification.Context{OracleVersion: version, Components: []classification.Component{{Username: "Comp", Reference: "verified"}}}
			_, flag, _, err := c.Release()
			if err != nil {
				t.Fatal(err)
			}
			var predicate string
			check := func(sql string, args []any, err error) {
				t.Helper()
				if !flag {
					if !errors.Is(err, ErrUnsupportedVersion) || sql != "" {
						t.Fatalf("unexpected %v %s", err, sql)
					}
					return
				}
				_, tail, ok := strings.Cut(sql, " FROM SYS.DBA_OBJECTS o WHERE ")
				_, filter, found := strings.Cut(tail, ") AND NLSSORT(o.OWNER,")
				filter, _, _ = strings.Cut(filter, " GROUP BY ")
				filter, _, _ = strings.Cut(filter, " ORDER BY ")
				if err != nil || !ok || !found || !slices.Contains(args, any("Comp")) || args[0] != "App" || !strings.Contains(filter, "o.ORACLE_MAINTAINED") || !strings.Contains(filter, "u.ORACLE_MAINTAINED") || predicate != "" && filter != predicate {
					t.Fatalf("scope drift: %s %v", sql, err)
				}
				predicate = filter
			}
			check(ClassifiedObjectTotalsStatement(ClassifiedObjectTotalsOptions{Context: c, Owner: "App"}))
			check(ClassifiedObjectIdentitiesStatement(ClassifiedObjectIdentitiesOptions{Context: c, Owners: []string{"App"}}))
			check(ClassifiedObjectInventoryStatement(ClassifiedObjectInventoryOptions{Context: c, Owners: []string{"App"}}))
			check(ClassifiedObjectStatusDetailsStatement(ClassifiedObjectStatusDetailsOptions{Context: c, Owner: "App"}))
			check(ClassifiedInvalidObjectsStatement(ClassifiedInvalidObjectsOptions{Context: c, Owners: []string{"App"}}))
			check(ClassifiedInvalidDetailsStatement(ClassifiedInvalidDetailsOptions{Context: c, Owners: []string{"App"}}))
		})
	}
}

func TestClassifiedDetailParity(t *testing.T) {
	c := classification.Context{OracleVersion: "12.1.0.2"}
	owners := []string{"App", "SYS"}
	options := ClassifiedObjectIdentitiesOptions{Context: c, Owners: owners}
	v := func(s string) session.Value { return session.Value{Text: s} }
	null := session.Value{Null: true}
	input := coreResult("OWNER,OBJECT_NAME,SUBOBJECT_NAME,OBJECT_TYPE,OBJECT_ID,EDITION_NAME,SOURCE_CON_ID", v("App"), v("L"), null, v("DATABASE LINK"), null, null, v("3"))
	reader := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) { return input, nil })
	result, err := ReadClassifiedObjectIdentities(t.Context(), reader, ClassifiedObjectIdentitiesRequest{Options: options, Reference: coreReference(t)})
	if err != nil || !result.Provenance.Complete || len(result.Rows) != 1 || !result.Rows[0].ObjectID.Null {
		t.Fatal(result, err)
	}
	input.Rows[0][0] = v("SYS")
	var validation *ObjectIdentityValidationError
	if got, err := DecodeClassifiedObjectIdentities(input, options); !errors.As(err, &validation) || validation.Field != "OWNER" || got.Rows != nil {
		t.Fatal(got, err)
	}
	if got, err := DecodeObjectIdentities(input, ObjectIdentitiesOptions{OracleVersion: c.OracleVersion, Owners: owners}); err != nil || len(got.Rows) != 1 {
		t.Fatal("raw identity changed", got, err)
	}
	inventory := coreResult("OWNER,OBJECT_TYPE,STATUS,OBJECT_COUNT", v("App"), v("TABLE"), null, v("1"))
	inventory.Rows = append(inventory.Rows, []session.Value{v("App"), v("TABLE"), v("N/A"), v("2")})
	grouped, err := DecodeClassifiedObjectInventory(inventory, ClassifiedObjectInventoryOptions{Context: c, Owners: owners})
	if err != nil || len(grouped.Rows) != 2 || !grouped.Rows[0].Status.Null || grouped.Rows[1].Status.Text != "N/A" {
		t.Fatal(grouped, err)
	}
	invalid := coreResult("OWNER,OBJECT_TYPE,OBJECT_NAME,STATUS,CREATED,LAST_DDL_TIME", v("SYS"), v("VIEW"), v("V"), v("INVALID"), null, null)
	if got, err := DecodeClassifiedInvalidDetails(invalid, ClassifiedInvalidDetailsOptions{Context: c, Owners: owners}); !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	detail := coreResult("OWNER,OBJECT_TYPE,OBJECT_NAME,SUBOBJECT_NAME,STATUS,CREATED,LAST_DDL_TIME", v("App"), v("TABLE PARTITION"), v("T"), v("P"), v("N/A"), null, null)
	status, err := DecodeClassifiedObjectStatusDetails(detail, ClassifiedObjectStatusDetailsOptions{Context: c, Owner: "App"})
	if err != nil || len(status.Rows) != 1 || status.Rows[0].SubobjectName.Text != "P" || !status.Rows[0].Created.Null {
		t.Fatal(status, err)
	}
}

func TestClassifiedInvalidDetailsEvidence(t *testing.T) {
	opts := ClassifiedInvalidDetailsOptions{Context: classification.Context{OracleVersion: "12.2"}, Owners: []string{"App"}}
	sql, _, err := ClassifiedInvalidDetailsStatement(opts)
	if err != nil {
		t.Fatal(err)
	}
	columns := []string{"OWNER", "OBJECT_TYPE", "OBJECT_NAME", "STATUS", "CREATED", "LAST_DDL_TIME"}
	for _, n := range []int{0, 1} {
		input := session.Result{Columns: columns, Rows: [][]session.Value{{{Text: "App"}, {Text: "VIEW"}, {Text: "V"}, {Text: "INVALID"}, {Null: true}, {Null: true}}}[:n]}
		pure, err := DecodeClassifiedInvalidDetails(input, opts)
		if err != nil || pure.Provenance.Complete || !pure.Provenance.OracleMaintainedFilter {
			t.Fatal(pure, err)
		}
		r := datasetTestReader(func(context.Context, session.Statement) (session.Result, error) { return input, nil })
		got, err := ReadClassifiedInvalidDetails(t.Context(), r, ClassifiedInvalidDetailsRequest{Options: opts, Reference: coreReference(t)})
		if err != nil || !got.Provenance.Complete || !got.Provenance.OracleMaintainedFilter || len(got.Rows) != n {
			t.Fatal(got, err)
		}
		db, state := testsql.New(t, testsql.Step{SQL: sql, Columns: columns, Values: [][]driver.Value{{"App", "VIEW", "V", "INVALID", nil, nil}}[:n]})
		payload, err := ClassifiedInvalidDetailsJSON(t.Context(), db, opts, rowset.Limits{})
		var result struct {
			Provenance DatasetProvenance `json:"provenance"`
		}
		if err != nil || json.Unmarshal(payload, &result) != nil || state.Closed() != 1 || !result.Provenance.Complete || !result.Provenance.OracleMaintainedFilter || result.Provenance.Scope != got.Provenance.Scope {
			t.Fatal(string(payload), err)
		}
	}
}

func TestClassifiedMultibyteOwner(t *testing.T) {
	c := classification.Context{OracleVersion: "19.3"}
	for _, n := range []int{64, 65} {
		owner := strings.Repeat("\u00e9", n)
		owners := []string{owner}
		check := func(sql string, _ []any, err error) {
			t.Helper()
			if n == 64 && (sql == "" || err != nil) || n == 65 && (sql != "" || !errors.Is(err, ErrInvalidRequest)) {
				t.Fatalf("%d bytes: %q %v", len(owner), sql, err)
			}
		}
		check(ClassifiedObjectIdentitiesStatement(ClassifiedObjectIdentitiesOptions{Context: c, Owners: owners}))
		check(ClassifiedObjectTotalsStatement(ClassifiedObjectTotalsOptions{Context: c, Owner: owner}))
		check(ClassifiedObjectInventoryStatement(ClassifiedObjectInventoryOptions{Context: c, Owners: owners}))
		check(ClassifiedInvalidDetailsStatement(ClassifiedInvalidDetailsOptions{Context: c, Owners: owners}))
		check(ClassifiedInvalidObjectsStatement(ClassifiedInvalidObjectsOptions{Context: c, Owners: owners}))
		check(ClassifiedObjectStatusDetailsStatement(ClassifiedObjectStatusDetailsOptions{Context: c, Owner: owner}))
		if _, _, err := ObjectIdentitiesStatement(ObjectIdentitiesOptions{OracleVersion: c.OracleVersion, Owners: owners}); err != nil {
			t.Fatal("raw owner limit changed", err)
		}
	}
}
