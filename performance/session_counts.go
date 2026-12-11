package performance

import (
	"context"
	"database/sql"
	"encoding/json"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// SessionCount retains one group of Oracle-visible sessions on the connected
// member. Type preserves Oracle's session type, including background sessions.
// ServiceName and container pointers are nil when the release omits the column.
type SessionCount struct {
	InstanceID        session.Value
	Username          session.Value
	ServiceName       *session.Value
	Status            session.Value
	Type              session.Value
	ContainerID       *session.Value
	SourceContainerID *session.Value
	Count             session.Value
}

// SessionCountsOptions supplies the observed numeric release. The caller admits
// the intended member and container. A complete local read gives no RAC total.
type SessionCountsOptions struct{ OracleVersion string }

// SessionCountsRequest supplies the admitted options and caller-owned reference.
type SessionCountsRequest struct {
	Options   SessionCountsOptions
	Reference reference.Reference
}

// SessionCountsResult contains the selected groups and their visibility provenance.
type SessionCountsResult struct {
	Provenance Provenance
	Rows       []SessionCount
}

// SessionCountsStatement selects local visible session counts by their raw keys.
func SessionCountsStatement(options SessionCountsOptions) (string, error) {
	p, err := sessionCountsPlan(options)
	return p.sql, err
}

func sessionCountsPlan(options SessionCountsOptions) (selection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok {
		return selection{}, ErrUnsupportedVersion
	}
	p := selection{provenance: Provenance{Source: "V$SESSION", OracleMajor: major, Scope: "connected_instance_visible_session_groups"}}
	groupColumns := []string{"USERNAME", "STATUS", "TYPE"}
	if major >= 10 {
		groupColumns = append(groupColumns, "SERVICE_NAME")
	}
	if major >= 12 {
		groupColumns = append(groupColumns, "CON_ID")
	}
	const observer = "TO_NUMBER(SYS_CONTEXT('USERENV', 'CON_ID'))"
	fields := []string{"SYS_CONTEXT('USERENV', 'INSTANCE') AS INST_ID"}
	p.schema = append(p.schema, rowset.Column{Name: "INST_ID", Kind: rowset.Integer})
	groupFields := make([]string, 0, len(groupColumns))
	groupBy := make([]string, 0, 2*len(groupColumns))
	orderBy := make([]string, 0, len(groupColumns))
	for _, name := range groupColumns {
		fields = append(fields, "g."+name+" AS "+name)
		groupFields = append(groupFields, "s."+name+" AS "+name)
		groupBy = append(groupBy, "s."+name)
		kind := rowset.Text
		if name == "CON_ID" {
			kind = rowset.Integer
			orderBy = append(orderBy, "g."+name)
		} else {
			// Keep case-distinct names distinct under a session's linguistic collation.
			groupBy = append(groupBy, "NLSSORT(s."+name+", 'NLS_SORT=BINARY')")
			orderBy = append(orderBy, "NLSSORT(g."+name+", 'NLS_SORT=BINARY')")
		}
		p.schema = append(p.schema, rowset.Column{Name: name, Kind: kind})
	}
	where := ""
	if major >= 12 {
		fields = append(fields, observer+" AS SOURCE_CON_ID")
		p.schema = append(p.schema, rowset.Column{Name: "SOURCE_CON_ID", Kind: rowset.Integer})
		where = " WHERE (" + observer + " = 1 OR s.CON_ID = " + observer + ")"
	}
	fields = append(fields, "g.SESSION_COUNT AS SESSION_COUNT")
	p.schema = append(p.schema, rowset.Column{Name: "SESSION_COUNT", Kind: rowset.Text})
	p.sql = "SELECT " + strings.Join(fields, ", ") + " FROM (SELECT " +
		strings.Join(groupFields, ", ") + ", TO_CHAR(COUNT(*), 'TM9', 'NLS_NUMERIC_CHARACTERS=''.,''') AS SESSION_COUNT" +
		" FROM V$SESSION s" + where + " GROUP BY " + strings.Join(groupBy, ", ") + ") g ORDER BY " + strings.Join(orderBy, ", ")
	return p, nil
}

// DecodeSessionCounts validates exact positive counts and observed scope.
func DecodeSessionCounts(result session.Result, options SessionCountsOptions) (SessionCountsResult, error) {
	p, err := sessionCountsPlan(options)
	if err != nil {
		return SessionCountsResult{}, err
	}
	return decodeSessionCounts(result, p)
}

func decodeSessionCounts(result session.Result, p selection) (SessionCountsResult, error) {
	ints := []string{"INST_ID", "SESSION_COUNT"}
	if p.provenance.OracleMajor >= 12 {
		ints = append(ints, "CON_ID", "SOURCE_CON_ID")
	}
	index, err := columns(result, p, ints...)
	if err != nil {
		return SessionCountsResult{}, err
	}
	rows := make([]SessionCount, len(result.Rows))
	service, hasService := index["SERVICE_NAME"]
	container, hasContainer := index["CON_ID"]
	var observer session.Value
	for i, r := range result.Rows {
		row := SessionCount{
			InstanceID: r[index["INST_ID"]], Username: r[index["USERNAME"]],
			Status: r[index["STATUS"]], Type: r[index["TYPE"]], Count: r[index["SESSION_COUNT"]],
		}
		if row.InstanceID.Null || strings.TrimLeft(row.InstanceID.Text, "0") == "" ||
			row.Count.Null || strings.TrimLeft(row.Count.Text, "0") == "" ||
			(i > 0 && row.InstanceID != rows[0].InstanceID) {
			return SessionCountsResult{}, ErrInvalidEvidence
		}
		if hasService {
			value := r[service]
			row.ServiceName = &value
		}
		if hasContainer {
			source, target := r[index["SOURCE_CON_ID"]], r[container]
			if source.Null || target.Null || (source.Text != "1" && source.Text != target.Text) ||
				(i > 0 && source != observer) {
				return SessionCountsResult{}, ErrInvalidEvidence
			}
			observer = source
			row.ContainerID, row.SourceContainerID = &target, &source
		}
		rows[i] = row
	}
	return SessionCountsResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadSessionCounts executes once through the caller's admitted complete reader.
func ReadSessionCounts(ctx context.Context, reader Reader, request SessionCountsRequest) (SessionCountsResult, error) {
	p, err := sessionCountsPlan(request.Options)
	if err != nil {
		return SessionCountsResult{}, err
	}
	if !validReader(reader) || request.Reference.Validate() != nil {
		return SessionCountsResult{}, ErrInvalidRequest
	}
	if err := readError(ctx, p, nil); err != nil {
		return SessionCountsResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Reference: request.Reference})
	if err = readError(ctx, p, err); err != nil {
		return SessionCountsResult{}, err
	}
	facts, err := decodeSessionCounts(result, p)
	if err = readError(ctx, p, err); err != nil {
		return SessionCountsResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// SessionCountsRows returns the actual caller-native cursor.
func SessionCountsRows(ctx context.Context, q rowset.Queryer, options SessionCountsOptions) (*sql.Rows, error) {
	p, err := sessionCountsPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql)
	if err != nil {
		return nil, &Error{p.provenance.Source, err}
	}
	return rows, nil
}

// SessionCountsJSON owns a separate bounded cursor and rejects partial results.
func SessionCountsJSON(ctx context.Context, q rowset.Queryer, options SessionCountsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := sessionCountsPlan(options)
	if err != nil {
		return nil, err
	}
	return readJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeSessionCounts(result, p)
		return err
	})
}
