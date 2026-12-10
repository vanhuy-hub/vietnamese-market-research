package services

import (
	"app/internal/domains"
	"context"
	"errors"
	"testing"
)

type fakeOSMRepository struct {
	resolveBoundarySet func(context.Context, string) (int64, error)
	getAdminArea       func(context.Context, int64, int64) (domains.OSMAdminArea, error)
	listFeatures       func(context.Context, domains.OSMFeatureFilter) ([]domains.OSMFeature, error)
	getFeatureByID     func(context.Context, int64) (domains.OSMFeatureDetail, error)
	getSummary         func(context.Context, int64, domains.OSMAdminArea) (domains.OSMSummary, error)
}

func (repository *fakeOSMRepository) ResolveBoundarySet(ctx context.Context, code string) (int64, error) {
	if repository.resolveBoundarySet == nil {
		panic("unexpected ResolveBoundarySet call")
	}
	return repository.resolveBoundarySet(ctx, code)
}

func (repository *fakeOSMRepository) GetAdminArea(ctx context.Context, boundarySetID, areaID int64) (domains.OSMAdminArea, error) {
	if repository.getAdminArea == nil {
		panic("unexpected GetAdminArea call")
	}
	return repository.getAdminArea(ctx, boundarySetID, areaID)
}

func (repository *fakeOSMRepository) ListFeatures(ctx context.Context, filter domains.OSMFeatureFilter) ([]domains.OSMFeature, error) {
	if repository.listFeatures == nil {
		panic("unexpected ListFeatures call")
	}
	return repository.listFeatures(ctx, filter)
}

func (repository *fakeOSMRepository) GetFeatureByID(ctx context.Context, id int64) (domains.OSMFeatureDetail, error) {
	if repository.getFeatureByID == nil {
		panic("unexpected GetFeatureByID call")
	}
	return repository.getFeatureByID(ctx, id)
}

func (repository *fakeOSMRepository) GetSummaryByArea(ctx context.Context, boundarySetID int64, area domains.OSMAdminArea) (domains.OSMSummary, error) {
	if repository.getSummary == nil {
		panic("unexpected GetSummaryByArea call")
	}
	return repository.getSummary(ctx, boundarySetID, area)
}

