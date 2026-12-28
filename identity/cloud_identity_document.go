package identity

import (
	"context"
	"database/sql"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// CloudIdentityDocumentResult keeps the existing typed observation and the complete
// caller-private payload from its same row. Payload is meaningful only when
// Identity has a row. Its Text preserves the original JSON, including unknown
// keys, ordering, literal nulls and whitespace. Nil counts mean unavailable.
type CloudIdentityDocumentResult struct {
	Identity                 CloudIdentityResult
	Payload                  session.Value `json:"-"`
	ApplicationsCount        *int
	AutonomousDataGuardCount *int
}

const (
	cloudIdentityDocumentColumn   = "CLOUD_IDENTITY"
	cloudIdentityCharactersColumn = "CLOUD_IDENTITY_CHARACTERS"
	// Oracle documents VARCHAR2(32767). UTF-8 text can expand during transcoding.
	cloudIdentityMaxCharacters = 32767
	cloudIdentityDocumentSQL   = cloudIdentityProjection + `,
       p.CLOUD_IDENTITY AS CLOUD_IDENTITY,
       TO_CHAR(LENGTH4(p.CLOUD_IDENTITY),'TM9') AS CLOUD_IDENTITY_CHARACTERS
` + cloudIdentityCurrentPDB
)

func cloudIdentityDocumentPlan(options CloudIdentityOptions) (datasetSelection, error) {
	p, err := cloudIdentityPlan(options)
	if err != nil {
		return datasetSelection{}, err
	}
	p.sql = cloudIdentityDocumentSQL
	p.schema = append(p.schema,
		rowset.Column{Name: cloudIdentityDocumentColumn, Kind: rowset.Text},
		rowset.Column{Name: cloudIdentityCharactersColumn, Kind: rowset.Text},
	)
	return p, nil
}

// CloudIdentityDocumentStatement selects the same legacy fields, then the
// original document and a character count for completeness checking.
func CloudIdentityDocumentStatement(options CloudIdentityOptions) (string, []any, error) {
	p, err := cloudIdentityDocumentPlan(options)
	return p.sql, p.args, err
}

// DecodeCloudIdentityDocument validates one complete document and its scope.
// It leaves transport completion unset.
func DecodeCloudIdentityDocument(result session.Result, options CloudIdentityOptions) (CloudIdentityDocumentResult, error) {
	p, err := cloudIdentityDocumentPlan(options)
	if err != nil {
		return CloudIdentityDocumentResult{}, err
	}
	return decodeCloudIdentityDocument(result, p)
}

func decodeCloudIdentityDocument(result session.Result, p datasetSelection) (CloudIdentityDocumentResult, error) {
	index, err := datasetColumns(result, p)
	if err != nil {
		return CloudIdentityDocumentResult{}, err
	}
	identity, err := decodeCloudIdentityRows(result, p.provenance, index)
	if err != nil {
		return CloudIdentityDocumentResult{}, err
	}
	out := CloudIdentityDocumentResult{Identity: identity}
	if len(result.Rows) == 0 {
		return out, nil
	}
	row := result.Rows[0]
	service := row[index["CLOUD_SERVICE"]]
	if service.Null || (service.Text != "DWCS" && service.Text != "OLTP" && service.Text != "JDCS") {
		return CloudIdentityDocumentResult{}, ErrInvalidEvidence
	}
	payload := row[index[cloudIdentityDocumentColumn]]
	length := row[index[cloudIdentityCharactersColumn]]
	if payload.Null {
		if !length.Null || payload.Text != "" {
			return CloudIdentityDocumentResult{}, ErrInvalidEvidence
		}
		out.Payload = payload
		return out, nil
	}
	if length.Null || len(payload.Text) > utf8.UTFMax*cloudIdentityMaxCharacters || !utf8.ValidString(payload.Text) {
		return CloudIdentityDocumentResult{}, ErrInvalidEvidence
	}
	characters := utf8.RuneCountInString(payload.Text)
	if characters > cloudIdentityMaxCharacters || length.Text != strconv.Itoa(characters) || !jsontext.Value(payload.Text).IsValid(jsontext.AllowDuplicateNames(true)) {
		return CloudIdentityDocumentResult{}, ErrInvalidEvidence
	}
	out.Payload = payload
	out.ApplicationsCount, out.AutonomousDataGuardCount, err = cloudIdentityDocumentCounts(payload.Text)
	if err != nil {
		return CloudIdentityDocumentResult{}, err
	}
	return out, nil
}

// A valid non-object document has no named fields. Only exact unique top-level
// array keys provide counts. The original document retains even ambiguous keys.
func cloudIdentityDocumentCounts(payload string) (*int, *int, error) {
	decoder := jsontext.NewDecoder(strings.NewReader(payload), jsontext.AllowDuplicateNames(true))
	first, err := decoder.ReadToken()
	if err != nil {
		return nil, nil, ErrInvalidEvidence
	}
	if first.Kind() != '{' {
		return nil, nil, nil
	}
	var applications, dataGuard *int
	var seenApplications, seenDataGuard bool
	for decoder.PeekKind() != '}' {
		field, err := decoder.ReadToken()
		if err != nil {
			return nil, nil, ErrInvalidEvidence
		}
		name := field.String() // Consume the borrowed token before reading the value.
		value, valueErr := decoder.ReadValue()
		if valueErr != nil {
			return nil, nil, ErrInvalidEvidence
		}
		switch name {
		case "APPLICATIONS":
			applications = nil
			if !seenApplications {
				applications = cloudIdentityArrayCount(value)
			}
			seenApplications = true
		case "AUTONOMOUS_DATA_GUARD":
			dataGuard = nil
			if !seenDataGuard {
				dataGuard = cloudIdentityArrayCount(value)
			}
			seenDataGuard = true
		}
	}
	return applications, dataGuard, nil
}

func cloudIdentityArrayCount(value jsontext.Value) *int {
	// Decoder already validated this value. Only a literal array denotes a count.
	if len(value) == 0 || value[0] != '[' {
		return nil
	}
	var elements []jsontext.Value
	if json.Unmarshal(value, &elements, jsontext.AllowDuplicateNames(true)) != nil {
		return nil
	}
	count := len(elements)
	return &count
}

// ReadCloudIdentityDocument executes the opt-in read through the caller's
// bounded reader. Its raw payload belongs exclusively to the caller.
func ReadCloudIdentityDocument(ctx context.Context, reader Reader, request CloudIdentityRequest) (CloudIdentityDocumentResult, error) {
	p, err := cloudIdentityDocumentPlan(request.Options)
	if err != nil {
		return CloudIdentityDocumentResult{}, err
	}
	if !projection.ValidReader(reader) || request.Reference.Validate() != nil {
		return CloudIdentityDocumentResult{}, ErrInvalidRequest
	}
	if err = datasetReadError(ctx, p, nil); err != nil {
		return CloudIdentityDocumentResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return CloudIdentityDocumentResult{}, err
	}
	document, err := decodeCloudIdentityDocument(result, p)
	if err = datasetReadError(ctx, p, err); err != nil {
		return CloudIdentityDocumentResult{}, err
	}
	document.Identity.Provenance.Complete = true
	return document, nil
}

// CloudIdentityDocumentRows returns the caller-native cursor including the raw
// private document. The caller owns completeness checks, budgets and Close.
//
//oracleinfo:json CloudIdentityDocumentJSON validate readDatasetJSON p decodeCloudIdentityDocument p
func CloudIdentityDocumentRows(ctx context.Context, q rowset.Queryer, options CloudIdentityOptions) (*sql.Rows, error) {
	p, err := cloudIdentityDocumentPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return rows, nil
}
