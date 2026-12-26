package services

import (
	"app/internal/domains"
	"app/internal/utils"
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"sort"
	"strconv"
	"strings"
)

const (
	defaultOSMFeatureLimit int32 = 2000
	maximumOSMFeatureLimit int32 = 2500
	maximumOSMZoom               = 18
	minimumOSMZoom               = 3
)

const OSMAttribution = "© OpenStreetMap contributors"

var osmLayerCatalog = []domains.OSMLayerDefinition{
	{Code: domains.OSMAirport, Group: domains.OSMGroupInfrastructure, Name: "Sân bay", Geometry: "mixed", Measurement: domains.OSMMeasurementCount, Color: "#7c3aed", MinimumZoom: 5, DefaultVisible: true},
	{Code: domains.OSMPort, Group: domains.OSMGroupInfrastructure, Name: "Cảng và bến", Geometry: "mixed", Measurement: domains.OSMMeasurementCount, Color: "#0369a1", MinimumZoom: 6, DefaultVisible: true},
	{Code: domains.OSMMajorRoad, Group: domains.OSMGroupInfrastructure, Name: "Đường trục chính", Geometry: "line", Measurement: domains.OSMMeasurementLengthKM, Color: "#ea580c", MinimumZoom: 6, DefaultVisible: true},
	{Code: domains.OSMLocalRoad, Group: domains.OSMGroupInfrastructure, Name: "Đường dân sinh", Geometry: "line", Measurement: domains.OSMMeasurementLengthKM, Color: "#64748b", MinimumZoom: 13, DefaultVisible: false},
	{Code: domains.OSMAlley, Group: domains.OSMGroupInfrastructure, Name: "Ngõ, hẻm", Geometry: "line", Measurement: domains.OSMMeasurementLengthKM, Color: "#0f766e", MinimumZoom: 14, DefaultVisible: false},
	{Code: domains.OSMServiceRoad, Group: domains.OSMGroupInfrastructure, Name: "Đường nội bộ, dịch vụ", Geometry: "line", Measurement: domains.OSMMeasurementLengthKM, Color: "#8b5cf6", MinimumZoom: 14, DefaultVisible: false},
	{Code: domains.OSMPath, Group: domains.OSMGroupInfrastructure, Name: "Lối đi bộ, đường mòn", Geometry: "line", Measurement: domains.OSMMeasurementLengthKM, Color: "#15803d", MinimumZoom: 15, DefaultVisible: false},
	{Code: domains.OSMRailwayStation, Group: domains.OSMGroupInfrastructure, Name: "Ga đường sắt", Geometry: "point", Measurement: domains.OSMMeasurementCount, Color: "#4338ca", MinimumZoom: 9, DefaultVisible: false},
	{Code: domains.OSMUniversity, Group: domains.OSMGroupInfrastructure, Name: "Trường đại học", Geometry: "point", Measurement: domains.OSMMeasurementCount, Color: "#7c3aed", MinimumZoom: 10, DefaultVisible: false},
	{Code: domains.OSMRailway, Group: domains.OSMGroupInfrastructure, Name: "Đường sắt", Geometry: "mixed", Measurement: domains.OSMMeasurementLengthKM, Color: "#475569", MinimumZoom: 6, DefaultVisible: false},
	{Code: domains.OSMHospital, Group: domains.OSMGroupInfrastructure, Name: "Bệnh viện", Geometry: "mixed", Measurement: domains.OSMMeasurementCount, Color: "#dc2626", MinimumZoom: 10, DefaultVisible: false},
	{Code: domains.OSMEducation, Group: domains.OSMGroupInfrastructure, Name: "Trường học", Geometry: "mixed", Measurement: domains.OSMMeasurementCount, Color: "#2563eb", MinimumZoom: 10, DefaultVisible: false},

	{Code: domains.OSMWaterway, Group: domains.OSMGroupNaturalResource, Name: "Sông, suối và kênh", Geometry: "line", Measurement: domains.OSMMeasurementLengthKM, Color: "#0284c7", MinimumZoom: 7, DefaultVisible: true},
	{Code: domains.OSMWaterBody, Group: domains.OSMGroupNaturalResource, Name: "Hồ, hồ chứa", Geometry: "polygon", Measurement: domains.OSMMeasurementCountArea, Color: "#0ea5e9", MinimumZoom: 8, DefaultVisible: true},
	{Code: domains.OSMWetland, Group: domains.OSMGroupNaturalResource, Name: "Đất ngập nước", Geometry: "polygon", Measurement: domains.OSMMeasurementAreaKM2, Color: "#0f766e", MinimumZoom: 9, DefaultVisible: false},
	{Code: domains.OSMSpringWaterfall, Group: domains.OSMGroupNaturalResource, Name: "Suối nguồn, thác nước", Geometry: "point", Measurement: domains.OSMMeasurementCount, Color: "#06b6d4", MinimumZoom: 10, DefaultVisible: false},
	{Code: domains.OSMCave, Group: domains.OSMGroupNaturalResource, Name: "Hang động", Geometry: "point", Measurement: domains.OSMMeasurementCount, Color: "#57534e", MinimumZoom: 11, DefaultVisible: false},
	{Code: domains.OSMPeak, Group: domains.OSMGroupNaturalResource, Name: "Đỉnh núi", Geometry: "point", Measurement: domains.OSMMeasurementCount, Color: "#92400e", MinimumZoom: 10, DefaultVisible: false},
	{Code: domains.OSMBeach, Group: domains.OSMGroupNaturalResource, Name: "Bãi biển", Geometry: "mixed", Measurement: domains.OSMMeasurementCountArea, Color: "#ca8a04", MinimumZoom: 9, DefaultVisible: false},
	{Code: domains.OSMProtectedArea, Group: domains.OSMGroupNaturalResource, Name: "Khu bảo tồn", Geometry: "polygon", Measurement: domains.OSMMeasurementCountArea, Color: "#15803d", MinimumZoom: 7, DefaultVisible: false},
	{Code: domains.OSMMineralSite, Group: domains.OSMGroupNaturalResource, Name: "Mỏ và khoáng sản", Geometry: "mixed", Measurement: domains.OSMMeasurementCountArea, Color: "#b45309", MinimumZoom: 9, DefaultVisible: false},
}

