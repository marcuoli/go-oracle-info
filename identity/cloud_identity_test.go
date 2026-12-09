package identity

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestCloudIdentitySelectionAndShape(t *testing.T) {
	for _, version := range []string{"9.2.0.8.0", "10.1.0.5.0", "10.2.0.5.0", "11.1.0.7.0", "11.2.0.4.0", "12.1.0.2.0",
		"12.2.0.1.0", "18.0.0.0.0", "21.3.0.0.0", "23.0.0.0.0", "23.9.0.25.07", "26.1.0.0.0", "26ai", "", "19.33x.0.1.0"} {
		statement, _, err := CloudIdentityStatement(CloudIdentityOptions{OracleVersion: version})
		if statement != "" || !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("version %s admitted without qualification", version)
		}
	}
	for _, tc := range []struct {
		version string
		major   int
	}{
		{"19.3.0.0.0", 19}, {"19.33.0.0.0", 19}, {"19.33.0.1.0", 19},
		{"23.26.0.0.0", 23}, {"23.26.1.0.0", 23}, {"23.26.4.1.0", 23},
	} {
		p, err := cloudIdentityPlan(CloudIdentityOptions{OracleVersion: tc.version})
		if err != nil || p.provenance.OracleMajor != tc.major || p.sql != cloudIdentitySQL || len(p.args) != 0 {
			t.Fatalf("%s: unexpected statement or provenance: %v", tc.version, err)
		}
	}
	options := CloudIdentityOptions{OracleVersion: "23.26.4.1.0"}
	p, err := cloudIdentityPlan(options)
	if err != nil || !strings.Contains(p.sql, "p.CON_ID = TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))") ||
		!strings.Contains(p.sql, "p.CON_ID > 2") ||
		!strings.Contains(p.sql, "p.OPEN_MODE IN ('READ WRITE', 'READ ONLY', 'READ ONLY WITH APPLY')") ||
		!strings.Contains(p.sql, "SYS_CONTEXT('USERENV','CLOUD_SERVICE') IN ('DWCS', 'OLTP', 'JDCS')") ||
		!strings.Contains(p.sql, "'$.INFRASTRUCTURE'") {
		t.Fatal("selector lost current-PDB or Autonomous service guard")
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
		case "CLOUD_SERVICE":
			row[i] = session.Value{Text: "OLTP"}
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
		!got.Rows[0].DatabaseName.Null || !got.Rows[0].DatabaseOCID.Null || got.Provenance.Complete {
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

func TestReadCloudIdentityDistinguishesUnsupportedEmptyAndUnavailable(t *testing.T) {
	options := CloudIdentityOptions{OracleVersion: "23.26.4.1.0"}
	p, err := cloudIdentityPlan(options)
	if err != nil {
		t.Fatal(err)
	}
	columns := make([]string, 0, len(p.schema))
	for _, column := range p.schema {
		columns = append(columns, column.Name)
	}
	ref, err := reference.NewReference("unit", "identity", "CloudIdentity", 1)
	if err != nil {
		t.Fatal(err)
	}
	req := CloudIdentityRequest{Options: options, Reference: ref}
	calls := 0
	var queryError error
	reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
		calls++
		if stmt.Text != p.sql || stmt.Reference != ref {
			t.Fatal("read used a different statement or reference")
		}
		return session.Result{Columns: columns}, queryError
	})
	got, err := ReadCloudIdentity(context.Background(), reader, req)
	if err != nil || !got.Provenance.Complete || len(got.Rows) != 0 || calls != 1 {
		t.Fatalf("empty completion was lost: %+v, %v, calls = %d", got, err, calls)
	}
	queryError = errors.New("ORA-01031: insufficient privileges")
	got, err = ReadCloudIdentity(context.Background(), reader, req)
	if !errors.Is(err, queryError) || got.Provenance.Complete || len(got.Rows) != 0 || calls != 2 {
		t.Fatalf("Oracle error was lost: %+v, %v, calls = %d", got, err, calls)
	}
	req.Options.OracleVersion = "21.3.0.0.0"
	_, err = ReadCloudIdentity(context.Background(), reader, req)
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 2 {
		t.Fatalf("unsupported release reached the reader: %v, calls = %d", err, calls)
	}
}
