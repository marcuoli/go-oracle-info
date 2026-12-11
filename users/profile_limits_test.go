package users

import (
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/session"
)

func TestProfileLimitsAssignedExactScope(t *testing.T) {
	options := ProfileLimitsOptions{OracleVersion: "9.2.0.8.0", Username: "Case User"}
	query, args, err := ProfileLimitsStatement(options)
	if err != nil || len(args) != 1 || args[0] != "Case User" || !strings.Contains(query, "JOIN DBA_USERS") ||
		strings.Contains(query, "Case User") {
		t.Fatal(query, args, err)
	}
	raw := session.Result{Columns: strings.Fields("USERNAME PROFILE RESOURCE_TYPE RESOURCE_NAME RESOURCE_LIMIT"),
		Rows: [][]session.Value{{{Text: "Case User"}, {Text: "LIMITED"}, {Text: "PASSWORD"}, {Text: "FAILED_LOGIN_ATTEMPTS"}, {Text: "DEFAULT"}},
			{{Text: "Case User"}, {Text: "LIMITED"}, {Text: "KERNEL"}, {Text: "IDLE_TIME"}, {Null: true}}}}
	rows, err := DecodeProfileLimits(raw, options)
	if err != nil || len(rows) != 2 || rows[0].Limit.Text != "DEFAULT" || !rows[1].Limit.Null {
		t.Fatal(rows, err)
	}
	raw.Rows[1][0].Text = "Other"
	if rows, err := DecodeProfileLimits(raw, options); !errors.Is(err, ErrInvalidEvidence) || rows != nil {
		t.Fatalf("bad late row escaped: %v %v", rows, err)
	}
	options.Profile = "LIMITED"
	if sql, _, err := ProfileLimitsStatement(options); sql != "" || !errors.Is(err, ErrInvalidRequest) {
		t.Fatal(sql, err)
	}
}
