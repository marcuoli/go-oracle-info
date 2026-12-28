package main

import (
	"github.com/marcuoli/go-oracle-session/session"
	"testing"
)

func TestCapturedDuration(t *testing.T) {
	for _, n := range []string{"0", "123"} {
		var result session.Result
		if err := decodeResult([]byte(`{"Columns":[],"Rows":[],"Duration":`+n+`}`), &result); err != nil || result.Duration.Nanoseconds() != map[string]int64{"0": 0, "123": 123}[n] {
			t.Fatal(n, err, result.Duration)
		}
	}
	for _, raw := range []string{`{"Extra":1}`, `{"Duration":0,"Duration":1}`, `{}{}`} {
		if decodeResult([]byte(raw), new(session.Result)) == nil {
			t.Fatal(raw)
		}
	}
}
