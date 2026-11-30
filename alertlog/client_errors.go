package alertlog

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"time"

	"github.com/marcuoli/go-oracle-info/internal/datetime"
	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ClientErrorsProfile identifies the caller's independently admitted service and access scope.
type ClientErrorsProfile string

// ClientErrorsServerlessOLTPAdmin requires a caller-verified OPEN READ WRITE Autonomous
// Serverless OLTP PDB through TCPS as ADMIN without SYSDBA.
const ClientErrorsServerlessOLTPAdmin ClientErrorsProfile = "serverless_oltp_admin"

// ErrUnsupportedClientErrorsProfile indicates an unqualified service or login scope.
var ErrUnsupportedClientErrorsProfile = errors.New("unqualified Oracle client-errors profile")

// ClientErrorsOptions describes admission, the current PDB, and finite sample bounds.
type ClientErrorsOptions struct {
	OracleVersion string
	Profile       ClientErrorsProfile
	ContainerID   int64
	WindowSeconds int64
	Limit         int
}

// ClientErrorsRequest adds the caller's stable SQL reference.
type ClientErrorsRequest struct {
	Options   ClientErrorsOptions
	Reference reference.Reference
}

// ClientError carries the exact nullable code and nine-digit UTC timestamp.
// ContainerID is the verified current-PDB scope of this observation.
type ClientError struct {
	ErrorNumber  session.Value
	ErrorTimeUTC session.Value
	ContainerID  session.Value
}

// ClientErrorsProvenance records the exact profile and PDB of the bounded sample.
type ClientErrorsProvenance struct {
	Provenance
	OracleVersion string              `json:"oracle_version"`
	Profile       ClientErrorsProfile `json:"profile"`
	ContainerID   int64               `json:"container_id"`
}

// ClientErrorsResult holds visible client errors in source order.
type ClientErrorsResult struct {
	Provenance ClientErrorsProvenance
	Rows       []ClientError
}

var clientErrorsSQL = `SELECT TO_CHAR(sample.ERROR_NUM,'TM9','NLS_NUMERIC_CHARACTERS=''.,''') AS ERROR_NUM,
` + datetime.GregorianUTCTimestamp9("sample.ERROR_TIME") + ` AS ERROR_TIME_UTC,
TO_CHAR(sample.CON_ID,'TM9','NLS_NUMERIC_CHARACTERS=''.,''') AS CON_ID
FROM (SELECT ERROR_NUM, ERROR_TIME, CON_ID FROM SYS.V_$CLIENT_ERRORS
WHERE CON_ID = :1 AND CON_ID = TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID')) AND (ERROR_TIME >= SYS_EXTRACT_UTC(SYSTIMESTAMP)-NUMTODSINTERVAL(:2,'SECOND') OR ERROR_TIME IS NULL)
ORDER BY ERROR_TIME DESC NULLS LAST, ERROR_NUM ASC NULLS LAST) sample
WHERE ROWNUM <= :3 ORDER BY sample.ERROR_TIME DESC NULLS LAST, sample.ERROR_NUM ASC NULLS LAST`

const clientErrorUTCTimestamp = "2006-01-02T15:04:05.000000000Z"

func clientErrorsPlan(options ClientErrorsOptions) (selection, error) {
	// Oracle publishes service-level availability. Admit only the independently
	// verified numeric release and profile until another pair is qualified.
	if options.OracleVersion != "19.33.0.1.0" {
		return selection{}, ErrUnsupportedVersion
	}
	if options.Profile != ClientErrorsServerlessOLTPAdmin {
		return selection{}, ErrUnsupportedClientErrorsProfile
	}
	if options.ContainerID < 3 || options.WindowSeconds < 1 || options.WindowSeconds > 7*86400 ||
		options.Limit < 1 || options.Limit > 1000 {
		return selection{}, ErrInvalidRequest
	}
	return selection{
		sql:  clientErrorsSQL,
		args: []any{options.ContainerID, options.WindowSeconds, options.Limit},
		schema: []rowset.Column{
			{Name: "ERROR_NUM", Kind: rowset.Text},
			{Name: "ERROR_TIME_UTC", Kind: rowset.Text},
			{Name: "CON_ID", Kind: rowset.Text},
		},
		provenance: Provenance{
			Source: "V$CLIENT_ERRORS", OracleMajor: 19, Scope: "current_pdb_client_error_sample",
			Limit: options.Limit, WindowSeconds: options.WindowSeconds,
		},
	}, nil
}

