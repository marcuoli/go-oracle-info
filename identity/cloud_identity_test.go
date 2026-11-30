package identity

import (
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/session"
)

func TestCloudIdentitySelectionAndShape(t *testing.T) {
	for _, version := range []string{"9.2.0.8.0", "10.2.0.5.0", "11.2.0.4.0", "12.2.0.1.0", "18.0.0.0.0", "19.33.0.0.0", "21.3.0.0.0", "23.9.0.25.07", "23.26.1.0.0"} {
		statement, _, err := CloudIdentityStatement(CloudIdentityOptions{OracleVersion: version})
		if statement != "" || !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("version %s admitted without qualification", version)
		}
	}
	options := CloudIdentityOptions{OracleVersion: "19.33.0.1.0"}
	p, err := cloudIdentityPlan(options)
	if err != nil || !strings.Contains(p.sql, "p.CON_ID = TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))") ||
		!strings.Contains(p.sql, "p.CON_ID > 2") || !strings.Contains(p.sql, "'$.INFRASTRUCTURE'") {
		t.Fatal("selector lost current-PDB or deployment guard")
	}
	result := session.Result{Columns: make([]string, len(p.schema))}
	row := make([]session.Value, len(p.schema))
	for i, column := range p.schema {
		result.Columns[i] = column.Name
		row[i].Null = true
		switch column.Name {
		case "CON_ID":
			row[i] = session.Value{Text: "62"}
		case "OPEN_MODE":
			row[i] = session.Value{Text: "READ WRITE"}
		case "INFRASTRUCTURE":
			row[i] = session.Value{Text: "Serverless"}
		}
	}
	empty, err := DecodeCloudIdentity(result, options)
	if err != nil || len(empty.Rows) != 0 || empty.Provenance.Complete {
		t.Fatal("empty result lost its meaning")
	}
	result.Rows = [][]session.Value{row}
	got, err := DecodeCloudIdentity(result, options)
	if err != nil || len(got.Rows) != 1 || got.Rows[0].Infrastructure.Text != "Serverless" ||
		!got.Rows[0].DatabaseOCID.Null || got.Provenance.Complete {
		t.Fatalf("typed decode failed: %v", err)
	}
	result.Rows = append(result.Rows, row)
	if invalid, err := DecodeCloudIdentity(result, options); !errors.Is(err, ErrInvalidEvidence) || len(invalid.Rows) != 0 {
		t.Fatal("duplicate scope returned a prefix")
	}
	result.Rows = result.Rows[:1]
	row[0] = session.Value{Text: "1"}
	if invalid, err := DecodeCloudIdentity(result, options); !errors.Is(err, ErrInvalidEvidence) || len(invalid.Rows) != 0 {
		t.Fatal("root was admitted")
	}
}
