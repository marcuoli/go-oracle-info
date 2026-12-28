package identity

import (
	"context"
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

var documentTestOptions = CloudIdentityOptions{OracleVersion: "23.26.4.1.0"}

func completeCloudIdentityFixture(payload session.Value) session.Result {
	plan, _ := cloudIdentityDocumentPlan(documentTestOptions)
	result := session.Result{Columns: make([]string, len(plan.schema)), Rows: [][]session.Value{make([]session.Value, len(plan.schema))}}
	for i, column := range plan.schema {
		result.Columns[i] = column.Name
		value := session.Value{Null: true}
		switch column.Name {
		case "CON_ID":
			value = session.Value{Text: "77"}
		case "OPEN_MODE":
			value = session.Value{Text: "READ WRITE"}
		case "CLOUD_SERVICE":
			value = session.Value{Text: "OLTP"}
		case "INFRASTRUCTURE":
			value = session.Value{Text: "Serverless"}
		case cloudIdentityDocumentColumn:
			value = payload
		case cloudIdentityCharactersColumn:
			if !payload.Null {
				value = session.Value{Text: strconv.Itoa(utf8.RuneCountInString(payload.Text))}
			}
		}
		result.Rows[0][i] = value
	}
	return result
}

func TestCloudIdentityDocumentSelection(t *testing.T) {
	for _, version := range []string{"19.3", "19.33.0.1.0", "23.26.0", "23.26.4.1.0"} {
		options := CloudIdentityOptions{OracleVersion: version}
		legacy, err := cloudIdentityPlan(options)
		if err != nil {
			t.Fatal(err)
		}
		document, err := cloudIdentityDocumentPlan(options)
		if err != nil || document.provenance != legacy.provenance ||
			!reflect.DeepEqual(document.schema[:len(legacy.schema)], legacy.schema) ||
			len(document.schema) != len(legacy.schema)+2 ||
			!strings.HasPrefix(document.sql, cloudIdentityProjection+",\n") ||
			!strings.HasSuffix(document.sql, cloudIdentityCurrentPDB) ||
			!strings.Contains(document.sql, "p.CLOUD_IDENTITY AS CLOUD_IDENTITY,") ||
			!strings.Contains(document.sql, "LENGTH4(p.CLOUD_IDENTITY)") {
			t.Fatalf("%s: projection or admission changed: %v", version, err)
		}
	}
	for _, version := range []string{"9.2", "10.1", "10.2", "11.1", "11.2", "12.1", "12.2", "18.4", "21.3", "23.9", "26.1", "26ai", ""} {
		statement, _, err := CloudIdentityDocumentStatement(CloudIdentityOptions{OracleVersion: version})
		if statement != "" || !errors.Is(err, ErrUnsupportedVersion) {
			t.Fatalf("%s: unsupported release selected SQL", version)
		}
	}
}

func TestDecodeCloudIdentityDocumentPreservesPayload(t *testing.T) {
	for _, tc := range []struct {
		name         string
		raw          string
		null         bool
		applications int
		dataGuard    int
	}{
		{"complete raw JSON", "  { \"future\":[{\"secret\":\"東京\"},null,12345678901234567890], \"APPLICATIONS\":[{},null], \"AUTONOMOUS_DATA_GUARD\":[] }\n", false, 2, 0},
		{"SQL NULL", "", true, -1, -1},
		{"JSON null", "null", false, -1, -1},
		{"absent fields", "{}", false, -1, -1},
		{"wrong shapes", `{"APPLICATIONS":null,"AUTONOMOUS_DATA_GUARD":"[]"}`, false, -1, -1},
		{"wrong case", `{"applications":[],"AUTONOMOUS_DATA_GUARD":{}}`, false, -1, -1},
		{"duplicate applications", `{"APPLICATIONS":[1],"APPLICATIONS":[],"AUTONOMOUS_DATA_GUARD":[2]}`, false, -1, 1},
		{"more than 4000 bytes", `{"FUTURE":"` + strings.Repeat("é", 2500) + `","APPLICATIONS":[]}`, false, 0, -1},
		{"unbounded JSON number retained", "1e1000", false, -1, -1},
		{"root array retained", `["value",null]`, false, -1, -1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := session.Value{Text: tc.raw, Null: tc.null}
			fixture := completeCloudIdentityFixture(input)
			output, err := DecodeCloudIdentityDocument(fixture, documentTestOptions)
			if err != nil || output.Payload != input || output.Identity.Provenance.Complete ||
				len(output.Identity.Rows) != 1 || output.Identity.Rows[0].Infrastructure.Text != "Serverless" ||
				!output.Identity.Rows[0].ApplicationsJSON.Null {
				t.Fatalf("raw or legacy identity changed: %v", err)
			}
			encoded, err := json.Marshal(output)
			if err != nil || strings.Contains(string(encoded), `"Payload"`) {
				t.Fatal("ordinary typed serialization exposed the raw payload", err)
			}
			requireCloudDocumentCount(t, output.ApplicationsCount, tc.applications)
			requireCloudDocumentCount(t, output.AutonomousDataGuardCount, tc.dataGuard)
		})
	}
}

