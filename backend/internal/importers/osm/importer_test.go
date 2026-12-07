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
	counts := StagingCounts{Points: 2, Lines: 3, PolygonWays: 4, PolygonRelations: 5}
	if counts.Total() != 14 {
		t.Fatalf("Total() = %d; want 14", counts.Total())
	}
}
