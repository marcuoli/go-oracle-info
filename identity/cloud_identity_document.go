package identity

import (
	"context"
	"database/sql"
	"encoding/json"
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
	if characters > cloudIdentityMaxCharacters || length.Text != strconv.Itoa(characters) || !json.Valid([]byte(payload.Text)) {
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
	decoder := json.NewDecoder(strings.NewReader(payload))
	decoder.UseNumber()
	first, err := decoder.Token()
	if err != nil {
		return nil, nil, ErrInvalidEvidence
	}
	if first != json.Delim('{') {
		return nil, nil, nil
	}
	var applications, dataGuard *int
	var seenApplications, seenDataGuard bool
	for decoder.More() {
		field, err := decoder.Token()
		var value json.RawMessage
		if err != nil || decoder.Decode(&value) != nil {
			return nil, nil, ErrInvalidEvidence
		}
		switch field {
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

func cloudIdentityArrayCount(value json.RawMessage) *int {
	// Decoder already validated this value. Only a literal array denotes a count.
	if len(value) == 0 || value[0] != '[' {
		return nil
	}
	var elements []json.RawMessage
	if json.Unmarshal(value, &elements) != nil {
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
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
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

// CloudIdentityDocumentJSON owns a separate bounded cursor. The result includes
// the full caller-private document as a JSON string column, preserving its text.
func CloudIdentityDocumentJSON(ctx context.Context, q rowset.Queryer, options CloudIdentityOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := cloudIdentityDocumentPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeCloudIdentityDocument(result, p)
		return err
	})
}
