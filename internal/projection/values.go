package projection

import (
	"strconv"
	"unicode/utf8"

	"github.com/marcuoli/go-oracle-session/rowset"
	"github.com/marcuoli/go-oracle-session/session"
)

// TypedColumns validates the complete buffered shape and scalar representation.
// Oracle-specific identity, admission and error policy remain with each decoder.
func TypedColumns(result session.Result, schema []rowset.Column) (map[string]int, bool) {
	names := make([]string, len(schema))
	for i, column := range schema {
		names[i] = column.Name
	}
	index, ok := Columns(result, names...)
	if !ok {
		return nil, false
	}
	for _, row := range result.Rows {
		for _, column := range schema {
			if !ValidValue(row[index[column.Name]], column.Kind) {
				return nil, false
			}
		}
	}
	return index, true
}

// ValidValue checks the shared scalar representation for one projected cell.
func ValidValue(value session.Value, kind rowset.Kind) bool {
	if !utf8.ValidString(value.Text) || (value.Null && value.Text != "") {
		return false
	}
	if kind == rowset.Integer && !value.Null {
		_, err := strconv.ParseInt(value.Text, 10, 64)
		return err == nil
	}
	return true
}