type OSMRepository interface {
	ResolveBoundarySet(context.Context, string) (int64, error)
	GetAdminArea(context.Context, int64, int64) (domains.OSMAdminArea, error)
	ListFeatures(context.Context, domains.OSMFeatureFilter) ([]domains.OSMFeature, error)
	GetFeatureByID(context.Context, int64) (domains.OSMFeatureDetail, error)
	GetSummaryByArea(context.Context, int64, domains.OSMAdminArea) (domains.OSMSummary, error)
}

type ListOSMFeaturesInput struct {
	BoundaryCode string
	AreaID       int64
	BBox         string
	Zoom         int
	FeatureTypes []string
	Limit        int32
}

type OSMService struct {
	repository OSMRepository
}

func NewOSMService(repository OSMRepository) *OSMService {
	return &OSMService{repository: repository}
}

func (service *OSMService) ListLayers() []domains.OSMLayerDefinition {
	return append([]domains.OSMLayerDefinition(nil), osmLayerCatalog...)
}

func (service *OSMService) ListFeatures(
	ctx context.Context,
	input ListOSMFeaturesInput,
) (domains.OSMFeatureCollection, error) {
	bbox, err := parseOSMBBox(input.BBox)
	if err != nil {
		return domains.OSMFeatureCollection{}, err
	}
	if input.Zoom < minimumOSMZoom || input.Zoom > maximumOSMZoom {
		return domains.OSMFeatureCollection{}, osmValidationError(
			"zoom",
			"Zoom phải nằm trong khoảng từ 3 đến 18",
		)
	}
	if !bboxFitsZoom(bbox, input.Zoom) {
		return domains.OSMFeatureCollection{}, osmValidationError(
			"bbox",
			"BBox quá lớn so với mức zoom; hãy thu hẹp vùng bản đồ",
		)
	}
	limit := input.Limit
	if limit == 0 {
		limit = defaultOSMFeatureLimit
	}
	if limit < 1 || limit > maximumOSMFeatureLimit {
		return domains.OSMFeatureCollection{}, osmValidationError(
			"limit",
			"Limit phải nằm trong khoảng từ 1 đến 2500",
		)
	}

	visibleTypes, err := visibleOSMTypes(input.FeatureTypes, input.Zoom)
	if err != nil {
		return domains.OSMFeatureCollection{}, err
	}
	boundarySetID, err := service.resolveBoundarySet(ctx, input.BoundaryCode)
	if err != nil {
		return domains.OSMFeatureCollection{}, err
	}
	area, err := service.resolveAdminArea(
		ctx,
		boundarySetID,
		input.AreaID,
		false,
	)
	if err != nil {
		return domains.OSMFeatureCollection{}, err
	}

	result := domains.OSMFeatureCollection{
		Features:     []domains.OSMFeature{},
		VisibleTypes: visibleTypes,
	}
	if len(visibleTypes) == 0 {
		return result, nil
	}

	features, err := service.repository.ListFeatures(
		ctx,
		domains.OSMFeatureFilter{
			BoundarySetID: boundarySetID,
			AreaID:        area.ID,
			BBox:          bbox,
			Zoom:          input.Zoom,
			FeatureTypes:  visibleTypes,
			Tolerance:     simplificationTolerance(input.Zoom),
			Limit:         limit + 1,
		},
	)
	if err != nil {
		return domains.OSMFeatureCollection{}, fmt.Errorf("list OSM map features: %w", err)
	}
	if len(features) > int(limit) {
		result.Truncated = true
		features = features[:limit]
	}
	result.Features = features
	result.Count = len(features)
	if len(features) > 0 {
		result.SourceSnapshot = features[0].SourceSnapshot
	}
	return result, nil
}

