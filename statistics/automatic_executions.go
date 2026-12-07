package statistics

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"time"

	"github.com/marcuoli/go-oracle-info/internal/datetime"
	"github.com/marcuoli/go-oracle-info/internal/numeric"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// AutomaticExecutionOrigin limits selection to an optionally requested task kind.
type AutomaticExecutionOrigin string

const (
	StandardAutomaticExecution      AutomaticExecutionOrigin = "AUTO_TASK"
	HighFrequencyAutomaticExecution AutomaticExecutionOrigin = "HIGH_FREQ_AUTO_TASK"
)

// AutomaticExecutionsOptions selects the latest Limit rows in the half-open
// interval [From, Until). Times must have whole-second precision.
// Empty Origin preserves all visible origins. Limit must be between 1 and 10000.
type AutomaticExecutionsOptions struct {
	OracleVersion string
	From, Until   time.Time
	Origin        AutomaticExecutionOrigin
	Limit         int
}

// ExecutionWindow records the exact admitted history sample.
type ExecutionWindow struct {
	From   time.Time                `json:"from_utc"`
	Until  time.Time                `json:"until_utc"`
	Origin AutomaticExecutionOrigin `json:"origin,omitempty"`
	Limit  int                      `json:"limit"`
}

// AutomaticExecution preserves the task's exact identifier, origin, state and
// counters. The two timestamp strings are UTC instants with fractional seconds.
type AutomaticExecution struct {
	OperationID       session.Value
	Origin            session.Value
	Status            session.Value
	StartUTC          session.Value
	EndUTC            session.Value
	Completed         session.Value
	Failed            session.Value
	TimedOut          session.Value
	InProgress        session.Value
	SourceContainerID *session.Value
}

const unixEpoch = "FROM_TZ(TIMESTAMP '1970-01-01 00:00:00', '+00:00')"
const timestampLayout = "2006-01-02T15:04:05.000000000Z"

func automaticExecutionsPlan(o AutomaticExecutionsOptions) (plan[AutomaticExecution], error) {
	major, err := releaseMajor(o.OracleVersion, 19)
	if err != nil {
		return plan[AutomaticExecution]{}, err
	}
	if !o.From.Before(o.Until) || o.From.IsZero() || o.From.UTC().Year() < 1 || o.Until.UTC().Year() > 9999 ||
		o.From.Nanosecond() != 0 || o.Until.Nanosecond() != 0 || o.Limit < 1 || o.Limit > 10000 ||
		(o.Origin != "" && o.Origin != StandardAutomaticExecution && o.Origin != HighFrequencyAutomaticExecution) {
		return plan[AutomaticExecution]{}, ErrInvalidRequest
	}
	p, con := newPlan[AutomaticExecution](o.OracleVersion, "DBA_AUTO_STAT_EXECUTIONS", "connected_dictionary_bounded_latest_execution_sample", major,
		"OPID", "ORIGIN", "STATUS", "START_UTC", "END_UTC", "COMPLETED", "FAILED", "TIMED_OUT", "IN_PROGRESS")
	p.sql = "SELECT " + exactNumber("e.OPID", "OPID") + ", e.ORIGIN AS ORIGIN, e.STATUS AS STATUS, " +
		datetime.GregorianUTC9("e.START_TIME") + " AS START_UTC, " + datetime.GregorianUTC9("e.END_TIME") + " AS END_UTC, " +
		exactNumber("e.COMPLETED", "COMPLETED") + ", " + exactNumber("e.FAILED", "FAILED") + ", " +
		exactNumber("e.TIMED_OUT", "TIMED_OUT") + ", " + exactNumber("e.IN_PROGRESS", "IN_PROGRESS") + con +
		" FROM (SELECT v.OPID, v.ORIGIN, v.STATUS, v.START_TIME, v.END_TIME, v.COMPLETED, v.FAILED, v.TIMED_OUT, v.IN_PROGRESS" +
		" FROM SYS.DBA_AUTO_STAT_EXECUTIONS v WHERE v.START_TIME >= " + unixEpoch + " + NUMTODSINTERVAL(:1, 'SECOND')" +
		" AND v.START_TIME < " + unixEpoch + " + NUMTODSINTERVAL(:2, 'SECOND')"
	p.provenance.Window = &ExecutionWindow{From: o.From.UTC(), Until: o.Until.UTC(), Origin: o.Origin, Limit: o.Limit}
	p.args = []any{o.From.Unix(), o.Until.Unix()}
	if o.Origin != "" {
		p.sql += " AND " + exactPredicate("v.ORIGIN", ":3")
		p.args = append(p.args, string(o.Origin))
	}
	p.args = append(p.args, o.Limit)
	p.sql += " ORDER BY v.START_TIME DESC, v.OPID DESC) e WHERE ROWNUM <= :" + strconv.Itoa(len(p.args)) +
		" ORDER BY e.START_TIME DESC, e.OPID DESC"
	p.decodeRow = func(r record) (AutomaticExecution, bool) {
		v := AutomaticExecution{
			OperationID: r.value("OPID"), Origin: r.value("ORIGIN"), Status: r.value("STATUS"),
			StartUTC: r.value("START_UTC"), EndUTC: r.value("END_UTC"),
			Completed: r.value("COMPLETED"), Failed: r.value("FAILED"), TimedOut: r.value("TIMED_OUT"),
			InProgress: r.value("IN_PROGRESS"), SourceContainerID: r.container,
		}
		for _, value := range []session.Value{v.OperationID, v.Completed, v.Failed, v.TimedOut, v.InProgress} {
			if !value.Null && !numeric.IsUnsignedInteger(value.Text) {
				return v, false
			}
		}
		start, validStart := exactUTCTime(v.StartUTC)
		if !validStart || v.StartUTC.Null || start.Before(o.From) || !start.Before(o.Until) ||
			(o.Origin != "" && (!present(v.Origin) || v.Origin.Text != string(o.Origin))) {
			return v, false
		}
		_, validEnd := exactUTCTime(v.EndUTC)
		return v, validEnd
	}
	p.validateRows = func(rows []AutomaticExecution) bool { return len(rows) <= o.Limit }
	return p, nil
}

