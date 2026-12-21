package identity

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
			o := SnapshotOptions{OracleMajor: c.major}
			want := c.family >= 1001 && c.ok
			sql, args, err := SnapshotStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("Snapshot %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := SnapshotStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("Snapshot statement drift: %s", c.version)
				}
			}
		}
		{
			o := ContainerSourceOptions{OracleMajor: c.major}
			want := c.family >= 1201 && c.ok
			sql, args, err := ContainerSourceStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("ContainerSource %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := ContainerSourceStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("ContainerSource statement drift: %s", c.version)
				}
			}
		}
		{
			o := FullVersionSourceOptions{OracleMajor: c.major}
			want := c.family >= 1800 && c.ok
			sql, args, err := FullVersionSourceStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("FullVersionSource %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := FullVersionSourceStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("FullVersionSource statement drift: %s", c.version)
				}
			}
		}
		{
			o := PDBOpenModeOptions{OracleMajor: c.major}
			want := c.family >= 1201 && c.ok
			sql, args, err := PDBOpenModeStatementForRelease(o, c.version)
			if want != (err == nil) || (!want && (sql != "" || args != nil)) || want && sql == "" {
				t.Fatalf("PDBOpenMode %s: %v", c.version, err)
			}
			if want {
				base := o
				base.OracleMajor = 19
				text, b, err := PDBOpenModeStatement(base)
				if err != nil || text != sql || !reflect.DeepEqual(args, b) {
					t.Fatalf("PDBOpenMode statement drift: %s", c.version)
				}
			}
		}
	}
}
