package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRepositoryCompanions(t *testing.T) {
	if err := run(filepath.Join("..", ".."), true); err != nil {
		t.Fatal(err)
	}
}

const sample = `package sample

import (
 "context"
 "database/sql"
 "github.com/marcuoli/go-oracle-session/rowset"
)

func ItemsStatement(){}
func DecodeItems(){}
func ReadItems(){}
//oracleinfo:json ItemsJSON validate readJSON plan decodeItems plan
func ItemsRows(ctx context.Context, q rowset.Queryer, options Options)(*sql.Rows,error){
 plan,err:=selectItems(options)
 if err!=nil{return nil,err}
 rows,err:=rowset.Query(ctx,q,plan.sql,plan.args...)
 if err!=nil{return nil,wrap(err)}
 return rows,nil
}
`

func fixture(t *testing.T, src string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "items.go"), []byte(src), 0644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestIndependentCursorAndRegeneration(t *testing.T) {
	dir := fixture(t, sample)
	if run(dir, true) == nil {
		t.Fatal("missing companion passed check")
	}
	if err := run(dir, false); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, output)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"ItemsJSON(ctx context.Context, q rowset.Queryer, options Options, limits rowset.Limits)", "selectItems(options)", "readJSON(ctx, q, plan, limits", "decodeItems(result, plan)"} {
		if !strings.Contains(string(before), want) {
			t.Fatalf("missing %s in %s", want, before)
		}
	}
	if bytes.Contains(before, []byte("rowset.Query(")) || bytes.Contains(before, []byte("database/sql")) {
		t.Fatal("borrowed cursor escaped into JSON path")
	}
	if err := run(dir, true); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, append(before, '\n'), 0644); err != nil {
		t.Fatal(err)
	}
	if run(dir, true) == nil {
		t.Fatal("stale output accepted")
	}
	if err := run(dir, false); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("regeneration drift", err)
	}
	if err := os.WriteFile(path, []byte("package sample\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if run(dir, false) == nil {
		t.Fatal("handwritten file overwritten")
	}
}

func TestReleaseAndClientLimitsLast(t *testing.T) {
	dir := fixture(t, `package sample
func ItemsStatementForRelease(){}
func DecodeItemsForRelease(){}
func ReadItemsForRelease(){}
//oracleinfo:json ItemsJSONForRelease execute readJSON plan
func ItemsRowsForRelease(ctx context.Context,q rowset.Queryer,o Options, version string)(*sql.Rows,error){
 plan:=selectItems(o,version)
 return open(ctx,q,plan)
}
//oracleinfo:json ItemsJSON client
func (c *Client) Items(ctx context.Context, filter Filter)(*sql.Rows,error){
 return facts.ItemsRows(ctx,c.native(),filter)
}
`)
	got, err := generate(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"version string, limits rowset.Limits", "limits ...JSONLimits", "jsonLimits(limits)", "facts.ItemsJSON(ctx, c.native(), filter, resolved)"} {
		if !strings.Contains(string(got), want) {
			t.Fatal(want, string(got))
		}
	}
}

func TestInvalidContracts(t *testing.T) {
	for _, rule := range []string{"", "//oracleinfo:json ItemsJSON validate", "//oracleinfo:json ItemsJSON custom missing", "//oracleinfo:json ItemsJSON unknown", "//oracleinfo:json ItemsJSON client", "//oracleinfo:json ItemsJSON forward"} {
		dir := fixture(t, strings.Replace(sample, "//oracleinfo:json ItemsJSON validate readJSON plan decodeItems plan", rule, 1))
		if _, err := generate(dir); err == nil {
			t.Errorf("accepted %q", rule)
		}
	}
}

func TestRejectUnrelatedCompanionName(t *testing.T) {
	dir := fixture(t, strings.Replace(sample, "ItemsJSON", "OtherJSON", 1))
	if err := run(dir, true); err == nil || !strings.Contains(err.Error(), "companion must be ItemsJSON") {
		t.Fatal(err)
	}
}

func TestFamilyMustBeCompleteAcrossFiles(t *testing.T) {
	dir := fixture(t, strings.Replace(sample, "func ReadItems(){}", "", 1))
	if _, err := generate(dir); err == nil || !strings.Contains(err.Error(), "missing ReadItems") {
		t.Fatal(err)
	}
	other := filepath.Join(dir, "other.go")
	for _, conflict := range []bool{false, true} {
		src := "package sample\nfunc ReadItems(){}\n"
		if conflict {
			src += "func ItemsJSON(){}\n"
		}
		if err := os.WriteFile(other, []byte(src), 0600); err != nil {
			t.Fatal(err)
		}
		if _, err := generate(dir); (err != nil) != conflict {
			t.Fatalf("conflict %v: %v", conflict, err)
		}
	}
}
