package wirejson

import (
	"bytes"
	"context"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"
	"testing"

	"github.com/marcuoli/go-oracle-session/rowset"
)

func TestComputedWire(t *testing.T) {
	type sample struct {
		Missing  []int
		Empty    []int
		Mapping  map[string]int
		Optional bool `json:",omitempty"`
		Zero     int  `json:",omitempty"`
		Present  *int `json:",omitzero"`
		Name     string
	}
	n := 0
	got, err := Marshal(sample{Empty: []int{}, Mapping: map[string]int{"z": 1, "a": 2}, Present: &n, Name: "<&>\u2028"})
	const want = `{"Missing":null,"Empty":[],"Mapping":{"a":2,"z":1},"Present":0,"Name":"\u003c\u0026\u003e\u2028"}`
	if err != nil || string(got) != want {
		t.Fatalf("got %s: %v", got, err)
	}
	var out sample
	if err := json.Unmarshal(got, &out); err != nil || out.Missing != nil || out.Empty == nil || out.Present == nil || *out.Present != 0 {
		t.Fatal(err, out)
	}
	for _, invalid := range []any{string([]byte{255}), jsontext.Value(`{"n":1,"n":2}`)} {
		if b, err := Marshal(invalid); err == nil || b != nil {
			t.Fatal("invalid evidence escaped")
		}
	}
	for _, raw := range [][]byte{[]byte(`{"name":"x"}`), []byte(`{"Name":"x","Name":"x"}`), bytes.ReplaceAll([]byte(`{"Name":"x"}`), []byte("x"), []byte{255})} {
		if json.Unmarshal(raw, &out, json.RejectUnknownMembers(true)) == nil {
			t.Fatal("accepted invalid input")
		}
	}
}

type cancelOnMarshal struct{ cancel context.CancelFunc }

func (v cancelOnMarshal) MarshalJSON() ([]byte, error) { v.cancel(); return []byte("true"), nil }
func TestBoundedIsAtomic(t *testing.T) {
	lim := rowset.Limits{MaxBytes: 4}
	if data, err := Bounded(t.Context(), true, lim); err != nil || string(data) != "true" {
		t.Fatal(data, err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	lim.MaxBytes--
	if data, err := Bounded(ctx, cancelOnMarshal{cancel}, lim); data != nil || !errors.Is(err, context.Canceled) || !errors.Is(err, rowset.ErrCapacity) {
		t.Fatal(data, err)
	}
}
