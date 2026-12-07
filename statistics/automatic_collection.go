package statistics

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// AutomaticCollectionOptions admits the known connected source release.
type AutomaticCollectionOptions struct{ OracleVersion string }

// AutomaticCollectionStatus distinguishes 10g scheduler state from the
// AutoTask client status. Enabled is absent on the AutoTask client projection.
type AutomaticCollectionStatus struct {
	Name              session.Value
	Status            session.Value
	Enabled           *session.Value
	SourceContainerID *session.Value
}

func automaticCollectionPlan(o AutomaticCollectionOptions) (plan[AutomaticCollectionStatus], error) {
	major, err := releaseMajor(o.OracleVersion, 10)
	if err != nil {
		return plan[AutomaticCollectionStatus]{}, err
	}
	const scope = "connected_dictionary_standard_automatic_statistics"
	var p plan[AutomaticCollectionStatus]
	var name string
	if major == 10 {
		p, _ = newPlan[AutomaticCollectionStatus](o.OracleVersion, "DBA_SCHEDULER_JOBS", scope, major, "NAME", "STATUS", "ENABLED")
		name = "GATHER_STATS_JOB"
		p.sql = "SELECT j.JOB_NAME AS NAME, j.STATE AS STATUS, j.ENABLED AS ENABLED FROM SYS.DBA_SCHEDULER_JOBS j WHERE " +
			exactPredicate("j.OWNER", ":1") + " AND " + exactPredicate("j.JOB_NAME", ":2")
		p.args = []any{"SYS", name}
	} else {
		var con string
		p, con = newPlan[AutomaticCollectionStatus](o.OracleVersion, "DBA_AUTOTASK_CLIENT", scope, major, "NAME", "STATUS")
		name = "auto optimizer stats collection"
		p.sql = "SELECT c.CLIENT_NAME AS NAME, c.STATUS AS STATUS" + con + " FROM SYS.DBA_AUTOTASK_CLIENT c WHERE " + exactPredicate("c.CLIENT_NAME", ":1")
		p.args = []any{name}
	}
	p.decodeRow = func(r record) (AutomaticCollectionStatus, bool) {
		v := AutomaticCollectionStatus{Name: r.value("NAME"), Status: r.value("STATUS"), SourceContainerID: r.container}
		if major == 10 {
			enabled := r.value("ENABLED")
			v.Enabled = &enabled
		}
		return v, present(v.Name) && v.Name.Text == name
	}
	p.validateRows = func(rows []AutomaticCollectionStatus) bool { return len(rows) <= 1 }
	return p, nil
}

// AutomaticCollectionStatement selects the reviewed SQL and its binds.
func AutomaticCollectionStatement(options AutomaticCollectionOptions) (string, []any, error) {
	p, err := automaticCollectionPlan(options)
	return p.sql, p.args, err
}

// DecodeAutomaticCollection validates all selected rows and retains SQL NULL.
func DecodeAutomaticCollection(result session.Result, options AutomaticCollectionOptions) (Result[AutomaticCollectionStatus], error) {
	p, err := automaticCollectionPlan(options)
	if err != nil {
		return Result[AutomaticCollectionStatus]{}, err
	}
	return p.decode(result)
}

// ReadAutomaticCollection reads one complete admitted observation.
func ReadAutomaticCollection(ctx context.Context, reader Reader, request Request[AutomaticCollectionOptions]) (Result[AutomaticCollectionStatus], error) {
	p, err := automaticCollectionPlan(request.Options)
	if err != nil {
		return Result[AutomaticCollectionStatus]{}, err
	}
	return read(ctx, reader, request, p)
}

// AutomaticCollectionRows transfers the actual caller-native cursor.
func AutomaticCollectionRows(ctx context.Context, q rowset.Queryer, options AutomaticCollectionOptions) (*sql.Rows, error) {
	p, err := automaticCollectionPlan(options)
	if err != nil {
		return nil, err
	}
	return p.rows(ctx, q)
}

// AutomaticCollectionJSON consumes a separate cursor within the supplied bounds.
func AutomaticCollectionJSON(ctx context.Context, q rowset.Queryer, options AutomaticCollectionOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := automaticCollectionPlan(options)
	if err != nil {
		return nil, err
	}
	return p.json(ctx, q, limits)
}
