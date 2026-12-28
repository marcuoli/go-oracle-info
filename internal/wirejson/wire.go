// Package wirejson keeps the published representation of computed facts.
// Native cursor datasets remain owned by the Session rowset package.
package wirejson

import (
	"context"
	jsonv1 "encoding/json"
	"encoding/json/jsontext"
	"encoding/json/v2"
	"errors"

	"github.com/marcuoli/go-oracle-session/rowset"
)

// Marshal preserves zero omission, null collections, map order and
// escaped report strings. Invalid UTF-8 and duplicate names fail closed.
func Marshal(value any) (jsontext.Value, error) {
	data, err := json.Marshal(value, json.Deterministic(true),
		json.FormatNilMapAsNull(true), json.FormatNilSliceAsNull(true),
		jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true),
		jsonv1.OmitEmptyWithLegacySemantics(true))
	if err != nil {
		return nil, err
	}
	return data, nil
}

// Bounded encodes an already validated computed result. The caller enforces
// its domain's row budget and supplies resolved limits. A cancellation during
// encoding must not publish bytes or hide a simultaneous capacity error.
func Bounded(ctx context.Context, value any, limits rowset.Limits) (jsontext.Value, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	data, err := Marshal(value)
	if len(data) > limits.MaxBytes {
		err = rowset.ErrCapacity
	}
	if cancelled := ctx.Err(); cancelled != nil {
		err = errors.Join(err, cancelled)
	}
	if err != nil {
		return nil, err
	}
	return data, nil
}