func requireCloudDocumentCount(t *testing.T, count *int, want int) {
	t.Helper()
	if want < 0 && count == nil {
		return
	}
	if count == nil || *count != want {
		t.Fatalf("unexpected array count, want %d", want)
	}
}

func TestDecodeCloudIdentityDocumentRejectsIncompleteEvidence(t *testing.T) {
	for _, tc := range []struct {
		name   string
		change func(*session.Result)
	}{
		{"balanced prefix", func(r *session.Result) { r.Rows[0][25].Text = "100" }},
		{"noncanonical length", func(r *session.Result) { r.Rows[0][25].Text = "02" }},
		{"missing length", func(r *session.Result) { r.Rows[0][25] = session.Value{Null: true} }},
		{"NULL document with length", func(r *session.Result) { r.Rows[0][24] = session.Value{Null: true} }},
		{"root", func(r *session.Result) { r.Rows[0][0].Text = "1" }},
		{"nonautonomous service", func(r *session.Result) { r.Rows[0][5].Text = "generic" }},
		{"duplicate row", func(r *session.Result) { r.Rows = append(r.Rows, r.Rows[0]) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fixture := completeCloudIdentityFixture(session.Value{Text: "{}"})
			tc.change(&fixture)
			doc, err := DecodeCloudIdentityDocument(fixture, documentTestOptions)
			if !errors.Is(err, ErrInvalidEvidence) || doc.Payload.Text != "" || len(doc.Identity.Rows) != 0 {
				t.Fatal("invalid evidence yielded a successful prefix", err)
			}
		})
	}
	for _, text := range []string{`{"private":` + string([]byte{0xff}) + `}`, `{"secret":"unfinished"`, "{}{}", `"` + strings.Repeat("x", cloudIdentityMaxCharacters) + `"`} {
		doc, err := DecodeCloudIdentityDocument(completeCloudIdentityFixture(session.Value{Text: text}), documentTestOptions)
		if !errors.Is(err, ErrInvalidEvidence) || doc.Payload.Text != "" || len(doc.Identity.Rows) != 0 {
			t.Fatal("invalid or oversized JSON yielded evidence", err)
		}
	}
}

func TestReadCloudIdentityDocumentCompletion(t *testing.T) {
	ref, err := reference.NewReference("unit", "identity", "CloudIdentityDocument", 1)
	if err != nil {
		t.Fatal(err)
	}
	request := CloudIdentityRequest{Options: documentTestOptions, Reference: ref}
	result := completeCloudIdentityFixture(session.Value{Text: `{"APPLICATIONS":[]}`})
	statement, _, _ := CloudIdentityDocumentStatement(documentTestOptions)
	for _, mode := range []string{"complete", "empty", "terminal", "cancel"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithCancel(t.Context())
			defer cancel()
			calls := 0
			terminal := errors.New("synthetic private diagnostic")
			reader := datasetTestReader(func(_ context.Context, stmt session.Statement) (session.Result, error) {
				calls++
				if stmt.Text != statement || stmt.Reference != ref {
					t.Fatal("statement or reference changed")
				}
				switch mode {
				case "empty":
					return session.Result{Columns: result.Columns}, nil
				case "terminal":
					return result, terminal
				case "cancel":
					cancel()
				}
				return result, nil
			})
			doc, err := ReadCloudIdentityDocument(ctx, reader, request)
			if calls != 1 {
				t.Fatal("read must use one query")
			}
			switch mode {
			case "complete":
				if err != nil || !doc.Identity.Provenance.Complete || doc.Payload.Text != result.Rows[0][24].Text {
					t.Fatal("complete document missing", err)
				}
				requireCloudDocumentCount(t, doc.ApplicationsCount, 0)
			case "empty":
				if err != nil || !doc.Identity.Provenance.Complete || len(doc.Identity.Rows) != 0 || doc.Payload.Text != "" {
					t.Fatal("empty completion not retained", err)
				}
			default:
				if err == nil || doc.Identity.Provenance.Complete || doc.Payload.Text != "" || strings.Contains(err.Error(), "private diagnostic") {
					t.Fatal("failed read emitted data or leaked a diagnostic")
				}
			}
		})
	}
}

