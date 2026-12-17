package releases

import (
	"errors"
	"slices"
	"strconv"
	"testing"
)

func TestBundledPatchPackageSelection(t *testing.T) {
	catalog, err := Load(Database)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, line                                              string
		family                                                  PatchFamily
		platform, train, version, source, recorded, releaseDate string
		number, platformID                                      int
	}{
		{"19c Linux DB RU", "19", DatabaseRU, LinuxX8664, "19.33", "19.33.0.0.261020", "KB111276", "KB111276", "2026-10-20", 39915792, 13},
		{"19c Linux GI RU", "19", GridInfrastructureRU, LinuxX8664, "19.33", "19.33.0.0.261020", "KB111276", "KB111276", "2026-10-20", 39922757, 13},
		{"19c Windows DB bundle", "19", WindowsDatabaseBundle, WindowsX64, "19.33", "19.33.0.0.261020", "39898799", "", "", 39898799, 0},
		{"19c Windows Data Pump", "19", DataPumpBundle, WindowsX64, "19.33", "19.33.0", "KB107134", "KB107134", "2026-10-20", 40160961, 12},
		{"19c Linux Data Pump", "19", DataPumpBundle, LinuxX8664, "19.33", "19.33.0", "KB107134", "KB107134", "2026-10-20", 40057600, 13},
		{"18c DB combo", "18", DatabaseCombo, LinuxX8664, "18.17", "18.17.0.0.220118", "KB910370", "KB910370", "2022-01-18", 33567275, 13},
		{"18c GI combo", "18", GridInfrastructureCombo, LinuxX8664, "18.17", "18.17.0.0.220118", "KB910370", "KB910370", "2022-01-18", 33567276, 13},
		{"19c DB MRP", "19", DatabaseMRP, LinuxX8664, "19.33", "19.33.0.0.261215", "40384939", "", "2026-12-03", 40384939, 0},
		{"19c GI MRP", "19", GridInfrastructureMRP, LinuxX8664, "19.33", "19.33.0.0.261215", "40384948", "", "2026-12-03", 40384948, 0},
		{"19c OJVM", "19", OJVM, LinuxX8664, "19.33", "19.33.0.0.261020", "KB111276", "KB111276", "2026-10-20", 39803650, 13},
		{"19c JDK", "19", JDK, LinuxX8664, "19.33", "19.33.0.0.261030", "KB111276", "KB111276", "2026-10-30", 40192005, 13},
		{"21c JDK", "21", JDK, LinuxX8664, "21.24", "21.24.0.0.261030", "KB117472", "KB117472", "2026-10-30", 40192133, 13},
		{"23ai Data Pump", "23", DataPumpBundle, LinuxX8664, "23.9", "23.9", "KB160561", "KB160561", "2025-07-15", 38171540, 13},
		{"26ai DB RU", "26", DatabaseRU, LinuxX8664, "23.26.4", "23.26.4.0.0", "KB153394", "KB153394", "2026-10-20", 40007731, 13},
		{"26ai GI RU", "26", GridInfrastructureRU, LinuxX8664, "23.26.4", "23.26.4.0.0", "KB153394", "KB153394", "2026-10-20", 40002013, 13},
		{"26ai Data Pump", "26", DataPumpBundle, LinuxX8664, "23.26.4", "23.26.4", "KB160561", "KB160561", "2026-10-20", 40089368, 13},
	} {
		t.Run(tc.name, func(t *testing.T) {
			filter := PatchPackageFilter{Line: tc.line, Family: tc.family, Platform: tc.platform}
			latest, err := catalog.LatestPatchPackage(filter)
			if err != nil {
				t.Fatal(err)
			}
			a := latest.Artifact
			platformIDMatches := a.PlatformID == nil && tc.platformID == 0 ||
				a.PlatformID != nil && *a.PlatformID == tc.platformID
			if latest.Filter != filter || latest.Train != tc.train || latest.Version != tc.version || latest.AsOf != catalog.AsOf ||
				a.Number != tc.number || a.MOSPlatform != tc.platform || !platformIDMatches ||
				a.ReleaseDate != tc.releaseDate || a.RecordedSourceID != tc.recorded {
				t.Fatalf("unexpected package: %+v", latest)
			}
			sources := []string{tc.source}
			if tc.recorded != "" {
				sources = append(sources, "local-patch-export")
			}
			if tc.family == WindowsDatabaseBundle {
				sources = append(sources, "KB929633", "CPU359")
			}
			for _, id := range sources {
				if !slices.ContainsFunc(latest.Sources, func(source Source) bool { return source.ID == id && source.SHA256 != "" }) {
					t.Fatalf("missing verified source reference %s: %+v", id, latest.Sources)
				}
			}
			for _, version := range []string{latest.Train, latest.Version} {
				exact, err := catalog.ExactPatchPackage(filter, version)
				if err != nil || exact.Artifact.Number != tc.number || exact.Version != tc.version {
					t.Fatalf("exact %q = %+v, %v", version, exact, err)
				}
			}
		})
	}
}

