package objects

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ViewCollationOptions selects explicit schema owners in an admitted Oracle session.
type ViewCollationOptions struct {
	OracleVersion string
	Owners        []string
}

// ViewCollationRequest carries the caller's SQL reference and buffered limits.
type ViewCollationRequest struct {
	Options   ViewCollationOptions
	Reference reference.Reference
	Limits    rowset.Limits
}

// ViewCollation holds one current-edition dictionary row, including SQL NULL.
type ViewCollation struct {
	Owner, Name, DefaultCollation session.Value
}

// ViewCollationResult contains the captured view collations and dictionary scope.
type ViewCollationResult struct {
	Provenance DatasetProvenance
	Rows       []ViewCollation
}

func viewCollationPlan(options ViewCollationOptions) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	version, _ := oracleversion.Parse(options.OracleVersion)
	// Oracle introduces data-bound collations and DEFAULT_COLLATION in 12.2.
	if !ok || major < 12 || major == 12 && version[1] < 2 {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	if len(options.Owners) == 0 || len(options.Owners) > 1000 {
		return datasetSelection{}, ErrInvalidRequest
	}
	binds, args := make([]string, len(options.Owners)), make([]any, len(options.Owners))
	for i, owner := range options.Owners {
		if owner == "" || !utf8.ValidString(owner) || utf8.RuneCountInString(owner) > 128 || strings.ContainsRune(owner, 0) {
			return datasetSelection{}, ErrInvalidRequest
		}
		binds[i] = "NLSSORT(:" + strconv.Itoa(i+1) + ", 'NLS_SORT=BINARY')"
		args[i] = owner
	}
	return datasetSelection{
		sql: "SELECT v.OWNER AS OWNER, v.VIEW_NAME AS VIEW_NAME, v.DEFAULT_COLLATION AS DEFAULT_COLLATION " +
			"FROM SYS.DBA_VIEWS v WHERE NLSSORT(v.OWNER, 'NLS_SORT=BINARY') IN (" + strings.Join(binds, ", ") + ") ORDER BY v.OWNER, v.VIEW_NAME",
		args: args,
		schema: []rowset.Column{
			{Name: "OWNER", Kind: rowset.Text}, {Name: "VIEW_NAME", Kind: rowset.Text}, {Name: "DEFAULT_COLLATION", Kind: rowset.Text},
		},
		provenance: DatasetProvenance{Source: "DBA_VIEWS", OracleMajor: major, Scope: "current_edition_dictionary", Owners: append([]string(nil), options.Owners...)},
	}, nil
}

// ViewCollationStatement returns the scoped read-only statement and its exact binds.
func ViewCollationStatement(options ViewCollationOptions) (string, []any, error) {
	p, err := viewCollationPlan(options)
	return p.sql, p.args, err
}

// DecodeViewCollations validates the supplied projection without declaring cursor completion.
func DecodeViewCollations(result session.Result, options ViewCollationOptions) (ViewCollationResult, error) {
	p, err := viewCollationPlan(options)
	if err != nil {
		return ViewCollationResult{}, err
	}
	return decodeViewCollations(result, p)
}

func decodeViewCollations(result session.Result, p datasetSelection) (ViewCollationResult, error) {
	index, err := datasetColumns(result, p)
	if err != nil {
		return ViewCollationResult{}, err
	}
	owners := make(map[string]bool, len(p.provenance.Owners))
	for _, owner := range p.provenance.Owners {
		owners[owner] = true
	}
	seen := make(map[[2]string]bool, len(result.Rows))
	rows := make([]ViewCollation, len(result.Rows))
	for i, row := range result.Rows {
		item := ViewCollation{row[index["OWNER"]], row[index["VIEW_NAME"]], row[index["DEFAULT_COLLATION"]]}
		key := [2]string{item.Owner.Text, item.Name.Text}
		if !owners[key[0]] || key[1] == "" || item.Owner.Null || item.Name.Null || seen[key] {
			return ViewCollationResult{}, ErrInvalidEvidence
		}
		seen[key] = true
		rows[i] = item
	}
	return ViewCollationResult{Provenance: p.provenance, Rows: rows}, nil
}

// ReadViewCollations captures a complete bounded dataset using the caller's reader.
func ReadViewCollations(ctx context.Context, reader Reader, request ViewCollationRequest) (ViewCollationResult, error) {
	p, err := viewCollationPlan(request.Options)
	if err != nil {
		return ViewCollationResult{}, err
	}
	if !validDatasetReader(reader) || request.Reference.Validate() != nil {
		return ViewCollationResult{}, ErrInvalidRequest
	}
	limits, err := rowset.Resolve(request.Limits)
	if err != nil {
		return ViewCollationResult{}, err
	}
	if err := datasetReadError(ctx, p, nil); err != nil {
		return ViewCollationResult{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Reference: request.Reference, Text: p.sql, Args: p.args})
	if err := datasetReadError(ctx, p, err); err != nil {
		return ViewCollationResult{}, err
	}
	if !projection.FitsBufferedLimits(result, limits) {
		return ViewCollationResult{}, datasetReadError(ctx, p, rowset.ErrCapacity)
	}
	facts, err := decodeViewCollations(result, p)
	if err := datasetReadError(ctx, p, err); err != nil {
		return ViewCollationResult{}, err
	}
	facts.Provenance.Complete = true
	return facts, nil
}

// ViewCollationRows transfers ownership of the native cursor to the caller.
func ViewCollationRows(ctx context.Context, q rowset.Queryer, options ViewCollationOptions) (*sql.Rows, error) {
	p, err := viewCollationPlan(options)
	if err != nil {
		return nil, err
	}
	rows, err := rowset.Query(ctx, q, p.sql, p.args...)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return rows, nil
}

// ViewCollationJSON publishes only a validated, fully consumed bounded dataset.
func ViewCollationJSON(ctx context.Context, q rowset.Queryer, options ViewCollationOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := viewCollationPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeViewCollations(result, p)
		return err
	})
}
