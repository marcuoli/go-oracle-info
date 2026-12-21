package objects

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

func TestExactCountTransport(t *testing.T) {
	o := ExactCountOptions{Owner: "Mixed", Table: "T", Partition: "P", Subpartition: "S\"1", OracleVersion: "9.2"}
	for _, v := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1.0.1", "12.1.0.2", "12.2", "18.1", "19.3", "21.3", "23.5", "23.26"} {
		o.OracleVersion = v
		sql, _, err := ExactCountStatement(o)
		if err != nil || !strings.HasSuffix(sql, `"Mixed"."T" SUBPARTITION ("S""1")`) {
			t.Fatal(v, sql, err)
		}
		part := o
		part.Subpartition = ""
		if sql, _, err := ExactCountStatement(part); err != nil || !strings.HasSuffix(sql, ` PARTITION ("P")`) {
			t.Fatal(sql, err)
		}
		part.Partition = ""
		if sql, _, err := ExactCountStatement(part); err != nil || !strings.HasSuffix(sql, `"Mixed"."T"`) {
			t.Fatal(sql, err)
		}
	}
	bad := o
	bad.Partition = ""
	if sql, _, err := ExactCountStatement(bad); sql != "" || !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(sql, err)
	}
	bad = o
	bad.OracleVersion = "26.0"
	if _, _, err := ExactCountStatement(bad); !errors.Is(err, ErrUnsupportedVersion) {
		t.Fatal(err)
	}
	o.ParallelDegree = 2
	sql, _, err := ExactCountStatement(o)
	if err != nil || !strings.Contains(sql, "PARALLEL(2)") {
		t.Fatal(sql, err)
	}
	ref, _ := reference.NewReference("unit", "objects", "member", 1)
	data := session.Result{Columns: []string{"ROW_COUNT"}}
	reader := datasetTestReader(func(_ context.Context, s session.Statement) (session.Result, error) {
		if s.Reference != ref || s.Text != sql {
			t.Fatal(s)
		}
		return data, nil
	})
	req := ExactCountRequest{Options: o, Reference: ref}
	for _, rows := range [][][]session.Value{nil, {{{Null: true}}}, {{{Text: "-1"}}}, {{{Text: "0"}}, {{Text: "1"}}}} {
		data.Rows = rows
		if f, err := ReadExactCount(t.Context(), reader, req); !errors.Is(err, ErrInvalidEvidence) || f.Provenance.Complete {
			t.Fatal(f, err)
		}
	}
	const large = "9223372036854775808100"
	data.Rows = [][]session.Value{{{Text: large}}}
	f, err := ReadExactCount(t.Context(), reader, req)
	if err != nil || !f.Provenance.Complete || f.Count.Text != large || f.Provenance.Partition != "P" {
		t.Fatal(f, err)
	}
	if f, err := DecodeExactCount(data, o); err != nil || f.Provenance.Complete {
		t.Fatal(f, err)
	}
	step := testsql.Step{SQL: sql, Columns: data.Columns, Values: [][]driver.Value{{large}}}
	db, state := testsql.New(t, step)
	rows, err := ExactCountRows(t.Context(), db, o)
	if err != nil || state.Closed() != 0 || !rows.Next() || rows.Close() != nil || state.Closed() != 1 {
		t.Fatal(err)
	}
	db, state = testsql.New(t, step)
	if b, err := ExactCountJSON(t.Context(), db, o, rowset.Limits{}); err != nil || !strings.Contains(string(b), large) || state.Closed() != 1 {
		t.Fatal(string(b), err)
	}
	step.CloseErr = errors.New("close")
	db, state = testsql.New(t, step)
	if b, err := ExactCountJSON(t.Context(), db, o, rowset.Limits{}); err == nil || b != nil || state.Closed() != 1 {
		t.Fatal(string(b), err)
	}
}