func TestExactPatchPackageDoesNotWidenOrSubstitute(t *testing.T) {
	catalog, err := Load(Database)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		line, platform, version string
		family                  PatchFamily
		want                    error
	}{
		{"19", WindowsX64, "19.34", WindowsDatabaseBundle, ErrPatchPackageUnavailable},
		{"19", WindowsX64, "19.33", DatabaseRU, ErrPatchPackageUnavailable},
		{"19", LinuxX8664, "19.32", WindowsDatabaseBundle, ErrPatchPackageUnavailable},
		{"19", WindowsX64, "19.20", DatabaseMRP, ErrPatchPackageUnavailable},
		{"19", LinuxX8664, "19.33.0.0.261020", JDK, ErrPatchPackageUnavailable},
		{"23", WindowsX64, "23.9", DataPumpBundle, ErrPatchPackageUnavailable},
		{"26", LinuxX8664, "23.26.2", DataPumpBundle, ErrPatchPackageUnavailable},
		{"23", LinuxX8664, "23.26.4", DatabaseRU, ErrInvalidPatchPackageQuery},
		{"19", "226P", "19.33", DatabaseRU, ErrInvalidPatchPackageQuery},
		{"19", "Platform Independent", "19.33", DataPumpBundle, ErrInvalidPatchPackageQuery},
		{"19", "Linux x86 64-bit", "19.33", DatabaseRU, ErrInvalidPatchPackageQuery},
		{"19", LinuxX8664, "19.33", "BP", ErrInvalidPatchPackageQuery},
	} {
		filter := PatchPackageFilter{Line: tc.line, Platform: tc.platform, Family: tc.family}
		if result, err := catalog.ExactPatchPackage(filter, tc.version); !errors.Is(err, tc.want) || result.Artifact.Number != 0 {
			t.Errorf("exact %v %q = %+v, %v; want %v", filter, tc.version, result, err, tc.want)
		}
	}
	olderWindows, err := catalog.ExactPatchPackage(PatchPackageFilter{Line: "19", Platform: WindowsX64, Family: WindowsDatabaseBundle}, "19.32")
	if err != nil || olderWindows.Artifact.Number != 39418910 || olderWindows.Artifact.ReleaseDate != "2026-07-21" {
		t.Fatalf("older exact Windows bundle = %+v, %v", olderWindows, err)
	}
	filter := PatchPackageFilter{Line: "19", Platform: LinuxX8664, Family: JDK}
	exact, err := catalog.ExactPatchPackage(filter, "19.32.0.0.260721")
	if err != nil || exact.Artifact.Number != 39329591 {
		t.Fatalf("older exact JDK in 19.32 = %+v, %v", exact, err)
	}
	exact, err = catalog.ExactPatchPackage(filter, "19.32")
	if err != nil || exact.Artifact.Number != 39791916 || exact.Version != "19.32.0.0.260818" {
		t.Fatalf("highest JDK in 19.32 = %+v, %v", exact, err)
	}
}

