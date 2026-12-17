package objects

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// Synonym retains declared synonym targets without resolving references or opening links.
type Synonym struct {
	Owner       session.Value
	Name        session.Value
	TargetOwner session.Value
	TargetName  session.Value
	DBLink      session.Value
}

// SynonymsOptions supplies the observed numeric release and exact DBA dictionary owner. Use the literal PUBLIC for public declarations.
type SynonymsOptions struct {
	OracleVersion string
	Owner         string
}

// SynonymsRequest supplies the admitted scope and caller-owned statement reference.
type SynonymsRequest struct {
	Options   SynonymsOptions
	Reference reference.Reference
}

// SynonymsResult retains scoped source rows and transport provenance.
type SynonymsResult struct {
	Provenance DatasetProvenance
	Rows       []Synonym
}

// SynonymsStatement selects the reviewed dictionary columns with bound scope.
func SynonymsStatement(options SynonymsOptions) (string, []any, error) {
	p, err := synonymsPlan(options)
	return p.sql, p.args, err
}

func synonymsPlan(options SynonymsOptions) (datasetSelection, error) {
	return scopedDictionaryPlan(options.OracleVersion, "DBA_SYNONYMS", options.Owner, "",
		[]string{"OWNER", "SYNONYM_NAME", "TABLE_OWNER", "TABLE_NAME", "DB_LINK"},
		[]string{"SYNONYM_NAME"})
}

// DecodeSynonyms validates every selected row without asserting transport completion.
func DecodeSynonyms(result session.Result, options SynonymsOptions) (SynonymsResult, error) {
	p, err := synonymsPlan(options)
	if err != nil {
		return SynonymsResult{}, err
	}
	rows, err := decodeSynonyms(result, p)
	if err != nil {
		return SynonymsResult{}, err
	}
	return SynonymsResult{Provenance: p.provenance, Rows: rows}, nil
}

func decodeSynonyms(result session.Result, p datasetSelection) ([]Synonym, error) {
	return decodeScopedDictionary(result, p, func(r []session.Value, col map[string]int) (Synonym, bool) {
		row := synonymDictionaryRow(r, col)
		return row, dictionaryIdentity(row.Name)
	})
}

func synonymDictionaryRow(r []session.Value, col map[string]int) Synonym {
	return Synonym{
		Owner: r[col["OWNER"]], Name: r[col["SYNONYM_NAME"]],
		TargetOwner: r[col["TABLE_OWNER"]], TargetName: r[col["TABLE_NAME"]], DBLink: r[col["DB_LINK"]],
	}
}

// ReadSynonyms executes one complete read on the caller's admitted handle.
func ReadSynonyms(ctx context.Context, reader Reader, request SynonymsRequest) (SynonymsResult, error) {
	p, err := synonymsPlan(request.Options)
	if err != nil {
		return SynonymsResult{}, err
	}
	rows, err := readScopedDictionary(ctx, reader, request.Reference, p, decodeSynonyms)
	if err != nil {
		return SynonymsResult{}, err
	}
	p.provenance.Complete = true
	return SynonymsResult{Provenance: p.provenance, Rows: rows}, nil
}

// SynonymsRows returns the caller's actual native cursor.
func SynonymsRows(ctx context.Context, q rowset.Queryer, options SynonymsOptions) (*sql.Rows, error) {
	p, err := synonymsPlan(options)
	if err != nil {
		return nil, err
	}
	return scopedDictionaryRows(ctx, q, p)
}

// SynonymsJSON owns a separate bounded cursor and publishes only complete results.
func SynonymsJSON(ctx context.Context, q rowset.Queryer, options SynonymsOptions, limits rowset.Limits) (json.RawMessage, error) {
	p, err := synonymsPlan(options)
	if err != nil {
		return nil, err
	}
	return readDatasetJSON(ctx, q, p, limits, func(result session.Result) error {
		_, err := decodeSynonyms(result, p)
		return err
	})
}