func (service *OSMService) GetFeatureByID(
	ctx context.Context,
	featureID int64,
) (domains.OSMFeatureDetail, error) {
	if featureID <= 0 {
		return domains.OSMFeatureDetail{}, osmValidationError(
			"feature_id",
			"ID đối tượng OSM phải là số nguyên dương",
		)
	}
	feature, err := service.repository.GetFeatureByID(ctx, featureID)
	if errors.Is(err, domains.ErrOSMFeatureNotFound) {
		return domains.OSMFeatureDetail{}, utils.NewAppError(
			"OSM_FEATURE_NOT_FOUND",
			"OSM feature not found",
			http.StatusNotFound,
			nil,
		)
	}
	if err != nil {
		return domains.OSMFeatureDetail{}, fmt.Errorf("get OSM feature detail: %w", err)
	}
	feature.Tags = publicOSMTags(feature.Tags)
	return feature, nil
}

func (service *OSMService) GetSummary(
	ctx context.Context,
	boundaryCode string,
	areaID int64,
) (domains.OSMSummary, error) {
	boundarySetID, err := service.resolveBoundarySet(ctx, boundaryCode)
	if err != nil {
		return domains.OSMSummary{}, err
	}
	area, err := service.resolveAdminArea(
		ctx,
		boundarySetID,
		areaID,
		true,
	)
	if err != nil {
		return domains.OSMSummary{}, err
	}
	result, err := service.repository.GetSummaryByArea(
		ctx,
		boundarySetID,
		area,
	)
	if err != nil {
		return domains.OSMSummary{}, fmt.Errorf("get OSM summary: %w", err)
	}
	return completeOSMSummary(result), nil
}

func (service *OSMService) resolveBoundarySet(
	ctx context.Context,
	boundaryCode string,
) (int64, error) {
	boundaryCode = strings.TrimSpace(boundaryCode)
	if len(boundaryCode) > 100 {
		return 0, osmValidationError(
			"boundary_code",
			"Boundary code không được vượt quá 100 ký tự",
		)
	}
	id, err := service.repository.ResolveBoundarySet(ctx, boundaryCode)
	if errors.Is(err, domains.ErrOSMBoundarySetNotFound) {
		return 0, utils.NewAppError(
			"BOUNDARY_SET_NOT_FOUND",
			"Boundary set not found",
			http.StatusNotFound,
			nil,
		)
	}
	if err != nil {
		return 0, fmt.Errorf("resolve OSM boundary set: %w", err)
	}
	return id, nil
}

func (service *OSMService) resolveAdminArea(
	ctx context.Context,
	boundarySetID int64,
	areaID int64,
	required bool,
) (domains.OSMAdminArea, error) {
	if areaID == 0 && !required {
		return domains.OSMAdminArea{}, nil
	}
	if areaID <= 0 {
		return domains.OSMAdminArea{}, osmValidationError(
			"area_id",
			"ID địa phương phải là số nguyên dương",
		)
	}
	area, err := service.repository.GetAdminArea(ctx, boundarySetID, areaID)
	if errors.Is(err, domains.ErrOSMAdminAreaNotFound) {
		return domains.OSMAdminArea{}, utils.NewAppError(
			"ADMIN_AREA_NOT_FOUND",
			"Administrative area not found in boundary set",
			http.StatusNotFound,
			nil,
		)
	}
	if err != nil {
		return domains.OSMAdminArea{}, fmt.Errorf("get OSM admin area: %w", err)
	}
	return area, nil
}

func parseOSMBBox(value string) (domains.OSMBBox, error) {
	parts := strings.Split(strings.TrimSpace(value), ",")
	if len(parts) != 4 {
		return domains.OSMBBox{}, osmValidationError(
			"bbox",
			"BBox phải có dạng minLng,minLat,maxLng,maxLat",
		)
	}
	values := make([]float64, 4)
	for index, part := range parts {
		number, err := strconv.ParseFloat(strings.TrimSpace(part), 64)
		if err != nil || math.IsNaN(number) || math.IsInf(number, 0) {
			return domains.OSMBBox{}, osmValidationError("bbox", "BBox chứa tọa độ không hợp lệ")
		}
		values[index] = number
	}
	bbox := domains.OSMBBox{
		MinLongitude: values[0],
		MinLatitude:  values[1],
		MaxLongitude: values[2],
		MaxLatitude:  values[3],
	}
	if bbox.MinLongitude < -180 || bbox.MaxLongitude > 180 ||
		bbox.MinLatitude < -90 || bbox.MaxLatitude > 90 ||
		bbox.MinLongitude >= bbox.MaxLongitude || bbox.MinLatitude >= bbox.MaxLatitude {
		return domains.OSMBBox{}, osmValidationError("bbox", "BBox nằm ngoài phạm vi hoặc có thứ tự không hợp lệ")
	}
	return bbox, nil
}