func exactNumber(expression, alias string) string {
	return "TO_CHAR(" + expression + ", 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS " + alias
}

func exactUTCTime(value session.Value) (time.Time, bool) {
	if value.Null {
		return time.Time{}, true
	}
	t, err := time.Parse(timestampLayout, value.Text)
	return t, err == nil && t.Format(timestampLayout) == value.Text
}

// AutomaticExecutionsStatement selects the reviewed SQL and its binds.
func AutomaticExecutionsStatement(options AutomaticExecutionsOptions) (string, []any, error) {
	p, err := automaticExecutionsPlan(options)
	return p.sql, p.args, err
}

// DecodeAutomaticExecutions validates all selected rows and retains SQL NULL.
func DecodeAutomaticExecutions(result session.Result, options AutomaticExecutionsOptions) (Result[AutomaticExecution], error) {
	p, err := automaticExecutionsPlan(options)
	if err != nil {
		return Result[AutomaticExecution]{}, err
	}
	return p.decode(result)
}

// ReadAutomaticExecutions reads one complete admitted observation.
func ReadAutomaticExecutions(ctx context.Context, reader Reader, request Request[AutomaticExecutionsOptions]) (Result[AutomaticExecution], error) {
	p, err := automaticExecutionsPlan(request.Options)
	if err != nil {
		return Result[AutomaticExecution]{}, err
	}
	return read(ctx, reader, request, p)
}

// AutomaticExecutionsRows transfers the actual caller-native cursor.
func AutomaticExecutionsRows(ctx context.Context, q rowset.Queryer, options AutomaticExecutionsOptions) (*sql.Rows, error) {
	p, err := automaticExecutionsPlan(options)
	if err != nil {
		return nil, err
	}
	return p.rows(ctx, q)
}

// AutomaticExecutionsJSON consumes a separate cursor within the supplied bounds.
func AutomaticExecutionsJSON(ctx context.Context, q rowset.Queryer, options AutomaticExecutionsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := automaticExecutionsPlan(options)
	if err != nil {
		return nil, err
	}
	return p.json(ctx, q, limits)
}
