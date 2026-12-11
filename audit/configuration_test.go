package audit

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

type fixtureReader func(context.Context, session.Statement) (session.Result, error)

func (f fixtureReader) Query(ctx context.Context, s session.Statement) (session.Result, error) {
	return f(ctx, s)
}

func TestConfigurationVersionAndSemantics(t *testing.T) {
	for _, tc := range []struct {
		version      string
		source       Source
		want, absent string
		unsupported  bool
	}{
		{"9.2", LegacyStatement, "USER_NAME AS PRINCIPAL", "ENTITY_TYPE", false},
		{"10.1", LegacyPrivilege, "PRIVILEGE AS AUDIT_OPTION", "POLICY_NAME", false},
		{"10.2", UnifiedEnabled, "", "", true},
		{"11.1", UnifiedPolicy, "", "", true},
		{"11.2", LegacyStatement, "PROXY_NAME AS PROXY", "ENTITY_TYPE", false},
		{"12.1.0.2.0", UnifiedEnabled, "USER_NAME AS PRINCIPAL", "ENTITY_TYPE", false},
		{"12.1.0.2.0", UnifiedPolicy, "COMMON AS COMMON", "INHERITED", false},
		{"12.2", UnifiedEnabled, "ENTITY_TYPE AS PRINCIPAL_TYPE", "USER_NAME", false},
		{"18", UnifiedEnabled, "", "", true},
		{"18.0", UnifiedPolicy, "INHERITED AS INHERITED", "ENTITY_NAME", false},
		{"19.3", LegacyPrivilege, "PRIVILEGE AS AUDIT_OPTION", "ENTITY_NAME", false},
		{"21.3", UnifiedPolicy, "INHERITED AS INHERITED", "ENTITY_TYPE", false},
		{"23.0", LegacyStatement, "AUDIT_OPTION AS AUDIT_OPTION", "ENABLED_OPTION", false},
		{"23.26.4.1.0", UnifiedEnabled, "ENTITY_NAME AS PRINCIPAL", "USER_NAME", false},
	} {
		sql, _, err := ConfigurationStatement(Options{OracleVersion: tc.version, Source: tc.source})
		if tc.unsupported {
			if sql != "" || !errors.Is(err, ErrUnsupportedVersion) {
				t.Fatal(tc, sql, err)
			}
			continue
		}
		if err != nil || !strings.Contains(sql, tc.want) || strings.Contains(sql, tc.absent) {
			t.Fatal(tc, sql, err)
		}
	}
}
func TestConfigurationEmptyNullDeniedAndBoundPolicy(t *testing.T) {
	options := Options{OracleVersion: "12.1.0.2", Source: UnifiedEnabled, PolicyName: "Case'Policy"}
	query, args, err := ConfigurationStatement(options)
	if err != nil || len(args) != 1 || args[0] != options.PolicyName || strings.Contains(query, options.PolicyName) {
		t.Fatal(query, args, err)
	}
	col := strings.Fields("POLICY_NAME ENABLED_OPTION PRINCIPAL SUCCESS FAILURE")
	raw := session.Result{Columns: col, Rows: [][]session.Value{{{Text: options.PolicyName}, {Text: "BY"}, {Null: true}, {Text: "YES"}, {Text: "NO"}}}}
	got, err := DecodeConfiguration(raw, options)
	if err != nil || got.Complete || got.Rows[0].PrincipalType != nil || !got.Rows[0].Principal.Null {
		t.Fatal(got, err)
	}
	ref, err := reference.NewReference("fixture", "audit", "read", 1)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Options: options, Reference: ref}
	got, err = ReadConfiguration(t.Context(), fixtureReader(func(context.Context, session.Statement) (session.Result, error) {
		return session.Result{Columns: col}, nil
	}), req)
	if err != nil || !got.Complete || got.Rows == nil || len(got.Rows) != 0 {
		t.Fatal(got, err)
	}
	denied := errors.New("ORA-01031: insufficient privileges")
	got, err = ReadConfiguration(t.Context(), fixtureReader(func(context.Context, session.Statement) (session.Result, error) { return raw, denied }), req)
	if !errors.Is(err, denied) || got.Complete || got.Rows != nil {
		t.Fatal(got, err)
	}
}

type optionReader struct {
	query func(context.Context, session.Statement, session.QueryOptions) (session.Result, error)
}

func (r optionReader) Query(context.Context, session.Statement) (session.Result, error) {
	return session.Result{}, session.ErrCapacity
}

func (r optionReader) QueryWithOptions(ctx context.Context, s session.Statement, options session.QueryOptions) (session.Result, error) {
	return r.query(ctx, s, options)
}

func TestConfigurationUsesPerReadBudget(t *testing.T) {
	ref, err := reference.NewReference("fixture", "audit", "definitions", 1)
	if err != nil {
		t.Fatal(err)
	}
	req := Request{Options: Options{OracleVersion: "19.3", Source: UnifiedPolicy}, Reference: ref}
	p, err := selectConfiguration(req.Options)
	if err != nil {
		t.Fatal(err)
	}
	raw := session.Result{Rows: make([][]session.Value, rowset.DefaultMaxRows+1)}
	var definition []session.Value
	for _, col := range p.schema {
		raw.Columns = append(raw.Columns, col.Name)
		definition = append(definition, session.Value{Text: col.Name})
	}
	for i := range raw.Rows {
		raw.Rows[i] = definition
	}
	reader := optionReader{query: func(_ context.Context, stmt session.Statement, options session.QueryOptions) (session.Result, error) {
		if stmt.Text != p.sql || options.MaxBytes != rowset.DefaultMaxBytes {
			t.Fatalf("unexpected statement or byte budget: %v", options)
		}
		if options.MaxRows < len(raw.Rows) {
			return raw, session.ErrCapacity
		}
		return raw, nil
	}}
	got, err := ReadConfiguration(t.Context(), reader, req)
	if err != nil || !got.Complete || len(got.Rows) != len(raw.Rows) {
		t.Fatalf("full inventory: rows=%d complete=%t err=%v", len(got.Rows), got.Complete, err)
	}
	req.Limits.MaxRows = 2000
	got, err = ReadConfiguration(t.Context(), reader, req)
	if !errors.Is(err, session.ErrCapacity) || got.Complete || got.Rows != nil {
		t.Fatalf("explicit budget: rows=%d complete=%t err=%v", len(got.Rows), got.Complete, err)
	}
}