func visibleOSMTypes(requested []string, zoom int) ([]string, error) {
	definitions := make(map[string]domains.OSMLayerDefinition, len(osmLayerCatalog))
	for _, layer := range osmLayerCatalog {
		definitions[string(layer.Code)] = layer
	}
	if len(requested) == 0 {
		for _, layer := range osmLayerCatalog {
			if layer.DefaultVisible {
				requested = append(requested, string(layer.Code))
			}
		}
	}
	seen := map[string]bool{}
	visible := make([]string, 0, len(requested))
	for _, value := range requested {
		code := strings.TrimSpace(value)
		if code == "" || seen[code] {
			continue
		}
		definition, exists := definitions[code]
		if !exists {
			return nil, osmValidationError("types", "Danh sách types chứa loại OSM không được hỗ trợ")
		}
		seen[code] = true
		if zoom >= definition.MinimumZoom {
			visible = append(visible, code)
		}
	}
	sort.Strings(visible)
	return visible, nil
}

func simplificationTolerance(zoom int) float64 {
	switch {
	case zoom <= 5:
		return 0.02
	case zoom == 6:
		return 0.01
	case zoom == 7:
		return 0.005
	case zoom == 8:
		return 0.002
	case zoom == 9:
		return 0.001
	default:
		return 0.0002
	}
}

func bboxFitsZoom(bbox domains.OSMBBox, zoom int) bool {
	maximumSpan := 30.0
	switch {
	case zoom >= 13:
		maximumSpan = 1
	case zoom >= 10:
		maximumSpan = 5
	case zoom >= 8:
		maximumSpan = 10
	}
	return bbox.MaxLongitude-bbox.MinLongitude <= maximumSpan &&
		bbox.MaxLatitude-bbox.MinLatitude <= maximumSpan
}

func publicOSMTags(tags map[string]string) map[string]string {
	allowed := map[string]bool{
		"name": true, "name:vi": true, "official_name": true,
		"alt_name": true, "operator": true,
		"website": true, "contact:website": true,
		"phone": true, "contact:phone": true,
		"opening_hours": true, "wikidata": true, "wikipedia": true,
		"addr:housenumber": true, "addr:street": true,
		"addr:ward": true, "addr:district": true, "addr:city": true,
		"aeroway": true, "amenity": true, "healthcare": true,
		"highway": true, "railway": true, "harbour": true,
		"service": true, "surface": true, "lanes": true, "oneway": true,
		"width": true, "maxspeed": true, "access": true, "lit": true,
		"natural": true, "water": true, "waterway": true,
		"wetland": true, "landuse": true, "leisure": true,
		"boundary": true, "protect_class": true,
		"protection_title": true, "spring:type": true,
		"industrial": true, "man_made": true, "historic": true,
		"resource": true, "mineral": true, "ele": true,
		"disused": true, "abandoned": true, "start_date": true,
		"disused:landuse": true, "abandoned:landuse": true,
		"disused:man_made": true, "abandoned:man_made": true,
		"description": true,
	}
	result := map[string]string{}
	for key, value := range tags {
		if allowed[key] && strings.TrimSpace(value) != "" {
			result[key] = value
		}
	}
	return result
}

func completeOSMSummary(summary domains.OSMSummary) domains.OSMSummary {
	byType := make(map[string]domains.OSMSummaryItem, len(summary.Items))
	for _, item := range summary.Items {
		byType[item.FeatureType] = item
	}
	items := make([]domains.OSMSummaryItem, 0, len(osmLayerCatalog))
	for _, layer := range osmLayerCatalog {
		item, exists := byType[string(layer.Code)]
		if !exists {
			item = domains.OSMSummaryItem{FeatureType: string(layer.Code)}
		}
		items = append(items, item)
		delete(byType, string(layer.Code))
	}
	// A summary must also retain imported feature types without a map layer.
	for _, item := range summary.Items {
		if _, exists := byType[item.FeatureType]; exists {
			items = append(items, item)
			delete(byType, item.FeatureType)
		}
	}
	summary.Items = items
	return summary
}

func osmValidationError(field string, message string) error {
	return utils.NewAppError(
		"VALIDATION_ERROR",
		"Invalid OSM query",
		http.StatusUnprocessableEntity,
		map[string][]string{field: {message}},
	)
}
