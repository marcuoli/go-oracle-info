package statistics

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// HighFrequencyDeployment records the caller’s verified deployment or explicit observation mode.
type HighFrequencyDeployment string

const (
	HighFrequencyExadata    HighFrequencyDeployment = "exadata"
	HighFrequencyAutonomous HighFrequencyDeployment = "autonomous"
	// HighFrequencyObservationOnly admits GET_PREFS without asserting feature
	// availability. A returned default does not identify the database system.
	HighFrequencyObservationOnly HighFrequencyDeployment = "observation_only"
)

// HighFrequencyPreferenceNames returns the supported names in the existing
// bind order. Select one at a time to isolate an unavailable preference.
func HighFrequencyPreferenceNames() []string {
	return []string{"AUTO_TASK_STATUS", "AUTO_TASK_INTERVAL", "AUTO_TASK_MAX_RUN_TIME"}
}

// HighFrequencyPreferencesOptions requires an explicit deployment or observation mode.
// A database version or empty execution history does not establish capability.
type HighFrequencyPreferencesOptions struct {
	OracleVersion string
	Deployment    HighFrequencyDeployment
	Names         []string
}

func highFrequencyPreferencesPlan(o HighFrequencyPreferencesOptions) (plan[Preference], error) {
	major, err := releaseMajor(o.OracleVersion, 19)
	if err != nil {
		return plan[Preference]{}, err
	}
	switch o.Deployment {
	case HighFrequencyExadata, HighFrequencyAutonomous, HighFrequencyObservationOnly:
	default:
		return plan[Preference]{}, ErrUnsupportedScope
	}
	names := HighFrequencyPreferenceNames()
	p, err := preferencesPlan(o.OracleVersion, major, "GET_PREFS", "connected_high_frequency_preferences", o.Names, names)
	p.provenance.Deployment = o.Deployment
	return p, err
}

// HighFrequencyPreferencesStatement selects the reviewed SQL and its binds.
func HighFrequencyPreferencesStatement(options HighFrequencyPreferencesOptions) (string, []any, error) {
	p, err := highFrequencyPreferencesPlan(options)
	return p.sql, p.args, err
}

// DecodeHighFrequencyPreferences validates all selected rows and retains SQL NULL.
func DecodeHighFrequencyPreferences(result session.Result, options HighFrequencyPreferencesOptions) (Result[Preference], error) {
	p, err := highFrequencyPreferencesPlan(options)
	if err != nil {
		return Result[Preference]{}, err
	}
	return p.decode(result)
}

// ReadHighFrequencyPreferences reads one complete admitted observation.
func ReadHighFrequencyPreferences(ctx context.Context, reader Reader, request Request[HighFrequencyPreferencesOptions]) (Result[Preference], error) {
	p, err := highFrequencyPreferencesPlan(request.Options)
	if err != nil {
		return Result[Preference]{}, err
	}
	return read(ctx, reader, request, p)
}

// HighFrequencyPreferencesRows transfers the actual caller-native cursor.
func HighFrequencyPreferencesRows(ctx context.Context, q rowset.Queryer, options HighFrequencyPreferencesOptions) (*sql.Rows, error) {
	p, err := highFrequencyPreferencesPlan(options)
	if err != nil {
		return nil, err
	}
	return p.rows(ctx, q)
}

// HighFrequencyPreferencesJSON consumes a separate cursor within the supplied bounds.
func HighFrequencyPreferencesJSON(ctx context.Context, q rowset.Queryer, options HighFrequencyPreferencesOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := highFrequencyPreferencesPlan(options)
	if err != nil {
		return nil, err
	}
	return p.json(ctx, q, limits)
}
