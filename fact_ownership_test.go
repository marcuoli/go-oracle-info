package oracleinfo_test

import (
	"bytes"
	"context"
	"database/sql/driver"
	"errors"
	"reflect"
	"testing"

	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-info/memory"
	"github.com/marcuoli/go-oracle-info/storage"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

func TestComponentSelectionAndExactEncoding(t *testing.T) {
	for _, major := range []int{9, 10, 11, 12, 18, 19, 21, 23, 26} {
		stmt, args, err := memory.SGAComponentsStatement(memory.SGAComponentsOptions{OracleMajor: major, Filter: memory.InstanceFilter{Instances: []int64{2, 5}}})
		if major < 11 {
			if !errors.Is(err, memory.ErrUnsupportedVersion) || stmt != "" {
				t.Fatal(major, err)
			}
		} else if err != nil || stmt == "" || !reflect.DeepEqual(args, []any{int64(2), int64(5)}) {
			t.Fatal(major, args, err)
		}
	}
	db, state := testsql.New(t, testsql.Step{Columns: []string{"INST_ID", "POOL", "NAME", "BYTES", "CON_ID"}, Values: [][]driver.Value{{int64(2), nil, "buffer_cache", int64(9007199254740993), nil}}})
	data, err := memory.SGAComponentsJSON(t.Context(), db, memory.SGAComponentsOptions{OracleMajor: 19, Filter: memory.InstanceFilter{Instances: []int64{2}}}, rowset.Limits{})
	if err != nil || !bytes.Contains(data, []byte("9007199254740993")) || state.Closed() != 1 {
		t.Fatal(string(data), err)
	}
}

type ownershipReader func(context.Context, session.Statement) (session.Result, error)

func (r ownershipReader) Query(ctx context.Context, s session.Statement) (session.Result, error) {
	return r(ctx, s)
}

func TestOwnerErrorsAndEmptyAllocation(t *testing.T) {
	empty, err := memory.DecodePGAAllocated(session.Result{Columns: []string{"VALUE"}}, memory.PGAAllocatedOptions{OracleMajor: 19})
	if err != nil || empty.Rows == nil || len(empty.Rows) != 0 {
		t.Fatal(empty, err)
	}
	ref, err := reference.NewReference("unit", "ownership", "allocated", 1)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		source  string
		read    func(ownershipReader) error
		invalid error
	}{
		{"V$SGA", func(r ownershipReader) error {
			_, err := memory.ReadSGAAllocated(t.Context(), r, memory.SGAAllocatedRequest{Options: memory.SGAAllocatedOptions{OracleMajor: 19}, Reference: ref})
			return err
		}, memory.ErrInvalidObservedEvidence},
		{"DBA_DATA_FILES", func(r ownershipReader) error {
			_, err := storage.ReadDatafileSize(t.Context(), r, storage.DatafileSizeRequest{Options: storage.DatafileSizeOptions{OracleMajor: 19}, Reference: ref})
			return err
		}, storage.ErrInvalidEvidence},
	} {
		t.Run(tc.source, func(t *testing.T) {
			err := tc.read(func(context.Context, session.Statement) (session.Result, error) {
				return session.Result{Columns: []string{"UNEXPECTED"}}, nil
			})
			if !errors.Is(err, tc.invalid) {
				t.Fatal(err)
			}
			foreign := errors.New("caller failure")
			err = tc.read(func(context.Context, session.Statement) (session.Result, error) { return session.Result{}, foreign })
			if !errors.Is(err, foreign) || errors.Is(err, tc.invalid) {
				t.Fatal(err)
			}
		})
	}
}