func TestOSMListFeaturesAppliesZoomAndTruncates(t *testing.T) {
	t.Parallel()
	repository := &fakeOSMRepository{
		resolveBoundarySet: func(_ context.Context, code string) (int64, error) {
			if code != "vn_admin_2025_34" {
				t.Fatalf("boundary code = %q", code)
			}
			return 9, nil
		},
		getAdminArea: func(_ context.Context, boundarySetID, areaID int64) (domains.OSMAdminArea, error) {
			if boundarySetID != 9 || areaID != 5001 {
				t.Fatalf("unexpected area lookup: boundary=%d area=%d", boundarySetID, areaID)
			}
			return domains.OSMAdminArea{ID: areaID, Code: "20123", AdminLevel: 3}, nil
		},
		listFeatures: func(_ context.Context, filter domains.OSMFeatureFilter) ([]domains.OSMFeature, error) {
			if filter.Limit != 2 || filter.AreaID != 5001 || len(filter.FeatureTypes) != 1 || filter.FeatureTypes[0] != "airport" {
				t.Fatalf("unexpected filter: %+v", filter)
			}
			return []domains.OSMFeature{{ID: 1}, {ID: 2}}, nil
		},
	}
	result, err := NewOSMService(repository).ListFeatures(context.Background(), ListOSMFeaturesInput{
		BoundaryCode: "vn_admin_2025_34",
		AreaID:       5001,
		BBox:         "105,16,107,18",
		Zoom:         7,
		FeatureTypes: []string{"airport", "hospital"},
		Limit:        1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.Truncated || result.Count != 1 || len(result.Features) != 1 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestOSMListFeaturesRejectsInvalidBBox(t *testing.T) {
	t.Parallel()
	_, err := NewOSMService(&fakeOSMRepository{}).ListFeatures(
		context.Background(),
		ListOSMFeaturesInput{BBox: "107,18,105,16", Zoom: 8},
	)
	if err == nil {
		t.Fatal("expected invalid bbox error")
	}
}

func TestOSMListFeaturesRejectsBBoxTooLargeForZoom(t *testing.T) {
	t.Parallel()
	_, err := NewOSMService(&fakeOSMRepository{}).ListFeatures(
		context.Background(),
		ListOSMFeaturesInput{BBox: "100,10,112,22", Zoom: 10},
	)
	if err == nil {
		t.Fatal("expected bbox/zoom error")
	}
}

func TestOSMGetFeatureFiltersPrivateTags(t *testing.T) {
	t.Parallel()
	service := NewOSMService(&fakeOSMRepository{
		getFeatureByID: func(_ context.Context, id int64) (domains.OSMFeatureDetail, error) {
			if id != 12 {
				t.Fatalf("id = %d", id)
			}
			return domains.OSMFeatureDetail{
				Tags: map[string]string{
					"website":  "https://example.test",
					"resource": "limestone",
					"ele":      "842",
					"source":   "private-import-note",
				},
			}, nil
		},
	})
	feature, err := service.GetFeatureByID(context.Background(), 12)
	if err != nil {
		t.Fatal(err)
	}
	if feature.Tags["website"] == "" || feature.Tags["resource"] != "limestone" ||
		feature.Tags["ele"] != "842" || feature.Tags["source"] != "" {
		t.Fatalf("unexpected public tags: %+v", feature.Tags)
	}
}

func TestOSMLayerCatalogSeparatesInfrastructureAndNaturalResources(t *testing.T) {
	t.Parallel()
	layers := NewOSMService(&fakeOSMRepository{}).ListLayers()
	groups := map[string]int{}
	measurements := map[domains.OSMFeatureType]string{}
	for _, layer := range layers {
		groups[layer.Group]++
		measurements[layer.Code] = layer.Measurement
	}
	if groups[domains.OSMGroupInfrastructure] == 0 ||
		groups[domains.OSMGroupNaturalResource] == 0 {
		t.Fatalf("missing OSM layer group: %+v", groups)
	}
	if measurements[domains.OSMWaterway] != domains.OSMMeasurementLengthKM ||
		measurements[domains.OSMMineralSite] != domains.OSMMeasurementCountArea {
		t.Fatalf("unexpected measurements: %+v", measurements)
	}
}

func TestOSMGetFeatureMapsNotFound(t *testing.T) {
	t.Parallel()
	service := NewOSMService(&fakeOSMRepository{
		getFeatureByID: func(context.Context, int64) (domains.OSMFeatureDetail, error) {
			return domains.OSMFeatureDetail{}, domains.ErrOSMFeatureNotFound
		},
	})
	_, err := service.GetFeatureByID(context.Background(), 12)
	if err == nil || errors.Is(err, domains.ErrOSMFeatureNotFound) {
		t.Fatalf("expected mapped application error, got %v", err)
	}
}

func TestOSMGetSummarySupportsWardArea(t *testing.T) {
	t.Parallel()
	ward := domains.OSMAdminArea{
		ID: 5001, Code: "20123", Name: "Phường Mẫu", AdminLevel: 3,
	}
	service := NewOSMService(&fakeOSMRepository{
		resolveBoundarySet: func(context.Context, string) (int64, error) {
			return 9, nil
		},
		getAdminArea: func(_ context.Context, boundarySetID, areaID int64) (domains.OSMAdminArea, error) {
			if boundarySetID != 9 || areaID != ward.ID {
				t.Fatalf("unexpected area lookup")
			}
			return ward, nil
		},
		getSummary: func(_ context.Context, boundarySetID int64, area domains.OSMAdminArea) (domains.OSMSummary, error) {
			if boundarySetID != 9 || area.ID != ward.ID || area.AdminLevel != 3 {
				t.Fatalf("unexpected summary area: %+v", area)
			}
			return domains.OSMSummary{
				AreaID: area.ID, AreaCode: area.Code,
				AreaName: area.Name, AdminLevel: area.AdminLevel,
			}, nil
		},
	})

	result, err := service.GetSummary(context.Background(), "vn_admin_2025_34", ward.ID)
	if err != nil {
		t.Fatal(err)
	}
	if result.AreaID != ward.ID || result.AdminLevel != 3 || len(result.Items) != len(osmLayerCatalog) {
		t.Fatalf("unexpected ward summary: %+v", result)
	}
}
