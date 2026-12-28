package database

import (
	"context"
	"database/sql"
	"github.com/marcuoli/go-oracle-info/internal/projection"
	"strconv"
	"strings"

	"github.com/marcuoli/go-oracle-info/internal/oracleversion"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// TDEScope describes an independently admitted OPEN database session.
type TDEScope string

const (
	TDENonCDB TDEScope = "non_cdb"
	TDERoot   TDEScope = "cdb_root"
	TDEPDB    TDEScope = "current_pdb"
)

// TDEOptions selects a reviewed release family and the caller's OPEN scope.
type TDEOptions struct {
	OracleVersion string
	Scope         TDEScope
}

// TDERequest supplies admitted options and a caller-owned SQL reference.
type TDERequest struct {
	Options   TDEOptions
	Reference reference.Reference
}

// TDEIdentity preserves the executing member, raw source container, and observer.
// A nil pointer indicates an unprojected column. A projected SQL NULL has Null set.
type TDEIdentity struct {
	InstanceID          session.Value
	ContainerID         *session.Value
	ObserverContainerID *session.Value
}

const (
	tdeInstance = "TO_NUMBER(SYS_CONTEXT('USERENV','INSTANCE'))"
	tdeObserver = "TO_NUMBER(SYS_CONTEXT('USERENV','CON_ID'))"
)

// Root retains every row the connected account can see, including source ID 0.
// A user PDB read admits its own rows only. The caller establishes that the
// session is OPEN and admitted, including for sources that return no rows.
func tdePlan(options TDEOptions, source string, floor int, fields []rowset.Column, expressions []string, order string) (datasetSelection, error) {
	major, ok := oracleversion.LegacyFactMajor(options.OracleVersion)
	if !ok || major < floor {
		return datasetSelection{}, ErrUnsupportedVersion
	}
	switch options.Scope {
	case TDENonCDB:
		if major >= 21 {
			return datasetSelection{}, ErrUnsupportedVersion
		}
	case TDERoot, TDEPDB:
		if major < 12 {
			return datasetSelection{}, ErrInvalidRequest
		}
	default:
		return datasetSelection{}, ErrInvalidRequest
	}

	fields = append(fields, rowset.Column{Name: "INST_ID", Kind: rowset.Integer})
	expressions = append(expressions, tdeInstance+" AS INST_ID")
	var predicate string
	if major >= 12 {
		fields = append(fields, rowset.Column{Name: "CON_ID", Kind: rowset.Integer},
			rowset.Column{Name: "OBSERVER_CON_ID", Kind: rowset.Integer})
		expressions = append(expressions, "v.CON_ID AS CON_ID", tdeObserver+" AS OBSERVER_CON_ID")
		switch options.Scope {
		case TDENonCDB:
			predicate = " WHERE " + tdeObserver + " = 0 AND v.CON_ID = 0"
		case TDERoot:
			predicate = " WHERE " + tdeObserver + " = 1"
		case TDEPDB:
			predicate = " WHERE " + tdeObserver + " > 2 AND v.CON_ID = " + tdeObserver
		}
		if order == "" {
			order = "CON_ID"
		} else {
			order = "CON_ID, " + order
		}
	}
	if order != "" {
		order = " ORDER BY " + order
	}
	return datasetSelection{
		sql:    "SELECT " + strings.Join(expressions, ", ") + " FROM " + source + " v" + predicate + order,
		schema: fields,
		provenance: DatasetProvenance{
			Source: source, OracleMajor: major, Scope: string(options.Scope),
		},
	}, nil
}

func tdeIndex(result session.Result, p datasetSelection, integerFields ...string) (map[string]int, error) {
	index, err := datasetColumns(result, p, integerFields...)
	if err != nil {
		return nil, err
	}
	observerIndex, multitenant := index["OBSERVER_CON_ID"]
	var firstInstance, firstObserver uint64
	for i, row := range result.Rows {
		instance, err := strconv.ParseUint(row[index["INST_ID"]].Text, 10, 32)
		if err != nil || instance == 0 || (i > 0 && instance != firstInstance) {
			return nil, ErrInvalidEvidence
		}
		firstInstance = instance
		if !multitenant {
			continue
		}
		observer, err := strconv.ParseUint(row[observerIndex].Text, 10, 32)
		if err != nil || (i > 0 && observer != firstObserver) {
			return nil, ErrInvalidEvidence
		}
		firstObserver = observer
		switch TDEScope(p.provenance.Scope) {
		case TDERoot:
			if observer != 1 {
				return nil, ErrInvalidEvidence
			}
		case TDENonCDB, TDEPDB:
			container, err := strconv.ParseUint(row[index["CON_ID"]].Text, 10, 32)
			if err != nil || container != observer ||
				(TDEScope(p.provenance.Scope) == TDENonCDB && observer != 0) ||
				(TDEScope(p.provenance.Scope) == TDEPDB && observer <= 2) {
				return nil, ErrInvalidEvidence
			}
		}
	}
	return index, nil
}

func tdeIdentity(row []session.Value, index map[string]int) TDEIdentity {
	return TDEIdentity{
		InstanceID:          row[index["INST_ID"]],
		ContainerID:         tdeOptional(row, index, "CON_ID"),
		ObserverContainerID: tdeOptional(row, index, "OBSERVER_CON_ID"),
	}
}

func tdeOptional(row []session.Value, index map[string]int, name string) *session.Value {
	i, ok := index[name]
	if !ok {
		return nil
	}
	value := row[i]
	return &value
}

func queryTDE(ctx context.Context, reader Reader, request TDERequest, p datasetSelection) (session.Result, error) {
	if !projection.ValidReader(reader) || request.Reference.Validate() != nil {
		return session.Result{}, ErrInvalidRequest
	}
	if err := datasetReadError(ctx, p, nil); err != nil {
		return session.Result{}, err
	}
	result, err := reader.Query(ctx, session.Statement{Text: p.sql, Reference: request.Reference})
	if err = datasetReadError(ctx, p, err); err != nil {
		return session.Result{}, err
	}
	return result, nil
}

func tdeRows(ctx context.Context, q rowset.Queryer, p datasetSelection) (*sql.Rows, error) {
	rows, err := rowset.Query(ctx, q, p.sql)
	if err != nil {
		return nil, &DatasetError{p.provenance.Source, err}
	}
	return rows, nil
}
