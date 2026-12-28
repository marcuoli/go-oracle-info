package database

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/json/v2"
	"errors"
	"github.com/marcuoli/go-oracle-info/internal/testsql"
	"github.com/marcuoli/go-oracle-info/memory"
	"github.com/marcuoli/go-oracle-info/storage"
	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
	"reflect"
	"testing"
)

type datasetTestReader func(context.Context, session.Statement) (session.Result, error)

func (f datasetTestReader) Query(c context.Context, s session.Statement) (session.Result, error) {
	return f(c, s)
}

type datasetSpy struct {
	db   *sql.DB
	last *sql.Rows
}

func (s *datasetSpy) QueryContext(c context.Context, q string, a ...any) (*sql.Rows, error) {
	r, e := s.db.QueryContext(c, q, a...)
	s.last = r
	return r, e
}

func TestDatasetConfigurationCompleteAPI(t *testing.T) {
	options := ConfigurationOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "database", "Configuration", 1)
	cols := []string{"VALUE"}
	values := []driver.Value{"TRUE"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "TRUE"}}}}
	decoded, err := DecodeConfiguration(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], ConfigurationRow{Value: session.Value{Text: "TRUE"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := ReadConfiguration(t.Context(), reader, ConfigurationRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := DecodeConfiguration(bad, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = ReadConfiguration(ctx, reader, ConfigurationRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = ReadConfiguration(t.Context(), reader, ConfigurationRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadConfiguration(t.Context(), reader, ConfigurationRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := ConfigurationRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := ConfigurationJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"TRUE"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadConfiguration(t.Context(), reader, ConfigurationRequest{Options: options})
	if !errors.Is(err, ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := ConfigurationJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := ConfigurationJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := ConfigurationJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := ConfigurationJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetEndianCompleteAPI(t *testing.T) {
	options := EndianOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "database", "Endian", 1)
	cols := []string{"VALUE"}
	values := []driver.Value{"Little"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "Little"}}}}
	decoded, err := DecodeEndian(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], EndianRow{Value: session.Value{Text: "Little"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := ReadEndian(t.Context(), reader, EndianRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := DecodeEndian(bad, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = ReadEndian(ctx, reader, EndianRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = ReadEndian(t.Context(), reader, EndianRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadEndian(t.Context(), reader, EndianRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := EndianRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := EndianJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"Little"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadEndian(t.Context(), reader, EndianRequest{Options: options})
	if !errors.Is(err, ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := EndianJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := EndianJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := EndianJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := EndianJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetCharacterSetCompleteAPI(t *testing.T) {
	options := CharacterSetOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "database", "CharacterSet", 1)
	cols := []string{"VALUE"}
	values := []driver.Value{"AL32UTF8"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "AL32UTF8"}}}}
	decoded, err := DecodeCharacterSet(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], CharacterSetRow{Value: session.Value{Text: "AL32UTF8"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := ReadCharacterSet(t.Context(), reader, CharacterSetRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := DecodeCharacterSet(bad, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = ReadCharacterSet(ctx, reader, CharacterSetRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = ReadCharacterSet(t.Context(), reader, CharacterSetRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadCharacterSet(t.Context(), reader, CharacterSetRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := CharacterSetRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := CharacterSetJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"AL32UTF8"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadCharacterSet(t.Context(), reader, CharacterSetRequest{Options: options})
	if !errors.Is(err, ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := CharacterSetJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := CharacterSetJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := CharacterSetJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := CharacterSetJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetCPUCountCompleteAPI(t *testing.T) {
	options := CPUCountOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "database", "CPUCount", 1)
	cols := []string{"VALUE"}
	values := []driver.Value{"8"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "8"}}}}
	decoded, err := DecodeCPUCount(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], CPUCountRow{Value: session.Value{Text: "8"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := ReadCPUCount(t.Context(), reader, CPUCountRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := DecodeCPUCount(bad, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = ReadCPUCount(ctx, reader, CPUCountRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = ReadCPUCount(t.Context(), reader, CPUCountRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadCPUCount(t.Context(), reader, CPUCountRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := CPUCountRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := CPUCountJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"8"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadCPUCount(t.Context(), reader, CPUCountRequest{Options: options})
	if !errors.Is(err, ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := CPUCountJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := CPUCountJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := CPUCountJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := CPUCountJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetProductsCompleteAPI(t *testing.T) {
	options := ProductsOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "database", "Products", 1)
	cols := []string{"VALUE"}
	values := []driver.Value{"XDB"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "XDB"}}}}
	decoded, err := DecodeProducts(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], ProductsRow{ComponentID: session.Value{Text: "XDB"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := ReadProducts(t.Context(), reader, ProductsRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := DecodeProducts(bad, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = ReadProducts(ctx, reader, ProductsRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = ReadProducts(t.Context(), reader, ProductsRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadProducts(t.Context(), reader, ProductsRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := ProductsRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := ProductsJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"XDB"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadProducts(t.Context(), reader, ProductsRequest{Options: options})
	if !errors.Is(err, ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := ProductsJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := ProductsJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := ProductsJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := ProductsJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetDatafileSizeCompleteAPI(t *testing.T) {
	options := storage.DatafileSizeOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "storage", "DatafileSize", 1)
	cols := []string{"VALUE"}
	values := []driver.Value{nil}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Null: true}}}}
	decoded, err := storage.DecodeDatafileSize(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], storage.DatafileSizeRow{GiB: session.Value{Null: true}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := storage.ReadDatafileSize(t.Context(), reader, storage.DatafileSizeRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := storage.DecodeDatafileSize(bad, options)
	if !errors.Is(err, storage.ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = storage.ReadDatafileSize(ctx, reader, storage.DatafileSizeRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = storage.ReadDatafileSize(t.Context(), reader, storage.DatafileSizeRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = storage.ReadDatafileSize(t.Context(), reader, storage.DatafileSizeRequest{Options: options, Reference: ref})
	if !errors.Is(err, storage.ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := storage.DatafileSizeRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := storage.DatafileSizeJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance storage.Provenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{nil}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = storage.ReadDatafileSize(t.Context(), reader, storage.DatafileSizeRequest{Options: options})
	if !errors.Is(err, storage.ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := storage.DatafileSizeJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, storage.ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := storage.DatafileSizeJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := storage.DatafileSizeJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := storage.DatafileSizeJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetStorageCompleteAPI(t *testing.T) {
	options := storage.FileNamesOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "storage", "FileNames", 1)
	cols := []string{"FILE_NAME", "FILE_KIND"}
	values := []driver.Value{"+DATA/db/file", "DATAFILE"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "+DATA/db/file"}, {Text: "DATAFILE"}}}}
	decoded, err := storage.DecodeFileNames(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], storage.FileNamesRow{FileName: session.Value{Text: "+DATA/db/file"}, Kind: session.Value{Text: "DATAFILE"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := storage.ReadFileNames(t.Context(), reader, storage.FileNamesRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := storage.DecodeFileNames(bad, options)
	if !errors.Is(err, storage.ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = storage.ReadFileNames(ctx, reader, storage.FileNamesRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = storage.ReadFileNames(t.Context(), reader, storage.FileNamesRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = storage.ReadFileNames(t.Context(), reader, storage.FileNamesRequest{Options: options, Reference: ref})
	if !errors.Is(err, storage.ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := storage.FileNamesRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := storage.FileNamesJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance storage.Provenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"+DATA/db/file", "DATAFILE"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = storage.ReadFileNames(t.Context(), reader, storage.FileNamesRequest{Options: options})
	if !errors.Is(err, storage.ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := storage.FileNamesJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, storage.ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := storage.FileNamesJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := storage.FileNamesJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := storage.FileNamesJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetEncryptionCountsCompleteAPI(t *testing.T) {
	options := EncryptionCountsOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "database", "EncryptionCounts", 1)
	cols := []string{"ENCRYPTED_TABLESPACES", "ENCRYPTED_COLUMNS"}
	values := []driver.Value{"2", "3"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "2"}, {Text: "3"}}}}
	decoded, err := DecodeEncryptionCounts(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], EncryptionCountsRow{Tablespaces: session.Value{Text: "2"}, Columns: session.Value{Text: "3"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := ReadEncryptionCounts(t.Context(), reader, EncryptionCountsRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := DecodeEncryptionCounts(bad, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = ReadEncryptionCounts(ctx, reader, EncryptionCountsRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = ReadEncryptionCounts(t.Context(), reader, EncryptionCountsRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadEncryptionCounts(t.Context(), reader, EncryptionCountsRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := EncryptionCountsRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := EncryptionCountsJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"2", "3"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadEncryptionCounts(t.Context(), reader, EncryptionCountsRequest{Options: options})
	if !errors.Is(err, ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := EncryptionCountsJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := EncryptionCountsJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := EncryptionCountsJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := EncryptionCountsJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetSGAAllocatedCompleteAPI(t *testing.T) {
	options := memory.SGAAllocatedOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "memory", "SGAAllocated", 1)
	cols := []string{"VALUE"}
	values := []driver.Value{"3.125"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "3.125"}}}}
	decoded, err := memory.DecodeSGAAllocated(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], memory.SGAAllocatedRow{GiB: session.Value{Text: "3.125"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := memory.ReadSGAAllocated(t.Context(), reader, memory.SGAAllocatedRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := memory.DecodeSGAAllocated(bad, options)
	if !errors.Is(err, memory.ErrInvalidObservedEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = memory.ReadSGAAllocated(ctx, reader, memory.SGAAllocatedRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = memory.ReadSGAAllocated(t.Context(), reader, memory.SGAAllocatedRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = memory.ReadSGAAllocated(t.Context(), reader, memory.SGAAllocatedRequest{Options: options, Reference: ref})
	if !errors.Is(err, memory.ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := memory.SGAAllocatedRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := memory.SGAAllocatedJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance memory.DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"3.125"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = memory.ReadSGAAllocated(t.Context(), reader, memory.SGAAllocatedRequest{Options: options})
	if !errors.Is(err, memory.ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := memory.SGAAllocatedJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, memory.ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := memory.SGAAllocatedJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := memory.SGAAllocatedJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := memory.SGAAllocatedJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetPGAAllocatedCompleteAPI(t *testing.T) {
	options := memory.PGAAllocatedOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "memory", "PGAAllocated", 1)
	cols := []string{"VALUE"}
	values := []driver.Value{nil}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Null: true}}}}
	decoded, err := memory.DecodePGAAllocated(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], memory.PGAAllocatedRow{GiB: session.Value{Null: true}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := memory.ReadPGAAllocated(t.Context(), reader, memory.PGAAllocatedRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := memory.DecodePGAAllocated(bad, options)
	if !errors.Is(err, memory.ErrInvalidObservedEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = memory.ReadPGAAllocated(ctx, reader, memory.PGAAllocatedRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = memory.ReadPGAAllocated(t.Context(), reader, memory.PGAAllocatedRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = memory.ReadPGAAllocated(t.Context(), reader, memory.PGAAllocatedRequest{Options: options, Reference: ref})
	if !errors.Is(err, memory.ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := memory.PGAAllocatedRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := memory.PGAAllocatedJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance memory.DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{nil}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = memory.ReadPGAAllocated(t.Context(), reader, memory.PGAAllocatedRequest{Options: options})
	if !errors.Is(err, memory.ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := memory.PGAAllocatedJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, memory.ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := memory.PGAAllocatedJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := memory.PGAAllocatedJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := memory.PGAAllocatedJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetPDBCountCompleteAPI(t *testing.T) {
	options := PDBCountOptions{OracleMajor: 19, Root: true}
	ref, _ := reference.NewReference("unit", "database", "PDBCount", 1)
	cols := []string{"VALUE"}
	values := []driver.Value{"5"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "5"}}}}
	decoded, err := DecodePDBCount(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], PDBCountRow{Count: session.Value{Text: "5"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := ReadPDBCount(t.Context(), reader, PDBCountRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := DecodePDBCount(bad, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = ReadPDBCount(ctx, reader, PDBCountRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = ReadPDBCount(t.Context(), reader, PDBCountRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadPDBCount(t.Context(), reader, PDBCountRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := PDBCountRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := PDBCountJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"5"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadPDBCount(t.Context(), reader, PDBCountRequest{Options: options})
	if !errors.Is(err, ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := PDBCountJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := PDBCountJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := PDBCountJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := PDBCountJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetSessionParametersCompleteAPI(t *testing.T) {
	options := SessionParametersOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "database", "SessionParameters", 1)
	cols := []string{"NAME", "VALUE"}
	values := []driver.Value{"nls_date_format", "YYYY-MM-DD"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "nls_date_format"}, {Text: "YYYY-MM-DD"}}}}
	decoded, err := DecodeSessionParameters(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], SessionParametersRow{Name: session.Value{Text: "nls_date_format"}, Value: session.Value{Text: "YYYY-MM-DD"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := ReadSessionParameters(t.Context(), reader, SessionParametersRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := DecodeSessionParameters(bad, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = ReadSessionParameters(ctx, reader, SessionParametersRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = ReadSessionParameters(t.Context(), reader, SessionParametersRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadSessionParameters(t.Context(), reader, SessionParametersRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := SessionParametersRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := SessionParametersJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"nls_date_format", "YYYY-MM-DD"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadSessionParameters(t.Context(), reader, SessionParametersRequest{Options: options})
	if !errors.Is(err, ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := SessionParametersJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := SessionParametersJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := SessionParametersJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := SessionParametersJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetSessionParametersWithDefaultsCompleteAPI(t *testing.T) {
	options := SessionParametersWithDefaultsOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "database", "SessionParametersWithDefaults", 1)
	cols := []string{"NAME", "VALUE", "ISDEFAULT"}
	values := []driver.Value{"optimizer_mode", nil, "UNKNOWN"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "optimizer_mode"}, {Null: true}, {Text: "UNKNOWN"}}}}
	decoded, err := DecodeSessionParametersWithDefaults(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], SessionParametersWithDefaultsRow{Name: session.Value{Text: "optimizer_mode"}, Value: session.Value{Null: true}, IsDefault: session.Value{Text: "UNKNOWN"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := ReadSessionParametersWithDefaults(t.Context(), reader, SessionParametersWithDefaultsRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := DecodeSessionParametersWithDefaults(bad, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = ReadSessionParametersWithDefaults(ctx, reader, SessionParametersWithDefaultsRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = ReadSessionParametersWithDefaults(t.Context(), reader, SessionParametersWithDefaultsRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadSessionParametersWithDefaults(t.Context(), reader, SessionParametersWithDefaultsRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := SessionParametersWithDefaultsRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := SessionParametersWithDefaultsJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"optimizer_mode", nil, "UNKNOWN"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadSessionParametersWithDefaults(t.Context(), reader, SessionParametersWithDefaultsRequest{Options: options})
	if !errors.Is(err, ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := SessionParametersWithDefaultsJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := SessionParametersWithDefaultsJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := SessionParametersWithDefaultsJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := SessionParametersWithDefaultsJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}

func TestDatasetNLSInstanceCompleteAPI(t *testing.T) {
	options := NLSInstanceOptions{OracleMajor: 19}
	ref, _ := reference.NewReference("unit", "database", "NLSInstance", 1)
	cols := []string{"NAME", "VALUE"}
	values := []driver.Value{"NLS_LANGUAGE", "AMERICAN"}
	input := session.Result{Columns: cols, Rows: [][]session.Value{{{Text: "NLS_LANGUAGE"}, {Text: "AMERICAN"}}}}
	decoded, err := DecodeNLSInstance(input, options)
	if err != nil || len(decoded.Rows) != 1 || decoded.Provenance.Complete || !reflect.DeepEqual(decoded.Rows[0], NLSInstanceRow{Name: session.Value{Text: "NLS_LANGUAGE"}, Value: session.Value{Text: "AMERICAN"}}) {
		t.Fatal(decoded, err)
	}
	calls := 0
	reader := datasetTestReader(func(c context.Context, s session.Statement) (session.Result, error) {
		calls++
		if s.Reference != ref {
			t.Fatal(s.Reference)
		}
		return input, nil
	})
	facts, err := ReadNLSInstance(t.Context(), reader, NLSInstanceRequest{Options: options, Reference: ref})
	if err != nil || !facts.Provenance.Complete || calls != 1 || !reflect.DeepEqual(facts.Rows, decoded.Rows) {
		t.Fatal(facts, err, calls)
	}
	bad := input
	bad.Rows = [][]session.Value{input.Rows[0], make([]session.Value, len(cols)+1)}
	got, err := DecodeNLSInstance(bad, options)
	if !errors.Is(err, ErrInvalidEvidence) || got.Rows != nil {
		t.Fatal(got, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	reader = func(context.Context, session.Statement) (session.Result, error) { cancel(); return input, nil }
	got, err = ReadNLSInstance(ctx, reader, NLSInstanceRequest{Options: options, Reference: ref})
	if !errors.Is(err, context.Canceled) || got.Rows != nil {
		t.Fatal(got, err)
	}
	cause := errors.New("private driver detail")
	reader = func(context.Context, session.Statement) (session.Result, error) { return input, cause }
	got, err = ReadNLSInstance(t.Context(), reader, NLSInstanceRequest{Options: options, Reference: ref})
	if !errors.Is(err, cause) || got.Rows != nil {
		t.Fatal(got, err)
	}
	options.OracleMajor = 10
	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadNLSInstance(t.Context(), reader, NLSInstanceRequest{Options: options, Reference: ref})
	if !errors.Is(err, ErrUnsupportedVersion) || calls != 0 {
		t.Fatal(err, calls)
	}
	options.OracleMajor = 19
	db, state := testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	spy := &datasetSpy{db: db}
	cursor, err := NLSInstanceRows(t.Context(), spy, options)
	if err != nil || cursor != spy.last || state.Closed() != 0 || !cursor.Next() {
		t.Fatal(cursor, err)
	}
	if err = cursor.Close(); err != nil || state.Closed() != 1 {
		t.Fatal(err, state.Closed())
	}
	db, state = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	payload, err := NLSInstanceJSON(t.Context(), db, options, rowset.Limits{})
	if err != nil || state.Closed() != 1 {
		t.Fatal(string(payload), err)
	}
	var document struct {
		Provenance DatasetProvenance `json:"provenance"`
		Data       struct {
			Columns []rowset.Column `json:"columns"`
			Rows    [][]any         `json:"rows"`
		} `json:"data"`
	}
	if err = json.Unmarshal(payload, &document); err != nil || !document.Provenance.Complete || !reflect.DeepEqual(document.Data.Rows, [][]any{{"NLS_LANGUAGE", "AMERICAN"}}) {
		t.Fatal(string(payload), document, err)
	}

	calls = 0
	reader = func(context.Context, session.Statement) (session.Result, error) { calls++; return input, nil }
	_, err = ReadNLSInstance(t.Context(), reader, NLSInstanceRequest{Options: options})
	if !errors.Is(err, ErrInvalidRequest) || calls != 0 {
		t.Fatal("invalid reference executed SQL", err, calls)
	}
	for _, major := range []int{9, 11, 18, 26} {
		options.OracleMajor = major
		db, state = testsql.New(t)
		b, err := NLSInstanceJSON(t.Context(), db, options, rowset.Limits{})
		if !errors.Is(err, ErrUnsupportedVersion) || b != nil || len(state.Calls()) != 0 {
			t.Fatal("unsupported JSON issued SQL", major, err)
		}
	}
	options.OracleMajor = 19
	exact := len(payload)
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	same, err := NLSInstanceJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact})
	if err != nil || !reflect.DeepEqual(same, payload) {
		t.Fatal("exact final envelope budget", string(same), err)
	}
	db, _ = testsql.New(t, testsql.Step{Columns: cols, Values: [][]driver.Value{values}})
	short, err := NLSInstanceJSON(t.Context(), db, options, rowset.Limits{MaxBytes: exact - 1})
	if !errors.Is(err, rowset.ErrCapacity) || short != nil {
		t.Fatal("final envelope overflow", string(short), err)
	}
	for _, failure := range []struct {
		name   string
		step   testsql.Step
		limits rowset.Limits
		want   error
	}{{"terminal", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, NextErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"close", testsql.Step{Columns: cols, Values: [][]driver.Value{values}, CloseErr: context.DeadlineExceeded}, rowset.Limits{}, context.DeadlineExceeded}, {"rows", testsql.Step{Columns: cols, Values: [][]driver.Value{values, values}}, rowset.Limits{MaxRows: 1}, rowset.ErrCapacity}, {"bytes", testsql.Step{Columns: cols, Values: [][]driver.Value{values}}, rowset.Limits{MaxBytes: 8}, rowset.ErrCapacity}} {
		t.Run(failure.name, func(t *testing.T) {
			db, _ := testsql.New(t, failure.step)
			b, err := NLSInstanceJSON(t.Context(), db, options, failure.limits)
			if !errors.Is(err, failure.want) || b != nil {
				t.Fatal(string(b), err)
			}
		})
	}
}
