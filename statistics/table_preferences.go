package statistics

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// TablePreferencesOptions requires an exact owner. An empty Table reads that
// owner's visible explicit preferences. Prefer an exact Table for narrow reads.
type TablePreferencesOptions struct {
	OracleVersion string
	Owner         string
	Table         string
}

// TablePreference is a stored override from the connected dictionary.
type TablePreference struct {
	Owner             session.Value
	Table             session.Value
	Name              session.Value
	Value             session.Value
	SourceContainerID *session.Value
}

func tablePreferencesPlan(o TablePreferencesOptions) (plan[TablePreference], error) {
	major, err := releaseMajor(o.OracleVersion, 11)
	if err != nil {
		return plan[TablePreference]{}, err
	}
	if !exactText(o.Owner) || (o.Table != "" && !exactText(o.Table)) {
		return plan[TablePreference]{}, ErrInvalidRequest
	}
	p, con := newPlan[TablePreference](o.OracleVersion, "DBA_TAB_STAT_PREFS", "connected_dictionary_explicit_table_preferences", major, "OWNER", "TABLE_NAME", "PREFERENCE_NAME", "PREFERENCE_VALUE")
	p.sql = "SELECT p.OWNER AS OWNER, p.TABLE_NAME AS TABLE_NAME, p.PREFERENCE_NAME AS PREFERENCE_NAME, p.PREFERENCE_VALUE AS PREFERENCE_VALUE" +
		con + " FROM SYS.DBA_TAB_STAT_PREFS p WHERE " + exactPredicate("p.OWNER", ":1")
	p.provenance.Owner, p.provenance.Table = o.Owner, o.Table
	p.args = []any{o.Owner}
	if o.Table != "" {
		p.sql += " AND " + exactPredicate("p.TABLE_NAME", ":2")
		p.args = append(p.args, o.Table)
	}
	p.sql += " ORDER BY NLSSORT(p.TABLE_NAME, 'NLS_SORT=BINARY'), NLSSORT(p.PREFERENCE_NAME, 'NLS_SORT=BINARY')"
	p.decodeRow = func(r record) (TablePreference, bool) {
		v := TablePreference{Owner: r.value("OWNER"), Table: r.value("TABLE_NAME"), Name: r.value("PREFERENCE_NAME"), Value: r.value("PREFERENCE_VALUE"), SourceContainerID: r.container}
		return v, present(v.Owner) && v.Owner.Text == o.Owner && present(v.Table) &&
			(o.Table == "" || v.Table.Text == o.Table) && present(v.Name)
	}
	return p, nil
}

// TablePreferencesStatement selects the reviewed SQL and its binds.
func TablePreferencesStatement(options TablePreferencesOptions) (string, []any, error) {
	p, err := tablePreferencesPlan(options)
	return p.sql, p.args, err
}

// DecodeTablePreferences validates all selected rows and retains SQL NULL.
func DecodeTablePreferences(result session.Result, options TablePreferencesOptions) (Result[TablePreference], error) {
	p, err := tablePreferencesPlan(options)
	if err != nil {
		return Result[TablePreference]{}, err
	}
	return p.decode(result)
}

// ReadTablePreferences reads one complete admitted observation.
func ReadTablePreferences(ctx context.Context, reader Reader, request Request[TablePreferencesOptions]) (Result[TablePreference], error) {
	p, err := tablePreferencesPlan(request.Options)
	if err != nil {
		return Result[TablePreference]{}, err
	}
	return read(ctx, reader, request, p)
}

// TablePreferencesRows transfers the actual caller-native cursor.
func TablePreferencesRows(ctx context.Context, q rowset.Queryer, options TablePreferencesOptions) (*sql.Rows, error) {
	p, err := tablePreferencesPlan(options)
	if err != nil {
		return nil, err
	}
	return p.rows(ctx, q)
}

// TablePreferencesJSON consumes a separate cursor within the supplied bounds.
func TablePreferencesJSON(ctx context.Context, q rowset.Queryer, options TablePreferencesOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := tablePreferencesPlan(options)
	if err != nil {
		return nil, err
	}
	return p.json(ctx, q, limits)
}
