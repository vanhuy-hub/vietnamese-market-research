package osm

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vietnam-261201.osm.pbf")
	if err := os.WriteFile(path, []byte("pbf"), 0o600); err != nil {
		t.Fatal(err)
	}
	snapshot, checksum, err := ValidateInput(Options{PBFPath: path})
	if err != nil {
		t.Fatalf("ValidateInput() error = %v", err)
	}
	if snapshot != "vietnam-261201" || len(checksum) != 64 {
		t.Fatalf("unexpected snapshot/checksum: %q %q", snapshot, checksum)
	}
}

func TestValidateInputRejectsWrongExtension(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vietnam.pbf")
	if err := os.WriteFile(path, []byte("pbf"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, _, err := ValidateInput(Options{PBFPath: path}); err == nil {
		t.Fatal("expected invalid extension error")
	}
}

func TestStagingCountsTotal(t *testing.T) {
	counts := StagingCounts{
		Points: 2, Lines: 3, PolygonWays: 4, PolygonRelations: 5,
		ByFeatureType: map[string]int64{"waterway": 3, "airport": 1},
	}
	if counts.Total() != 14 {
		t.Fatalf("Total() = %d; want 14", counts.Total())
	}
	types := counts.FeatureTypes()
	if len(types) != 2 || types[0] != "airport" || types[1] != "waterway" {
		t.Fatalf("FeatureTypes() = %v; want sorted feature types", types)
	}
}

func TestNormalizeAdminLevelsDefaultsToProvinceAndWard(t *testing.T) {
	levels, err := normalizeAdminLevels(nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(levels) != 2 || levels[0] != 1 || levels[1] != 3 {
		t.Fatalf("levels = %v; want [1 3]", levels)
	}
}

func TestNormalizeAdminLevelsRejectsLevelWithoutGeometryContract(t *testing.T) {
	if _, err := normalizeAdminLevels([]int16{2}); err == nil {
		t.Fatal("expected unsupported admin level error")
	}
}

func TestLinkCountsTotal(t *testing.T) {
	counts := LinkCounts{Province: 10, Ward: 25}
	if counts.Total() != 35 {
		t.Fatalf("Total() = %d; want 35", counts.Total())
	}
}
