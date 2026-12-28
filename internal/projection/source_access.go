package projection

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"

	"github.com/marcuoli/go-oracle-session/session"
	"github.com/marcuoli/go-sqltemplate/reference"
)

// ErrSourceInaccessible marks a query that Oracle rejected for insufficient privilege.
var ErrSourceInaccessible = errors.New("Oracle fact source is inaccessible")

// ErrSourceUnavailable marks a query that Oracle could not resolve or admit
// in the observed database state. An unresolvable view does not prove missing grants.
var ErrSourceUnavailable = errors.New("Oracle fact source is unavailable")

// ClassifySourceError recognizes a single Oracle source diagnostic. A multi-cause
// failure may also carry cancellation, cursor-close or transport evidence.
func ClassifySourceError(err error) error {
	if class := SourceAccessClass(err); class != nil {
		return errors.Join(class, err)
	}
	return err
}

// SourceAccessClass identifies one source access diagnostic without losing the
// distinction between a refused source and a mixed or unclassified error.
func SourceAccessClass(err error) error {
	current := err
	var reported error
	for depth := 0; current != nil && depth < 64; depth++ {
		if owned, ok := current.(*session.Error); ok && owned != nil && reported == nil {
			reported = sourceErrorClass(owned.Code)
		}
		switch wrapped := current.(type) {
		case interface{ Unwrap() []error }:
			causes := wrapped.Unwrap()
			if len(causes) != 1 {
				return nil
			}
			current = causes[0]
			continue
		case interface{ Unwrap() error }:
			if cause := wrapped.Unwrap(); cause != nil {
				current = cause
				continue
			}
		}
		if reported == nil {
			reported = sourceErrorClass(current.Error())
		}
		return reported
	}
	return nil
}

func sourceErrorClass(message string) error {
	code := strings.TrimSpace(message)
	if end := strings.IndexAny(code, ": \t\r\n"); end >= 0 {
		code = code[:end]
	}
	switch code {
	case "ORA-01031", "ORA-1031":
		return ErrSourceInaccessible
	case "ORA-00942", "ORA-942", "ORA-01109", "ORA-1109", "ORA-01219", "ORA-1219", "ORA-01507", "ORA-1507":
		return ErrSourceUnavailable
	}
	return nil
}

// DistinctReferences requires one independently identifiable statement per attempt.
func DistinctReferences(refs ...reference.Reference) bool {
	for i, r := range refs {
		if r.Validate() != nil {
			return false
		}
		for _, earlier := range refs[:i] {
			if r == earlier {
				return false
			}
		}
	}
	return true
}

// OnlyDiagnostic permits a narrower projection only for one typed Oracle
// failure. A joined finalization error or driver message is never sufficient.
func OnlyDiagnostic(err error, codes ...string) bool {
	matched := false
	for depth := 0; err != nil && depth < 64; depth++ {
		if typed, ok := err.(*session.Error); ok {
			if typed == nil || matched {
				return false
			}
			for _, code := range codes {
				if typed.Code == code {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		}
		switch e := err.(type) {
		case interface{ Unwrap() []error }:
			causes := e.Unwrap()
			if len(causes) != 1 {
				return false
			}
			err = causes[0]
		case interface{ Unwrap() error }:
			err = e.Unwrap()
			if err == nil {
				return matched
			}
		default:
			return matched && !errors.Is(err, context.Canceled) && !errors.Is(err, context.DeadlineExceeded) && !errors.Is(err, driver.ErrBadConn) && !errors.Is(err, sql.ErrConnDone) && !errors.Is(err, session.ErrUnavailable) && !errors.Is(err, session.ErrCapacity)
		}
	}
	return false
}
