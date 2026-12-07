package geography

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAdminAreaCrosswalkConfigProductionCoverage(t *testing.T) {
	t.Parallel()

	path := filepath.Join(
		"..",
		"..",
		"..",
		"config",
		"admin_area_crosswalks.json",
	)

	config, err := LoadAdminAreaCrosswalkConfig(path)
	if err != nil {
		t.Fatalf("LoadAdminAreaCrosswalkConfig() error = %v", err)
	}

	sourceCount := 0
	unchangedCount := 0
	mergedCount := 0
	for _, mapping := range config.Mappings {
		sourceCount += len(mapping.Sources)
		switch mapping.RelationType {
		case "unchanged":
			unchangedCount++
		case "whole_merge":
			mergedCount++
		}
	}

	if got, want := len(config.Mappings), 34; got != want {
		t.Fatalf("target mapping count = %d, want %d", got, want)
	}
	if got, want := sourceCount, 63; got != want {
		t.Fatalf("source mapping count = %d, want %d", got, want)
	}
	if got, want := unchangedCount, 11; got != want {
		t.Fatalf("unchanged mapping count = %d, want %d", got, want)
	}
	if got, want := mergedCount, 23; got != want {
		t.Fatalf("merged mapping count = %d, want %d", got, want)
	}
}

func TestAdminAreaCrosswalkConfigValidateRejectsDuplicateSource(t *testing.T) {
	t.Parallel()

	config := validTestCrosswalkConfig()
	config.Mappings = append(
		config.Mappings,
		AdminAreaCrosswalkMapping{
			TargetAdminCode: "02",
			TargetAdminName: "Target Two",
			RelationType:    "unchanged",
			Sources: []AdminAreaCrosswalkSource{
				{
					AdminCode:        "01",
					AdminName:        "Source One",
					AllocationWeight: json.Number("1"),
				},
			},
		},
	)

	err := config.Validate()
	if err == nil || !strings.Contains(err.Error(), "maps to both") {
		t.Fatalf("Validate() error = %v, want duplicate source error", err)
	}
}

func TestAdminAreaCrosswalkConfigValidateRejectsPartialWeight(t *testing.T) {
	t.Parallel()

	config := validTestCrosswalkConfig()
	config.Mappings[0].Sources[0].AllocationWeight = json.Number("0.5")

	err := config.Validate()
	if err == nil || !strings.Contains(err.Error(), "must equal 1") {
		t.Fatalf("Validate() error = %v, want whole-province weight error", err)
	}
}

func validTestCrosswalkConfig() AdminAreaCrosswalkConfig {
	return AdminAreaCrosswalkConfig{
		Version:            1,
		Code:               "test_crosswalk",
		Name:               "Test crosswalk",
		SourceBoundaryCode: "source_boundary",
		TargetBoundaryCode: "target_boundary",
		EffectiveFrom:      "2025-07-01",
		LegalBasis: []CrosswalkLegalBasis{
			{
				DocumentNumber: "test/2025",
				Title:          "Test legal document",
				URL:            "https://example.com/legal-document",
			},
		},
		Mappings: []AdminAreaCrosswalkMapping{
			{
				TargetAdminCode: "01",
				TargetAdminName: "Target One",
				RelationType:    "unchanged",
				Sources: []AdminAreaCrosswalkSource{
					{
						AdminCode:        "01",
						AdminName:        "Source One",
						AllocationWeight: json.Number("1"),
					},
				},
			},
		},
	}
}
