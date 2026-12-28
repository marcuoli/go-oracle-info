// Command hidden-context-selectors prints reviewed SQL selection metadata as JSON.
// It opens no database connection and serializes no query results.
package main

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"flag"
	"github.com/marcuoli/go-oracle-info/parameters"
	"os"
)

func main() {
	major := flag.Int("oracle-major", 19, "observed Oracle major version")
	flag.Parse()
	type choice struct {
		Name string `json:"name"`
		SQL  string `json:"sql"`
		Args []any  `json:"args"`
	}
	result := []choice{}
	for _, item := range []struct {
		name   string
		filter parameters.HiddenContextFilter
	}{{"all", parameters.HiddenContextFilter{}}, {"nondefault", parameters.HiddenContextFilter{NonDefaultOnly: true}}, {"exact", parameters.HiddenContextFilter{Names: []string{"compatible"}}}} {
		sql, args, err := parameters.HiddenContextStatement(parameters.HiddenContextOptions{OracleMajor: *major, Filter: item.filter})
		if err != nil {
			os.Stderr.WriteString("hidden context selection failed\n")
			os.Exit(1)
		}
		result = append(result, choice{Name: item.name, SQL: sql, Args: args})
	}
	if json.MarshalEncode(jsontext.NewEncoder(os.Stdout, json.FormatNilSliceAsNull(true), jsontext.EscapeForHTML(true), jsontext.EscapeForJS(true)), result) != nil {
		os.Exit(1)
	}
}
