package database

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
			o := ConfigurationOptions{OracleMajor: c.major}
			want := c.family >= 902 && c.ok
			sql, args, err := ConfigurationStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("Configuration %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := ConfigurationStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("Configuration statement drift: %s", c.version)
				}
			}
		}
		{
			o := CPUCountOptions{OracleMajor: c.major}
			want := c.family >= 902 && c.ok
			sql, args, err := CPUCountStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("CPUCount %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := CPUCountStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("CPUCount statement drift: %s", c.version)
				}
			}
		}
		{
			o := CharacterSetOptions{OracleMajor: c.major}
			want := c.family >= 902 && c.ok
			sql, args, err := CharacterSetStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("CharacterSet %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := CharacterSetStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("CharacterSet statement drift: %s", c.version)
				}
			}
		}
		{
			o := ProductsOptions{OracleMajor: c.major}
			want := c.family >= 902 && c.ok
			sql, args, err := ProductsStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("Products %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := ProductsStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("Products statement drift: %s", c.version)
				}
			}
		}
		{
			o := EndianOptions{OracleMajor: c.major}
			want := c.family >= 1001 && c.ok
			sql, args, err := EndianStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("Endian %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := EndianStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("Endian statement drift: %s", c.version)
				}
			}
		}
		{
			o := PDBCountOptions{OracleMajor: c.major, Root: true}
			want := c.family >= 1201 && c.ok
			sql, args, err := PDBCountStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("PDBCount %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := PDBCountStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("PDBCount statement drift: %s", c.version)
				}
			}
		}
	}
}