// ClientErrorsStatement selects the bounded current-PDB code, timestamp and container query.
func ClientErrorsStatement(options ClientErrorsOptions) (string, []any, error) {
	p, err := clientErrorsPlan(options)
	return p.sql, p.args, err
}

func clientErrorsProvenance(p selection, options ClientErrorsOptions) ClientErrorsProvenance {
	return ClientErrorsProvenance{
		Provenance: p.provenance, OracleVersion: options.OracleVersion,
		Profile: options.Profile, ContainerID: options.ContainerID,
	}
}

// DecodeClientErrors validates all supplied rows without attesting transport completion.
func DecodeClientErrors(result session.Result, options ClientErrorsOptions) (ClientErrorsResult, error) {
	p, err := clientErrorsPlan(options)
	if err != nil {
		return ClientErrorsResult{}, err
	}
	return decodeClientErrors(result, p, options)
}

func decodeClientErrors(result session.Result, p selection, options ClientErrorsOptions) (ClientErrorsResult, error) {
	c, err := columns(result, p)
	if err != nil || len(result.Rows) > options.Limit {
		return ClientErrorsResult{}, ErrInvalidEvidence
	}
	container := strconv.FormatInt(options.ContainerID, 10)
	rows := make([]ClientError, len(result.Rows))
	previousTime := ""
	sawNullTime := false
	for i, row := range result.Rows {
		code, stamp, id := row[c["ERROR_NUM"]], row[c["ERROR_TIME_UTC"]], row[c["CON_ID"]]
		if id.Null || id.Text != container || (!code.Null && !numeric.IsSignedInteger(code.Text)) {
			return ClientErrorsResult{}, ErrInvalidEvidence
		}
		if stamp.Null {
			sawNullTime = true
		} else {
			parsed, err := time.Parse(clientErrorUTCTimestamp, stamp.Text)
			if err != nil || parsed.Format(clientErrorUTCTimestamp) != stamp.Text ||
				sawNullTime || (previousTime != "" && stamp.Text > previousTime) {
				return ClientErrorsResult{}, ErrInvalidEvidence
			}
			previousTime = stamp.Text
		}
		rows[i] = ClientError{ErrorNumber: code, ErrorTimeUTC: stamp, ContainerID: id}
	}
	return ClientErrorsResult{Provenance: clientErrorsProvenance(p, options), Rows: rows}, nil
}

// ReadClientErrors executes once on the caller's complete bounded reader.
func ReadClientErrors(ctx context.Context, reader Reader, request ClientErrorsRequest) (ClientErrorsResult, error) {
	p, err := clientErrorsPlan(request.Options)
	if err != nil {
		return ClientErrorsResult{}, err
	}
	if !validReader(reader) || request.Reference.Validate() != nil {
		return ClientErrorsResult{}, ErrInvalidRequest
	}
	if err = readError(ctx, p, nil); err != nil {
		return ClientErrorsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Args: p.args, Reference: request.Reference})
	if err = readError(ctx, p, err); err != nil {
		return ClientErrorsResult{}, err
	}
	facts, err := decodeClientErrors(result, p, request.Options)
	if err = readError(ctx, p, err); err != nil {
		return ClientErrorsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ClientErrorsRows returns the actual native cursor for the caller to consume and close.
func ClientErrorsRows(ctx context.Context, q rowset.Queryer, options ClientErrorsOptions) (*sql.Rows, error) {
	p, err := clientErrorsPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &Error{Source: p.provenance.Source, cause: err}
	}
	return rows, nil
}

// ClientErrorsJSON independently consumes a finite native cursor. Any failure
// returns nil JSON, preserving the distinction between unavailable and empty.
func ClientErrorsJSON(ctx context.Context, q rowset.Queryer, options ClientErrorsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := clientErrorsPlan(options)
	if err != nil {
		return nil, err
	}
	provenance := clientErrorsProvenance(p, options)
	provenance.Complete = true
	payload, err := rowset.QueryEnvelopeJSON(ctx, rowset.OpenQuery(q, p.sql, p.args...), p.schema, limits, rowset.EnvelopeOptions{
		Provenance: provenance,
		Validate: projection.ValidateRowset(ErrInvalidEvidence, func(result session.Result) error {
			_, err := decodeClientErrors(result, p, options)
			return err
		}),
	})
	return payload, projection.WrapEnvelopeErrorExcept(err, func(cause error) error {
		return &Error{Source: p.provenance.Source, cause: cause}
	}, "limits", "header")
}
