package objects

import (
	"reflect"
	"testing"
)

func TestObservedReleaseSelection(t *testing.T) {
	for _, c := range []struct {
		version       string
		major, family int
		ok            bool
	}{
		{"9.2", 9, 902, true}, {"10.1", 10, 1001, true}, {"10.2", 10, 1002, true}, {"11.1", 11, 1101, true}, {"11.2", 11, 1102, true}, {"12.1.0.1", 12, 1201, true}, {"12.1.0.2", 12, 1201, true}, {"12.2", 12, 1202, true}, {"18.1", 18, 1801, true}, {"19.3", 19, 1903, true}, {"21.3", 21, 2103, true}, {"23.4", 23, 2304, true}, {"23.26.4.1.0", 23, 2326, true}, {"26.0", 26, 2600, false}, {"12.3", 12, 1203, false}, {"19.3", 23, 1903, false}, {"19c", 19, 1900, false},
	} {
		{
			o := SchemaOptions{OracleMajor: c.major, Owner: "App"}
			want := c.family >= 902 && c.ok
			sql, args, err := SchemaStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("Schema %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := SchemaStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("Schema statement drift: %s", c.version)
				}
			}
		}
		{
			o := ObjectTotalsOptions{OracleMajor: c.major, Owner: "App"}
			want := c.family >= 902 && c.ok
			sql, args, err := ObjectTotalsStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("ObjectTotals %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := ObjectTotalsStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("ObjectTotals statement drift: %s", c.version)
				}
			}
		}
		{
			o := ObjectInventoryOptions{OracleMajor: c.major, Owners: []string{"App"}}
			want := c.family >= 902 && c.ok
			sql, args, err := ObjectInventoryStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("ObjectInventory %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := ObjectInventoryStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("ObjectInventory statement drift: %s", c.version)
				}
			}
		}
		{
			o := InvalidObjectsOptions{OracleMajor: c.major, Owners: []string{"App"}}
			want := c.family >= 902 && c.ok
			sql, args, err := InvalidObjectsStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("InvalidObjects %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := InvalidObjectsStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("InvalidObjects statement drift: %s", c.version)
				}
			}
		}
		{
			o := TableOptions{OracleMajor: c.major, Owner: "App", Table: "Orders"}
			want := c.family >= 902 && c.ok
			sql, args, err := TableStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("Table %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := TableStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("Table statement drift: %s", c.version)
				}
			}
		}
		{
			o := TablesOptions{OracleMajor: c.major, Owner: "App"}
			want := c.family >= 902 && c.ok
			sql, args, err := TablesStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("Tables %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := TablesStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("Tables statement drift: %s", c.version)
				}
			}
		}
		{
			o := TablesStatisticsOptions{OracleMajor: c.major, Owner: "App"}
			want := c.family >= 902 && c.ok
			sql, args, err := TablesStatisticsStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("TablesStatistics %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := TablesStatisticsStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("TablesStatistics statement drift: %s", c.version)
				}
			}
		}
		{
			o := TableStatisticsOptions{OracleMajor: c.major, Owner: "App", Table: "Orders"}
			want := c.family >= 902 && c.ok
			sql, args, err := TableStatisticsStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("TableStatistics %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := TableStatisticsStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("TableStatistics statement drift: %s", c.version)
				}
			}
		}
	}
}
