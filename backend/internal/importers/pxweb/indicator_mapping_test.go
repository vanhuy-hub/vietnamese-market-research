// File này kiểm thử bốn mapping Catalog/Gold của nhóm Thương mại trước khi seed.
package pxweb

import (
	"path/filepath"
	"testing"
)

// TestProductionIndicatorConfigContainsTradeMappings kiểm tra bốn bảng GĐ1
// đều có đúng indicator trực tiếp trước khi người vận hành seed database.
func TestProductionIndicatorConfigContainsTradeMappings(t *testing.T) {
	t.Parallel()

	config, err := LoadIndicatorMappingConfig(filepath.Join(
		"..",
		"..",
		"..",
		"config",
		"indicator_mappings.json",
	))
	if err != nil {
		t.Fatalf("LoadIndicatorMappingConfig() error = %v", err)
	}

	want := map[string]string{
		"V08.02.px": "retail_and_service_revenue",
		"V08.04.px": "market_count",
		"V08.05.px": "supermarket_count",
		"V08.06.px": "shopping_center_count",
	}
	found := map[string]string{}

	for _, dataset := range config.Datasets {
		if dataset.Database != "Thương mại" {
			continue
		}
		if len(dataset.Mappings) != 1 {
			t.Fatalf(
				"trade dataset %s has %d mappings, want 1",
				dataset.Table,
				len(dataset.Mappings),
			)
		}
		found[dataset.Table] = dataset.Mappings[0].IndicatorCode
	}

	for table, indicator := range want {
		if found[table] != indicator {
			t.Errorf(
				"mapping %s = %q, want %q",
				table,
				found[table],
				indicator,
			)
		}
	}
}

// TestProductionIndicatorConfigContainsTourismMapping bảo vệ contract GĐ4:
// V10.03 chỉ tạo fact doanh thu gốc; ba chỉ tiêu còn lại được builder suy dẫn.
func TestProductionIndicatorConfigContainsTourismMapping(t *testing.T) {
	t.Parallel()

	config, err := LoadIndicatorMappingConfig(filepath.Join(
		"..",
		"..",
		"..",
		"config",
		"indicator_mappings.json",
	))
	if err != nil {
		t.Fatalf("LoadIndicatorMappingConfig() error = %v", err)
	}

	for _, dataset := range config.Datasets {
		if dataset.Database != "Du lịch" || dataset.Table != "V10.03.px" {
			continue
		}
		if len(dataset.Mappings) != 1 {
			t.Fatalf("tourism dataset has %d mappings, want 1", len(dataset.Mappings))
		}
		if got := dataset.Mappings[0].IndicatorCode; got != "tourism_revenue" {
			t.Fatalf("tourism mapping = %q, want tourism_revenue", got)
		}
		return
	}

	t.Fatal("tourism dataset mapping V10.03.px was not found")
}

// TestProductionIndicatorConfigContainsFreightMapping bảo vệ phép đổi đơn vị
// nghìn tấn từ PXWeb sang tấn trong Gold trước khi tính bình quân đầu người.
func TestProductionIndicatorConfigContainsFreightMapping(t *testing.T) {
	t.Parallel()

	config, err := LoadIndicatorMappingConfig(filepath.Join(
		"..",
		"..",
		"..",
		"config",
		"indicator_mappings.json",
	))
	if err != nil {
		t.Fatalf("LoadIndicatorMappingConfig() error = %v", err)
	}

	for _, dataset := range config.Datasets {
		if dataset.Database != "PLV12Vận tải và BCVT" || dataset.Table != "PL.V12.05.px" {
			continue
		}
		if len(dataset.Mappings) != 1 {
			t.Fatalf("freight dataset has %d mappings, want 1", len(dataset.Mappings))
		}
		mapping := dataset.Mappings[0]
		if mapping.IndicatorCode != "freight_volume" {
			t.Fatalf("freight mapping = %q, want freight_volume", mapping.IndicatorCode)
		}
		if mapping.ScaleFactor.String() != "1000" {
			t.Fatalf("freight scale factor = %s, want 1000", mapping.ScaleFactor.String())
		}
		return
	}

	t.Fatal("freight dataset mapping PL.V12.05.px was not found")
}
