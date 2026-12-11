package metadata

import (
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/session"
)

func TestApplicationDDLExplicitSourcesAndIdentity(t *testing.T) {
	for _, version := range []string{"9.2.0.8.0", "10.1.0.5.0", "10.2.0.5.0", "11.1.0.7.0", "11.2.0.4.0", "12.1.0.2.0", "12.2.0.1.0", "18.0.0.0.0", "19.3.0.0.0", "21.3.0.0.0", "23.0.0.0.0", "23.26.4.1.0"} {
		for _, kind := range []ApplicationKind{ApplicationTable, ApplicationIndex, ApplicationConstraint, ApplicationForeignKey, ApplicationView, ApplicationPackage} {
			options := ApplicationOptions{OracleVersion: version, Kind: kind, Name: "X'OR", Owner: "Case Owner"}
			sql, args, err := ApplicationDDLStatement(options)
			if err != nil || len(args) != 2 || args[0] != "X'OR" || args[1] != "Case Owner" ||
				strings.Contains(sql, "X'OR") || strings.Contains(sql, "SESSION_TRANSFORM") ||
				!strings.Contains(sql, "GET_DDL('"+string(kind)+"',r.OBJECT_NAME,r.OWNER)") {
				t.Fatalf("unexpected selected DDL %s (%v) %q", version, err, sql)
			}
		}
	}
	options := ApplicationOptions{OracleVersion: "19.3.0.0.0", Kind: ApplicationTable, Name: "T", Owner: "SOE"}
	for _, bad := range []ApplicationOptions{
		{OracleVersion: "9.0.1.0", Kind: ApplicationTable, Name: "T", Owner: "SOE"},
		{OracleVersion: "19.3", Kind: "DB_LINK", Name: "T", Owner: "SOE"},
		{OracleVersion: "19.3", Kind: "PACKAGE_BODY", Name: "T", Owner: "SOE"},
		{OracleVersion: "19.3", Kind: ApplicationTable, Name: "T", Owner: "SYS"},
		{OracleVersion: "19.3", Kind: ApplicationTable, Name: "T"},
	} {
		if statement, _, err := ApplicationDDLStatement(bad); statement != "" || err == nil {
			t.Fatal("unadmitted DDL emitted a statement")
		}
	}
	raw := session.Result{Columns: strings.Fields("OBJECT_TYPE OBJECT_NAME OWNER DDL CLOB_CODE_UNITS"),
		Rows: [][]session.Value{{{Text: "TABLE"}, {Text: "T"}, {Text: "SOE"}, {Text: "æ𝄞"}, {Text: "3"}}}}
	got, err := DecodeApplicationDDL(raw, options)
	if err != nil || got.Complete || got.Records[0].DDL.Text != "æ𝄞" {
		t.Fatal(got, err)
	}
	raw.Rows[0][4].Text = "4"
	if prefix, err := DecodeApplicationDDL(raw, options); !errors.Is(err, ErrInvalidEvidence) || prefix.Records != nil {
		t.Fatal("truncated CLOB became evidence", prefix, err)
	}
}
