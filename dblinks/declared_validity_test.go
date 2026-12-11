package dblinks

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/session"
)

func TestDeclaredValidityDoesNotChangeInventoryOrOpenLink(t *testing.T) {
	for _, major := range []int{9, 10, 11, 12, 26} {
		stmt, args, err := DeclaredValidityStatement(Options{OracleMajor: major})
		if !errors.Is(err, ErrValidityUnsupportedVersion) || stmt != "" || args != nil {
			t.Fatal(major, stmt, args, err)
		}
	}
	for _, major := range []int{18, 19, 21, 23} {
		options := Options{OracleMajor: major, Owners: []string{"PUBLIC"}, Names: []string{"declare@remote"}}
		stmt, args, err := DeclaredValidityStatement(options)
		if err != nil || strings.ContainsAny(stmt, "@;") || !strings.Contains(stmt, "t.VALID AS VALID FROM DBA_DB_LINKS") ||
			!reflect.DeepEqual(args, []any{"PUBLIC", "declare@remote"}) {
			t.Fatal(major, stmt, args, err)
		}
		legacy, _, err := InventoryStatement(options)
		if err != nil || strings.Contains(legacy, " AS VALID") || !strings.Contains(legacy, " AS HOST") {
			t.Fatal(major, legacy, err)
		}
	}
}

func TestDecodeDeclaredValidityPreservesUnknownAndCompleteEmpty(t *testing.T) {
	options := Options{OracleMajor: 23, Owners: []string{"PUBLIC"}}
	keys := []string{"OWNER", "DB_LINK", "VALID"}
	values := [][]session.Value{{{Text: "PUBLIC"}, {Text: "X"}, {Text: "YES"}}, {{Text: "PUBLIC"}, {Text: "Y"}, {Text: "NO"}}, {{Text: "PUBLIC"}, {Text: "Z"}, {Null: true}}}
	result, err := DecodeDeclaredValidity(session.Result{Columns: keys, Rows: values}, options)
	if err != nil || len(result.Records) != 3 || result.Records[0].Valid.Text != "YES" ||
		result.Records[1].Valid.Text != "NO" || !result.Records[2].Valid.Null {
		t.Fatal(result, err)
	}
	values[2][0].Text = "APP"
	result, err = DecodeDeclaredValidity(session.Result{Columns: keys, Rows: values}, options)
	if !errors.Is(err, ErrInvalidEvidence) || result.Records != nil {
		t.Fatal(result, err)
	}
	result, err = DecodeDeclaredValidity(session.Result{Columns: keys}, options)
	if err != nil || result.Records == nil || len(result.Records) != 0 {
		t.Fatal(result, err)
	}
}
