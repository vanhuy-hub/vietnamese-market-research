// File này kiểm thử cấu hình geography GĐ1 mà không ghi PostgreSQL:
// dimension hạng/chợ phải được nhận diện và Hạng 1/2/3 là not_applicable.
package pxweb

import (
	"path/filepath"
	"testing"
)

// TestProductionGeographyConfigContainsMarketGrades bảo đảm các category
// Hạng 1/2/3 của V08.04 không bị coi là tên tỉnh chưa resolve.
func TestProductionGeographyConfigContainsMarketGrades(t *testing.T) {
	t.Parallel()

	config, err := LoadGeographyMappingConfig(filepath.Join(
		"..",
		"..",
		"..",
		"config",
		"geography_mappings.json",
	))
	if err != nil {
		t.Fatalf("LoadGeographyMappingConfig() error = %v", err)
	}

	want := map[string]bool{
		"Hạng 1": false,
		"Hạng 2": false,
		"Hạng 3": false,
	}

	for _, entry := range config.NotApplicable {
		if _, exists := want[entry.SourceName]; exists {
			want[entry.SourceName] = true
		}
	}

	for name, found := range want {
		if !found {
			t.Errorf("not_applicable is missing %q", name)
		}
	}
}

func TestTradeGeographyDimensionIsRecognized(t *testing.T) {
	t.Parallel()

	if !hasGeographyDimension([]string{"Hạng và địa phương", "Năm"}) {
		t.Fatal("Hạng và địa phương must be recognized as geography")
	}
}

func TestLogisticsGeographyConfigScopesDatasetTo2025Boundary(t *testing.T) {
	t.Parallel()

	config, err := LoadGeographyMappingConfig(filepath.Join(
		"..",
		"..",
		"..",
		"config",
		"geography_mappings_2025_logistics.json",
	))
	if err != nil {
		t.Fatalf("LoadGeographyMappingConfig() error = %v", err)
	}

	if config.BoundaryCode != "vn_admin_2025_34" {
		t.Fatalf("boundary = %q, want vn_admin_2025_34", config.BoundaryCode)
	}
	if len(config.Datasets) != 1 {
		t.Fatalf("dataset scopes = %d, want 1", len(config.Datasets))
	}
	if config.Datasets[0].Database != "PLV12Vận tải và BCVT" ||
		config.Datasets[0].Table != "PL.V12.05.px" {
		t.Fatalf("unexpected logistics dataset scope: %#v", config.Datasets[0])
	}
}