func TestCPU465PatchPackages(t *testing.T) {
	catalog, err := Load(Database)
	if err != nil {
		t.Fatal(err)
	}
	unix := []string{"IBM AIX on POWER Systems (64-bit)", "IBM: Linux on System z", "Linux ARM 64-bit", "Oracle Solaris on SPARC (64-bit)", "Oracle Solaris on x86-64 (64-bit)"}
	linux, windows := []string{LinuxX8664}, []string{WindowsX64}
	for _, tc := range []struct {
		version   string
		family    PatchFamily
		platforms []string
		number    int
		day       string
		target    string
	}{
		{"23.26.4.0.0", DatabaseMRP, linux, 40384919, "03", "23.26.4.0.0 DBRU"},
		{"23.26.4.0.0", GridInfrastructureMRP, linux, 40384925, "03", "23.26.4.0.0 DBRU"},
		{"23.26.3.0.0", DatabaseMRP, linux, 40384914, "04", "23.26.3.0.0 DBRU"},
		{"23.26.3.0.0", GridInfrastructureMRP, linux, 40384916, "04", "23.26.3.0.0 DBRU"},
		{"21.24.0.0.261215", DatabaseCSPU, linux, 40375086, "10", "21.24.0.0.0 DBRU"},
		{"21.24.0.0.261215", DatabaseCSPU, windows, 40375086, "09", "21.24.0.0.261020 WINDBBP"},
		{"21.24.0.0.261215", GridInfrastructureCSPU, linux, 40375102, "10", "21.24.0.0.0 DBRU"},
		{"21.23.0.0.261215", DatabaseCSPU, linux, 40375112, "10", "21.23.0.0.0 DBRU"},
		{"21.23.0.0.261215", GridInfrastructureCSPU, linux, 40375124, "10", "21.23.0.0.0 DBRU"},
		{"19.33.0.0.261215", DatabaseMRP, linux, 40384939, "03", "19.33.0.0.0 DBRU"},
		{"19.33.0.0.261215", GridInfrastructureMRP, linux, 40384948, "03", "19.33.0.0.0 DBRU"},
		{"19.32.0.0.261215", DatabaseMRP, linux, 40384928, "03", "19.32.0.0.0 DBRU"},
		{"19.32.0.0.261215", GridInfrastructureMRP, linux, 40384931, "03", "19.32.0.0.0 DBRU"},
		{"19.28.0.0.261215", DatabaseMRP, linux, 40384958, "06", "19.28.0.0.0 DBRU"},
		{"19.28.0.0.261215", GridInfrastructureMRP, linux, 40384965, "07", "19.28.0.0.0 DBRU"},
		{"19.33.0.0.261215", DatabaseCSPU, unix, 40375152, "09", "19.33.0.0.0 DBRU"},
		{"19.33.0.0.261215", DatabaseCSPU, windows, 40375152, "10", "19.33.0.0.261020 WINDBBP"},
		{"19.33.0.0.261215", DatabaseCSPUWithOJVM, windows, 40375216, "10", "19.33.0.0.261020 WINDBBP"},
		{"19.33.0.0.261215", GridInfrastructureCSPU, unix, 40375165, "09", "19.33.0.0.0 DBRU"},
		{"19.32.0.0.261215", DatabaseCSPU, unix, 40375186, "09", "19.32.0.0.0 DBRU"},
		{"19.32.0.0.261215", DatabaseCSPU, windows, 40375186, "11", "19.32.0.0.260721 WINDBBP"},
		{"19.32.0.0.261215", DatabaseCSPUWithOJVM, windows, 40375230, "14", "19.32.0.0.260721 WINDBBP"},
		{"19.32.0.0.261215", GridInfrastructureCSPU, unix, 40375203, "09", "19.32.0.0.0 DBRU"},
	} {
		line, err := PatchReleaseLine(tc.version)
		if err != nil {
			t.Fatal(err)
		}
		for _, platform := range tc.platforms {
			filter := PatchPackageFilter{Line: line, Family: tc.family, Platform: platform}
			got, err := catalog.ExactPatchPackage(filter, tc.version)
			a := got.Artifact
			if err != nil || a.Number != tc.number || a.ReleaseDate != "2026-12-"+tc.day || a.Scope != "Oracle Database "+tc.target || a.MOSPlatform != platform || got.Version != tc.version {
				t.Errorf("exact %v %s = %+v, %v", filter, tc.version, got, err)
			}
			if len(got.Sources) != 2 || got.Sources[0].ID != strconv.Itoa(tc.number) || got.Sources[1].ID != "CPU465" || len(got.Sources[0].SHA256) != 64 || len(got.Sources[1].SHA256) != 64 {
				t.Errorf("unexpected sources for %d: %+v", tc.number, got.Sources)
			}
		}
	}
	for _, f := range []PatchPackageFilter{
		{"19", GridInfrastructureCSPU, WindowsX64}, {"19", DatabaseCSPU, LinuxX8664},
		{"21", GridInfrastructureCSPU, WindowsX64}, {"21", DatabaseCSPUWithOJVM, WindowsX64},
		{"26", DatabaseMRP, WindowsX64},
	} {
		if _, err := catalog.LatestPatchPackage(f); !errors.Is(err, ErrPatchPackageUnavailable) {
			t.Errorf("%v returned %v", f, err)
		}
	}
	for _, tc := range []struct {
		version string
		number  int
	}{
		{"19.33.0.0.261117", 40196156}, {"19.33.0.0.261215", 40384939},
	} {
		got, err := catalog.ExactPatchPackage(PatchPackageFilter{"19", DatabaseMRP, LinuxX8664}, tc.version)
		if err != nil || got.Artifact.Number != tc.number {
			t.Fatalf("MRP %s = %+v, %v", tc.version, got, err)
		}
	}
}

