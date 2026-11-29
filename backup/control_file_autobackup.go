package backup

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// AutobackupScope admits the source connection's verified container scope.
type AutobackupScope string

const (
	AutobackupNonCDB  AutobackupScope = "non_cdb"
	AutobackupCDBRoot AutobackupScope = "cdb_root"
)

const controlFileAutobackupName = "CONTROLFILE AUTOBACKUP"

// ErrUnsupportedAutobackupScope identifies releases or scopes that cannot select this fact.
var ErrUnsupportedAutobackupScope = errors.New("RMAN control-file autobackup requires an admitted non-CDB or CDB root")

// ControlFileAutobackupOptions identifies the observed release and caller-admitted
// scope of an open source. The SDK does not change containers or infer scope
// from an empty configuration result.
type ControlFileAutobackupOptions struct {
	OracleVersion string
	Scope         AutobackupScope
}

// ControlFileAutobackupRequest supplies a stable reference and finite result bounds.
type ControlFileAutobackupRequest struct {
	Options   ControlFileAutobackupOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// ControlFileAutobackup preserves an explicitly persisted source row. Value
// retains raw text and SQL NULL. Read and JSON preserve zero rows separately.
type ControlFileAutobackup struct {
	Name, Value, ContainerID, SourceContainerID session.Value
}

// ControlFileAutobackupResult contains the selected persistent setting, if
// visible. An empty result leaves the persisted and effective settings unknown.
type ControlFileAutobackupResult struct {
	Provenance Provenance
	Rows       []ControlFileAutobackup
}

// ControlFileAutobackupStatement selects only the named persistent setting.
// The observed scope and release must already have been admitted by the caller.
func ControlFileAutobackupStatement(options ControlFileAutobackupOptions) (string, []any, error) {
	p, err := controlFileAutobackupPlan(options)
	return p.sql, p.args, err
}

func controlFileAutobackupPlan(options ControlFileAutobackupOptions) (selection, error) {
	version, ok := oracleversion.Parse(options.OracleVersion)
	major, supported := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok || !supported || major < 12 || major == 12 && (version[1] == 1 && version[3] < 2 || version[1] == 2 && version[3] < 1) ||
		major == 23 && version[1] < 26 {
		return selection{}, ErrUnsupportedVersion
	}
	var sourceID string
	var rowContainers string
	switch options.Scope {
	case AutobackupNonCDB:
		if major >= 21 {
			return selection{}, ErrUnsupportedAutobackupScope
		}
		sourceID, rowContainers = "0", "v.CON_ID = 0"
	case AutobackupCDBRoot:
		sourceID, rowContainers = "1", "v.CON_ID IN (0, 1)"
	default:
		return selection{}, ErrUnsupportedAutobackupScope
	}
	const sourceContainer = "TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))"
	return selection{
		sql: "SELECT v.NAME AS NAME, v.VALUE AS VALUE, v.CON_ID AS CON_ID, " + sourceContainer + " AS SOURCE_CON_ID" +
			" FROM V$RMAN_CONFIGURATION v WHERE v.NAME = :1 AND " + rowContainers + " AND " + sourceContainer + " = :2",
		args: []any{controlFileAutobackupName, sourceID},
		schema: []rowset.Column{
			{Name: "NAME", Kind: rowset.Text},
			{Name: "VALUE", Kind: rowset.Text},
			{Name: "CON_ID", Kind: rowset.Integer},
			{Name: "SOURCE_CON_ID", Kind: rowset.Integer},
		},
		provenance: Provenance{Source: "V$RMAN_CONFIGURATION", OracleMajor: major, Scope: string(options.Scope)},
	}, nil
}

// DecodeControlFileAutobackup validates a complete source shape without asserting
// transport completion.
func DecodeControlFileAutobackup(result session.Result, options ControlFileAutobackupOptions) (ControlFileAutobackupResult, error) {
	p, err := controlFileAutobackupPlan(options)
	if err != nil {
		return ControlFileAutobackupResult{}, err
	}
	return decodeControlFileAutobackup(result, p)
}

func decodeControlFileAutobackup(result session.Result, p selection) (ControlFileAutobackupResult, error) {
	index, err := columns(result, p, "CON_ID", "SOURCE_CON_ID")
	if err != nil || len(result.Rows) > 1 {
		return ControlFileAutobackupResult{}, ErrInvalidEvidence
	}
	rows := make([]ControlFileAutobackup, 0, len(result.Rows))
	for _, source := range result.Rows {
		row := ControlFileAutobackup{
			Name: source[index["NAME"]], Value: source[index["VALUE"]], ContainerID: source[index["CON_ID"]],
			SourceContainerID: source[index["SOURCE_CON_ID"]],
		}
		expectedSourceID := p.args[1]
		if row.Name.Null || row.Name.Text != controlFileAutobackupName || row.ContainerID.Null || row.SourceContainerID.Null ||
			row.SourceContainerID.Text != expectedSourceID || (row.ContainerID.Text != "0" && row.ContainerID.Text != expectedSourceID) {
			return ControlFileAutobackupResult{}, ErrInvalidEvidence
		}
		rows = append(rows, row)
	}
	return ControlFileAutobackupResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadControlFileAutobackup reads on the already admitted connection and
// publishes only a complete, validated observation.
func ReadControlFileAutobackup(ctx context.Context, reader Reader, request ControlFileAutobackupRequest) (ControlFileAutobackupResult, error) {
	p, err := controlFileAutobackupPlan(request.Options)
	if err != nil {
		return ControlFileAutobackupResult{}, err
	}
	if !validReader(reader) || request.Reference.Validate() != nil {
		return ControlFileAutobackupResult{}, ErrInvalidRequest
	}
	limits, err := rowset.Resolve(request.Limits)
	if err != nil {
		return ControlFileAutobackupResult{}, err
	}
	if err := readError(ctx, p, nil); err != nil {
		return ControlFileAutobackupResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Reference: request.Reference, Text: p.sql, Args: p.args})
	if err := readError(ctx, p, err); err != nil {
		return ControlFileAutobackupResult{}, err
	}
	if !projection.FitsBufferedLimits(result, limits) {
		return ControlFileAutobackupResult{}, readError(ctx, p, rowset.ErrCapacity)
	}
	facts, err := decodeControlFileAutobackup(result, p)
	if err := readError(ctx, p, err); err != nil {
		return ControlFileAutobackupResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ControlFileAutobackupRows returns the actual native cursor owned by the caller.
func ControlFileAutobackupRows(ctx context.Context, q rowset.Queryer, options ControlFileAutobackupOptions) (*sql.Rows, error) {
	p, err := controlFileAutobackupPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &Error{p.provenance.Source, err}
	}
	return rows, nil
}

// ControlFileAutobackupJSON consumes and validates a separate complete cursor.
func ControlFileAutobackupJSON(ctx context.Context, q rowset.Queryer, options ControlFileAutobackupOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := controlFileAutobackupPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeControlFileAutobackup(result, p)
		return err
	})
}
