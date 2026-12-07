package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuildImportPlanFromBundledData(t *testing.T) {
	t.Parallel()

	dataFile := filepath.Join(
		"..",
		"..",
		"data",
		"provinces.open-api.vn",
		"data.json",
	)
	content, err := os.ReadFile(dataFile)
	if err != nil {
		t.Fatalf("read bundled source: %v", err)
	}

	plan, err := buildImportPlan(content)
	if err != nil {
		t.Fatalf("build import plan: %v", err)
	}

	if got := len(plan.Provinces); got != expectedProvinceCount {
		t.Fatalf("province count = %d, want %d", got, expectedProvinceCount)
	}
	if plan.Districts != expectedDistrictCount {
		t.Fatalf("district count = %d, want %d", plan.Districts, expectedDistrictCount)
	}
	if plan.Wards != expectedWardCount {
		t.Fatalf("ward count = %d, want %d", plan.Wards, expectedWardCount)
	}
}

func TestValidateHierarchyRejectsWrongParent(t *testing.T) {
	t.Parallel()

	provinces := []sourceProvince{
		{
			Name:         "Tỉnh thử nghiệm",
			Code:         1,
			DivisionType: "tỉnh",
			Codename:     "tinh_thu_nghiem",
			Districts: []sourceDistrict{
				{
					Name:         "Huyện thử nghiệm",
					Code:         10,
					DivisionType: "huyện",
					Codename:     "huyen_thu_nghiem",
					ProvinceCode: 2,
				},
			},
		},
	}

	err := validateHierarchy(provinces)
	if err == nil {
		t.Fatal("expected wrong parent error, got nil")
	}
	if !strings.Contains(err.Error(), "references province") {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateHierarchyRejectsDuplicateWardCode(t *testing.T) {
	t.Parallel()

	duplicateWard := sourceWard{
		Name:         "Xã thử nghiệm",
		Code:         100,
		DivisionType: "xã",
		Codename:     "xa_thu_nghiem",
		DistrictCode: 10,
	}
	provinces := []sourceProvince{
		{
			Name:         "Tỉnh thử nghiệm",
			Code:         1,
			DivisionType: "tỉnh",
			Codename:     "tinh_thu_nghiem",
			Districts: []sourceDistrict{
				{
					Name:         "Huyện thử nghiệm",
					Code:         10,
					DivisionType: "huyện",
					Codename:     "huyen_thu_nghiem",
					ProvinceCode: 1,
					Wards: []sourceWard{
						duplicateWard,
						duplicateWard,
					},
				},
			},
		},
	}

	err := validateHierarchy(provinces)
	if err == nil {
		t.Fatal("expected duplicate ward error, got nil")
	}
	if !strings.Contains(err.Error(), "duplicate ward code") {
		t.Fatalf("unexpected error: %v", err)
	}
}