func Test26aiMonthlyPatchConflict(t *testing.T) {
	filter := PatchPackageFilter{"26", DatabaseMRP, LinuxX8664}
	p := Patch{Line: "26", Version: "23.26.4.0.0", Kind: "MRP", SourceKind: "MRP", Component: "RDBMS", Artifacts: []Artifact{
		{Number: 1, MOSPlatform: LinuxX8664, ReleaseDate: "2026-11-17"}, {Number: 2, MOSPlatform: LinuxX8664, ReleaseDate: "2026-12-03"},
	}}
	catalog := Catalog{Product: Database, Patches: []Patch{p}}
	for range 2 {
		pkg, err := catalog.LatestPatchPackage(filter)
		if err != nil || pkg.Artifact.Number != 2 {
			t.Fatalf("latest month = %+v, %v", pkg, err)
		}
		slices.Reverse(p.Artifacts)
	}
	for _, date := range []string{"", "2026-11", "2026-11-31", "2026-12-02"} {
		p.Artifacts[0].ReleaseDate = date
		if _, err := catalog.LatestPatchPackage(filter); !errors.Is(err, ErrAmbiguousPatchPackage) {
			t.Errorf("competing month %q = %v", date, err)
		}
	}
}

func TestPatchReleaseLineWithoutCatalog(t *testing.T) {
	for input, want := range map[string]string{
		"18.17": "18", "19.33": "19", "19.2.0.0.0": "19", "21.100": "21",
		"23.9": "23", "23.9.0.25.07": "23", "23.26.4": "26", "23.26.4.0.0": "26",
	} {
		if got, err := PatchReleaseLine(input); err != nil || got != want {
			t.Errorf("%q = %q, %v; want %q", input, got, err, want)
		}
	}
	for _, input := range []string{"", "19", "19c", "23.26", "26.4", "12.2.0.1", "19..33", "+19.33", "19.٣٣", "19.33.0.0.0.0"} {
		if got, err := PatchReleaseLine(input); !errors.Is(err, ErrInvalidPatchPackageQuery) || got != "" {
			t.Errorf("%q = %q, %v; want invalid input", input, got, err)
		}
	}
}

