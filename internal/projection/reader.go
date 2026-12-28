package projection

import "reflect"

// ValidReader rejects nil handles, including named function readers. Each
// caller's Reader interface enforces the query contract at compile time.
func ValidReader(reader any) bool {
	if reader == nil {
		return false
	}
	v := reflect.ValueOf(reader)
	switch v.Kind() {
	case reflect.Chan, reflect.Func, reflect.Interface, reflect.Map, reflect.Pointer, reflect.Slice:
		return !v.IsNil()
	}
	return true
}
