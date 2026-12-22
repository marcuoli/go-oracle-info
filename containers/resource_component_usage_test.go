package containers

import (
	"context"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestResourceComponentUsageSelection(t *testing.T) {
	for _, version := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1.0.1", "12.1.0.2", "12.2", "26.0", "19"} {
		sql, err := ResourceComponentUsageStatement(ResourceOptions{version, Root})
		if sql != "" || !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("%s: %q, %v", version, sql, err)
		}
	}
	for _, version := range []string{"12.2.0.1", "18.0", "19.21", "21.0", "23.9", "23.26.4.1.0"} {
		for _, scope := range []Scope{Root, CurrentContainer} {
			options := ResourceOptions{version, scope}
			sql, err := ResourceComponentUsageStatement(options)
			old, oldErr := ResourceUsageStatement(options)
			if err != nil || oldErr != nil ||
				!strings.Contains(sql, " AS BUFFER_CACHE_BYTES") || !strings.Contains(sql, " AS SHARED_POOL_BYTES") ||
				strings.Contains(sql, " AS SGA_BYTES") || strings.Contains(sql, " AS PGA_BYTES") ||
				!strings.Contains(old, " AS SGA_BYTES") || !strings.Contains(old, " AS PGA_BYTES") ||
				strings.Contains(old, " AS BUFFER_CACHE_BYTES") {
				t.Fatalf("%s/%s: %q, %v", version, scope, sql, err)
			}
			_, suffix, ok := strings.Cut(sql, " FROM GV$RSRC_PDB")
			_, oldSuffix, oldOK := strings.Cut(old, " FROM GV$RSRC_PDB")
			if !ok || !oldOK || suffix != oldSuffix {
				t.Fatalf("source or scope changed: %q / %q", suffix, oldSuffix)
			}
		}
	}
}

func TestResourceComponentUsageRetainsScopeAndExactGauges(t *testing.T) {
	opts := ResourceOptions{"19.21.0.0.0", CurrentContainer}
	p, err := resourceComponentUsagePlan(opts)
	if err != nil {
		t.Fatal(err)
	}
	raw := scopeFixture(p, sessionValue("2"), sessionValue("3"), sessionValue("3"),
		sessionValue("18446744073709551616"), session.Value{Null: true})
	facts, err := DecodeResourceComponentUsage(raw, opts)
	if err != nil || facts.Provenance.Complete || len(facts.Rows) != 1 ||
		facts.Rows[0].BufferCacheBytes.Text != "18446744073709551616" || !facts.Rows[0].SharedPoolBytes.Null ||
		facts.Rows[0].InstanceID.Text != "2" || facts.Rows[0].ContainerID.Text != "3" || facts.Rows[0].SourceContainerID.Text != "3" {
		t.Fatalf("decoded %+v, %v", facts, err)
	}
	ref, _ := reference.NewReference("unit", "containers", "ResourceComponentUsage", 1)
	req := ResourceComponentUsageRequest{Options: opts, Reference: ref}
	r := readerFunc(func(_ context.Context, s session.Statement) (session.Result, error) {
		if s.Text != p.sql || s.Reference != ref || len(s.Args) != 0 {
			t.Fatal("statement changed")
		}
		return raw, nil
	})
	facts, err = ReadResourceComponentUsage(t.Context(), r, req)
	if err != nil || !facts.Provenance.Complete || len(facts.Rows) != 1 {
		t.Fatalf("read %+v, %v", facts, err)
	}
	first := raw.Rows[0]
	for _, row := range [][]session.Value{
		{sessionValue("2"), sessionValue("4"), sessionValue("3"), sessionValue("1"), sessionValue("0")},
		{sessionValue("2"), sessionValue("3"), sessionValue("3"), sessionValue("-1"), sessionValue("0")},
	} {
		raw.Rows = [][]session.Value{first, row}
		facts, err = ReadResourceComponentUsage(t.Context(), r, req)
		if !errors.Is(err, ErrInvalidEvidence) || facts.Rows != nil || facts.Provenance.Complete {
			t.Fatalf("invalid second row leaked evidence %+v, %v", facts, err)
		}
	}
	raw.Rows = nil
	facts, err = ReadResourceComponentUsage(t.Context(), r, req)
	if err != nil || !facts.Provenance.Complete || facts.Rows == nil || len(facts.Rows) != 0 {
		t.Fatalf("complete empty %+v, %v", facts, err)
	}
}

func TestResourceComponentUsageCursorAndJSON(t *testing.T) {
	opts := ResourceOptions{"23.26.4.1", Root}
	sql, _ := ResourceComponentUsageStatement(opts)
	const exact = "9007199254740993"
	step := testsql.Step{SQL: sql, Columns: []string{"INST_ID", "CON_ID", "SOURCE_CON_ID", "BUFFER_CACHE_BYTES", "SHARED_POOL_BYTES"},
		Values: [][]driver.Value{{int64(1), int64(3), int64(1), exact, nil}, {int64(2), int64(3), int64(1), "0", "17"}}}
	db, st := testsql.New(t, step)
	cursor, err := ResourceComponentUsageRows(t.Context(), db, opts)
	if err != nil || st.Closed() != 0 || !cursor.Next() {
		t.Fatalf("cursor not transferred: %v", err)
	}
	if err = cursor.Close(); err != nil || st.Closed() != 1 {
		t.Fatalf("close: %v", err)
	}
	db, st = testsql.New(t, step)
	b, err := ResourceComponentUsageJSON(t.Context(), db, opts, rowset.Limits{})
	if err != nil || st.Closed() != 1 || !strings.Contains(string(b), `[1,3,1,"`+exact+`",null],[2,3,1,"0","17"]`) ||
		!strings.Contains(string(b), `"complete":true`) {
		t.Fatalf("JSON %s, %v", b, err)
	}
	db, st = testsql.New(t, step)
	b, err = ResourceComponentUsageJSON(t.Context(), db, opts, rowset.Limits{MaxRows: 1})
	if b != nil || !errors.Is(err, rowset.ErrCapacity) || st.Closed() != 1 {
		t.Fatalf("over-budget capture leaked evidence: %s, %v", b, err)
	}
	step.NextErr = context.Canceled
	db, st = testsql.New(t, step)
	b, err = ResourceComponentUsageJSON(t.Context(), db, opts, rowset.Limits{})
	if !errors.Is(err, context.Canceled) || b != nil || st.Closed() != 1 {
		t.Fatalf("terminal failure leaked evidence: %s, %v", b, err)
	}
}
