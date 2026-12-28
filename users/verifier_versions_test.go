package users

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/session"
)

func TestVerifierVersionsInventoryOptIn(t *testing.T) {
	const column = "PASSWORD_VERSIONS"
	for _, test := range []struct {
		major     int
		version   string
		supported bool
	}{
		{9, "9.2.0.8.0", false}, {10, "10.1.0.5.0", false}, {10, "10.2.0.5.0", false},
		{11, "11.1.0.7.0", false}, {11, "", false}, {11, "11", false}, {11, "11.2.0.4.0", true},
		{12, "12.1.0.1.0", false}, {12, "12.1", false}, {12, "12.1.0", false}, {12, "12.1.0.2", true}, {12, "12.1.0.2.0", true},
		{12, "12.2.0.1.0", true}, {18, "18.0.0.0.0", true}, {19, "19.3.0.0.0", true},
		{21, "21.3.0.0.0", true}, {23, "23.4.0.0.0", true}, {23, "23.26.4.1.0", true},
		{19, "23.26.4.1.0", false}, {26, "26ai", false}, {19, "", false},
	} {
		major := test.major
		options := Options{OracleMajor: major, OracleVersion: test.version, IncludePasswordVersions: true}
		plan, err := inventoryPlan(options)
		if !test.supported {
			if !errors.Is(err, ErrUnsupportedVersion) || plan.sql != "" {
				t.Fatalf("Oracle %d / %q: %q, %v", major, test.version, plan.sql, err)
			}
			if major >= 11 {
				options.IncludePasswordVersions = false
				sql, _, err := InventoryStatement(options)
				if test.version != "" && test.version != "12.1.0.1.0" {
					if !errors.Is(err, ErrUnsupportedVersion) || sql != "" {
						t.Fatalf("unsafe base layout %q: %q %v", test.version, sql, err)
					}
					continue
				}
				if err != nil || strings.Contains(sql, column) || !strings.Contains(sql, "t.AUTHENTICATION_TYPE AS AUTHENTICATION_TYPE") {
					t.Fatalf("Oracle %d / %q default SQL: %q, %v", major, test.version, sql, err)
				}
			}
			continue
		}
		if err != nil || !strings.Contains(plan.sql, "t.PASSWORD_VERSIONS AS PASSWORD_VERSIONS") || strings.Contains(plan.sql, "t.PASSWORD AS") {
			t.Fatalf("Oracle %d: %q, %v", major, plan.sql, err)
		}
		values := session.Result{}
		var row []session.Value
		for _, col := range plan.schema {
			values.Columns = append(values.Columns, col.Name)
			row = append(row, session.Value{Null: true})
		}
		row[slices.Index(values.Columns, "USERNAME")] = session.Value{Text: "APP"}
		row[slices.Index(values.Columns, "USER_ID")] = session.Value{Text: "10"}
		row[slices.Index(values.Columns, column)] = session.Value{Text: "11G 12C "}
		values.Rows = [][]session.Value{row}
		got, err := DecodeInventory(values, options)
		if err != nil || got.Records[0].PasswordVersions == nil || got.Records[0].PasswordVersions.Text != "11G 12C " {
			t.Fatalf("Oracle %d raw labels: %+v, %v", major, got, err)
		}
		row[slices.Index(values.Columns, column)] = session.Value{Null: true}
		got, err = DecodeInventory(values, options)
		if err != nil || got.Records[0].PasswordVersions == nil || !got.Records[0].PasswordVersions.Null {
			t.Fatalf("Oracle %d SQL NULL: %+v, %v", major, got, err)
		}
		options.IncludePasswordVersions = false
		sql, _, err := InventoryStatement(options)
		if err != nil || strings.Contains(sql, column) {
			t.Fatalf("Oracle %d default SQL: %q, %v", major, sql, err)
		}
	}
}

func TestVerifierVersionsPreservesInventoryProvenanceJSON(t *testing.T) {
	for _, includeVersions := range []bool{false, true} {
		for _, names := range [][]string{nil, {"APP"}} {
			plan, err := inventoryPlan(Options{
				OracleMajor: 19, OracleVersion: "19.3.0.0.0", Names: names, IncludePasswordVersions: includeVersions,
			})
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := json.Marshal(plan.provenance)
			if err != nil {
				t.Fatal(err)
			}
			var fields map[string]jsontext.Value
			if err := json.Unmarshal(encoded, &fields); err != nil {
				t.Fatal(err)
			}
			if _, exists := fields["Names"]; exists {
				t.Errorf("opt-in %t: unexpected provenance field in %s", includeVersions, encoded)
			}
			raw, exists := fields["names"]
			if len(names) == 0 && exists || len(names) != 0 && string(raw) != `["APP"]` {
				t.Errorf("opt-in %t: names %v encoded as %s", includeVersions, names, encoded)
			}
		}
	}
}