func TestPatchPackageEligibilityConflictsAndNumericOrder(t *testing.T) {
	restricted := true
	platformID := 13
	references := []string{"Oracle"}
	patch := func(version string, artifacts ...Artifact) Patch {
		return Patch{Line: "19", Version: version, Kind: "RU", SourceKind: "RU_DB", Component: "RDBMS", Source: "export", Artifacts: artifacts}
	}
	number := func(n int) Artifact {
		return Artifact{Number: n, MOSPlatform: LinuxX8664}
	}
	active := number(10)
	active.PlatformID, active.CorroboratedBy = &platformID, &references
	blocked := patch("19.11", number(11))
	blocked.Restricted = &restricted
	disabledGroup := patch("19.12", number(12))
	disabledGroup.DisabledAt = "2026-11-08"
	disabledArtifact := number(13)
	disabledArtifact.DisabledAt = "2026-11-08"
	wrongPlatform := number(14)
	wrongPlatform.MOSPlatform = "Platform Independent"
	wrongTrain := number(15)
	wrongTrain.Version = "19.99.0"
	wrongComponent := number(16)
	wrongComponent.Component = "GI"
	catalog := Catalog{
		Product: Database, AsOf: "2026-11-21",
		Sources: []Source{{ID: "export"}, {ID: "Oracle"}, {ID: "follow-up", OldDocID: "555.1"}},
		Patches: []Patch{
			patch("19.9", number(9)), patch("19.10", active), patch("19.11", number(11)), blocked,
			disabledGroup, patch("19.13", disabledArtifact), patch("19.14", wrongPlatform),
			patch("19.15", wrongTrain), patch("19.16", wrongComponent), patch("19.17", number(0)), patch("19.18"),
		},
	}
	filter := PatchPackageFilter{Line: "19", Family: DatabaseRU, Platform: LinuxX8664}
	latest, err := catalog.LatestPatchPackage(filter)
	if err != nil || latest.Artifact.Number != 10 {
		t.Fatalf("latest = %+v, %v; want numeric 19.10", latest, err)
	}
	*latest.Artifact.PlatformID = 99
	(*latest.Artifact.CorroboratedBy)[0] = "changed"
	if platformID != 13 || references[0] != "Oracle" {
		t.Fatal("result aliases catalog artifact metadata")
	}
	for _, v := range []string{"19.11", "19.12", "19.13", "19.14", "19.15", "19.16", "19.17", "19.18"} {
		if _, err := catalog.ExactPatchPackage(filter, v); !errors.Is(err, ErrPatchPackageUnavailable) {
			t.Errorf("exact %s = %v, want unavailable", v, err)
		}
	}

	duplicate := number(10)
	duplicate.RecordedSourceID = "555.1"
	catalog.Patches = append(catalog.Patches, patch("19.10", duplicate))
	latest, err = catalog.LatestPatchPackage(filter)
	if err != nil || latest.Artifact.Number != 10 || len(latest.Sources) != 3 ||
		latest.Sources[0].ID != "Oracle" || latest.Sources[1].ID != "export" || latest.Sources[2].ID != "follow-up" {
		t.Fatalf("collapsed observation = %+v, %v", latest, err)
	}
	qualifiedArtifact := number(101)
	qualifiedArtifact.Version = "19.10.1"
	catalog.Patches = append(catalog.Patches, patch("19.10", qualifiedArtifact), patch("19.10.1", number(102)))
	for range 2 {
		if _, err := catalog.LatestPatchPackage(filter); !errors.Is(err, ErrAmbiguousPatchPackage) {
			t.Fatalf("latest blocking ambiguity = %v", err)
		}
		if _, err := catalog.ExactPatchPackage(filter, "19.10.1"); !errors.Is(err, ErrAmbiguousPatchPackage) {
			t.Fatalf("exact blocking ambiguity = %v", err)
		}
		slices.Reverse(catalog.Patches)
	}
	if _, err := (Catalog{Product: Exadata}).LatestPatchPackage(filter); !errors.Is(err, ErrInvalidPatchPackageQuery) {
		t.Fatalf("non-Database catalog must be invalid, got %v", err)
	}
}
