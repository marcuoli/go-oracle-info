package performance

import "reflect"

// GlobalBindCaptureAllowsLocal reports whether a failed GV$SQL_BIND_CAPTURE
// observation permits a separate, explicitly partial V$SQL_BIND_CAPTURE read.
// oracleCode must extract a typed driver number from a leaf, never parse text.
// The caller must first exclude terminal sessions, timeouts and cancellation.
// No bind values, session changes or global coverage are implied.
func GlobalBindCaptureAllowsLocal(err error, oracleCode func(error) (int, bool)) bool {
	if oracleCode == nil {
		return false
	}
	// Bound malformed cycles and unusually large error graphs. A capability
	// failure must account for every branch, including any cursor close failure.
	remaining := 64
	var eligible func(error) bool
	eligible = func(e error) bool {
		if e == nil || remaining == 0 {
			return false
		}
		// A typed nil error may panic when its Unwrap method runs.
		if v := reflect.ValueOf(e); v.Kind() == reflect.Pointer && v.IsNil() {
			return false
		}
		remaining--
		switch x := e.(type) {
		case interface{ Unwrap() []error }:
			causes := x.Unwrap()
			if len(causes) == 0 || len(causes) > remaining {
				return false
			}
			for _, cause := range causes {
				if !eligible(cause) {
					return false
				}
			}
			return true
		case interface{ Unwrap() error }:
			return eligible(x.Unwrap())
		}
		code, ok := oracleCode(e)
		return ok && (code == 904 || code == 942 || code == 1031 || code == 12801)
	}
	return eligible(err)
}
