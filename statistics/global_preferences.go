package statistics

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// GlobalPreferencesOptions selects current configured DBMS_STATS defaults.
// Empty Names selects the reviewed set for the exact numeric source family.
type GlobalPreferencesOptions struct {
	OracleVersion string
	Names         []string
}

// Preference retains Oracle's configured text, SQL NULL and optional connected
// container. Value holds the configured text returned by the package.
type Preference struct {
	Name              session.Value
	Value             session.Value
	SourceContainerID *session.Value
}

var legacyNames = []string{"CASCADE", "DEGREE", "ESTIMATE_PERCENT", "GRANULARITY", "METHOD_OPT", "NO_INVALIDATE"}
var baselineNames = []string{"AUTOSTATS_TARGET", "INCREMENTAL", "PUBLISH", "STALE_PERCENT"}

// WAIT_TIME_TO_UPDATE_STATUS is listed in the API reference, but the tested
// 19.3 and 19.33 packages reject it with ORA-20001.
var extendedNames = []string{
	"APPROXIMATE_NDV_ALGORITHM", "AUTO_STAT_EXTENSIONS", "CONCURRENT", "GLOBAL_TEMP_TABLE_STATS",
	"INCREMENTAL_LEVEL", "INCREMENTAL_STALENESS", "OPTIONS", "PREFERENCE_OVERRIDES_PARAMETER",
	"STAT_CATEGORY", "TABLE_CACHED_BLOCKS",
}

func globalPreferencesPlan(o GlobalPreferencesOptions) (plan[Preference], error) {
	major, err := releaseMajor(o.OracleVersion, 10)
	if err != nil {
		return plan[Preference]{}, err
	}
	if major == 10 {
		return preferencesPlan(o.OracleVersion, major, "GET_PARAM", "connected_global_preferences", o.Names, legacyNames)
	}
	names := slices.Concat(legacyNames, baselineNames)
	version, _ := oracleversion.Parse(o.OracleVersion)
	if major > 12 || (major == 12 && version[1] == 2) {
		names = append(names, extendedNames...)
	}
	return preferencesPlan(o.OracleVersion, major, "GET_PREFS", "connected_global_preferences", o.Names, names)
}

// Each name contributes exactly one row. A package error invalidates this cursor;
// callers can read a smaller supported subset independently.
func preferencesPlan(version string, major int, function, scope string, names, allowed []string) (plan[Preference], error) {
	if len(names) == 0 {
		names = allowed
	}
	if len(names) > len(allowed) {
		return plan[Preference]{}, ErrInvalidRequest
	}
	selected := make(map[string]bool, len(names))
	for _, name := range names {
		if !slices.Contains(allowed, name) || selected[name] {
			return plan[Preference]{}, ErrInvalidRequest
		}
		selected[name] = true
	}
	p, con := newPlan[Preference](version, "DBMS_STATS."+function, scope, major, "PREFERENCE_NAME", "PREFERENCE_VALUE")
	p.args = make([]any, 0, len(names))
	parts := make([]string, 0, len(names))
	for i, name := range names {
		p.args = append(p.args, name)
		parts = append(parts, fmt.Sprintf("SELECT CAST(:%d AS VARCHAR2(128)) AS PREFERENCE_NAME FROM SYS.DUAL", i+1))
	}
	p.sql = "SELECT n.PREFERENCE_NAME AS PREFERENCE_NAME, SYS.DBMS_STATS." + function + "(n.PREFERENCE_NAME) AS PREFERENCE_VALUE" +
		con + " FROM (" + strings.Join(parts, " UNION ALL ") + ") n ORDER BY NLSSORT(n.PREFERENCE_NAME, 'NLS_SORT=BINARY')"
	p.decodeRow = func(r record) (Preference, bool) {
		name := r.value("PREFERENCE_NAME")
		return Preference{Name: name, Value: r.value("PREFERENCE_VALUE"), SourceContainerID: r.container}, present(name) && selected[name.Text]
	}
	p.validateRows = func(rows []Preference) bool {
		if len(rows) != len(selected) {
			return false
		}
		seen := make(map[string]bool, len(rows))
		for _, row := range rows {
			if seen[row.Name.Text] {
				return false
			}
			seen[row.Name.Text] = true
		}
		return true
	}
	return p, nil
}

// GlobalPreferencesStatement selects the reviewed SQL and its binds.
func GlobalPreferencesStatement(options GlobalPreferencesOptions) (string, []any, error) {
	p, err := globalPreferencesPlan(options)
	return p.sql, p.args, err
}

// DecodeGlobalPreferences validates all selected rows and retains SQL NULL.
func DecodeGlobalPreferences(result session.Result, options GlobalPreferencesOptions) (Result[Preference], error) {
	p, err := globalPreferencesPlan(options)
	if err != nil {
		return Result[Preference]{}, err
	}
	return p.decode(result)
}

// ReadGlobalPreferences reads one complete admitted observation.
func ReadGlobalPreferences(ctx context.Context, reader Reader, request Request[GlobalPreferencesOptions]) (Result[Preference], error) {
	p, err := globalPreferencesPlan(request.Options)
	if err != nil {
		return Result[Preference]{}, err
	}
	return read(ctx, reader, request, p)
}

// GlobalPreferencesRows transfers the actual caller-native cursor.
func GlobalPreferencesRows(ctx context.Context, q rowset.Queryer, options GlobalPreferencesOptions) (*sql.Rows, error) {
	p, err := globalPreferencesPlan(options)
	if err != nil {
		return nil, err
	}
	return p.rows(ctx, q)
}

// GlobalPreferencesJSON consumes a separate cursor within the supplied bounds.
func GlobalPreferencesJSON(ctx context.Context, q rowset.Queryer, options GlobalPreferencesOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := globalPreferencesPlan(options)
	if err != nil {
		return nil, err
	}
	return p.json(ctx, q, limits)
}