func TestCloudIdentityDocumentNativeCursorAndAtomicJSON(t *testing.T) {
	const original = ` { "future":"é","APPLICATIONS":[] } `
	result := completeCloudIdentityFixture(session.Value{Text: original})
	statement, _, _ := CloudIdentityDocumentStatement(documentTestOptions)
	values := make([]driver.Value, len(result.Columns))
	for i, value := range result.Rows[0] {
		if !value.Null {
			values[i] = value.Text
		}
	}
	step := testsql.Step{SQL: statement, Columns: result.Columns, Values: [][]driver.Value{values}}
	db, state := testsql.New(t, step)
	spy := &datasetSpy{db: db}
	rows, err := CloudIdentityDocumentRows(t.Context(), spy, documentTestOptions)
	if err != nil || rows != spy.last || state.Closed() != 0 || !rows.Next() {
		t.Fatal("native cursor not borrowed", err)
	}
	if err = rows.Close(); err != nil || state.Closed() != 1 {
		t.Fatal("caller could not close cursor", err)
	}
	for _, mode := range []string{"complete", "length", "terminal", "close", "header-limit", "payload-limit"} {
		t.Run(mode, func(t *testing.T) {
			step := step
			limits := rowset.Limits{}
			wantClosed := 1
			switch mode {
			case "length":
				wrong := append([]driver.Value(nil), values...)
				wrong[25] = "100"
				step.Values = [][]driver.Value{wrong}
			case "terminal":
				step.NextErr = errors.New("synthetic terminal")
			case "close":
				step.CloseErr = errors.New("synthetic close")
			case "header-limit":
				limits.MaxBytes = 1
				wantClosed = 0 // The shared rowset rejects its header before querying.
			case "payload-limit":
				limits.MaxBytes = 4096
				large := append([]driver.Value(nil), values...)
				largeDocument := "{\"future\":\"" + strings.Repeat("x", 8192) + "\"}"
				large[24] = largeDocument
				large[25] = strconv.Itoa(len(largeDocument))
				step.Values = [][]driver.Value{large}
			}
			db, state := testsql.New(t, step)
			payload, err := CloudIdentityDocumentJSON(t.Context(), db, documentTestOptions, limits)
			if mode != "complete" {
				if payload != nil || err == nil || state.Closed() != wantClosed {
					t.Fatalf("failed JSON returned data or unexpected close count %d, want %d: %v", state.Closed(), wantClosed, err)
				}
				if strings.HasSuffix(mode, "-limit") && !errors.Is(err, rowset.ErrCapacity) {
					t.Fatal("missing capacity error", err)
				}
				return
			}
			var envelope struct {
				Provenance DatasetProvenance `json:"provenance"`
				Data       rowset.Table      `json:"data"`
			}
			if err != nil || json.Unmarshal(payload, &envelope) != nil || !envelope.Provenance.Complete ||
				len(envelope.Data.Rows) != 1 || len(envelope.Data.Rows[0]) != 26 || envelope.Data.Rows[0][24] != original ||
				state.Closed() != 1 {
				t.Fatal("complete JSON lost exact raw text or cursor ownership", err)
			}
		})
	}
}
