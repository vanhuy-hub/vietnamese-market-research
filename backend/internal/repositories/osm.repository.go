package repositories

import (
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type OSMRepository struct {
	querier dbgen.Querier
}

func NewSQLCOSMRepository(pool *pgxpool.Pool) *OSMRepository {
	return &OSMRepository{querier: dbgen.New(pool)}
}

func (repository *OSMRepository) ResolveBoundarySet(
	ctx context.Context,
	boundaryCode string,
) (int64, error) {
	id, err := repository.querier.ResolveOSMBoundarySet(ctx, boundaryCode)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, domains.ErrOSMBoundarySetNotFound
	}
	if err != nil {
		return 0, fmt.Errorf("resolve OSM boundary set: %w", err)
	}
	return id, nil
}

func (repository *OSMRepository) GetAdminArea(
	ctx context.Context,
	boundarySetID int64,
	areaID int64,
) (domains.OSMAdminArea, error) {
	row, err := repository.querier.GetOSMAdminArea(
		ctx,
		dbgen.GetOSMAdminAreaParams{
			BoundarySetID: boundarySetID,
			AreaID:        areaID,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.OSMAdminArea{}, domains.ErrOSMAdminAreaNotFound
	}
	if err != nil {
		return domains.OSMAdminArea{}, fmt.Errorf("get OSM admin area: %w", err)
	}
	return domains.OSMAdminArea{
		ID: row.ID, Code: row.Code, Name: row.Name, AdminLevel: row.AdminLevel,
	}, nil
}

func (repository *OSMRepository) ListFeatures(
	ctx context.Context,
	filter domains.OSMFeatureFilter,
) ([]domains.OSMFeature, error) {
	rows, err := repository.querier.ListOSMFeatures(
		ctx,
		dbgen.ListOSMFeaturesParams{
			OsmTypeRules:      domains.OSMTypeRulesJSON(),
			ResultLimit:       filter.Limit,
			MinLongitude:      filter.BBox.MinLongitude,
			MinLatitude:       filter.BBox.MinLatitude,
			MaxLongitude:      filter.BBox.MaxLongitude,
			MaxLatitude:       filter.BBox.MaxLatitude,
			SimplifyTolerance: filter.Tolerance,
			FeatureTypes:      filter.FeatureTypes,
			AreaID:            filter.AreaID,
			BoundarySetID:     filter.BoundarySetID,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("list OSM features: %w", err)
	}

	features := make([]domains.OSMFeature, 0, len(rows))
	for _, row := range rows {
		geometry := json.RawMessage(row.GeometryJson)
		if !json.Valid(geometry) {
			return nil, fmt.Errorf("OSM feature %d contains invalid GeoJSON", row.ID)
		}
		features = append(features, domains.OSMFeature{
			ID:             row.ID,
			OSMType:        row.OsmType,
			OSMID:          row.OsmID,
			FeatureType:    domains.CanonicalOSMType(row.FeatureType, row.Subtype),
			Subtype:        row.Subtype,
			Name:           row.Name,
			SourceSnapshot: row.SourceSnapshot,
			Geometry:       geometry,
		})
	}
	return features, nil
}

func (repository *OSMRepository) GetFeatureByID(
	ctx context.Context,
	featureID int64,
) (domains.OSMFeatureDetail, error) {
	row, err := repository.querier.GetOSMFeatureByID(ctx, featureID)
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.OSMFeatureDetail{}, domains.ErrOSMFeatureNotFound
	}
	if err != nil {
		return domains.OSMFeatureDetail{}, fmt.Errorf("get OSM feature: %w", err)
	}

	geometry := json.RawMessage(row.GeometryJson)
	if !json.Valid(geometry) {
		return domains.OSMFeatureDetail{}, fmt.Errorf(
			"OSM feature %d contains invalid GeoJSON",
			row.ID,
		)
	}
	var rawTags map[string]any
	if err := json.Unmarshal([]byte(row.TagsJson), &rawTags); err != nil {
		return domains.OSMFeatureDetail{}, fmt.Errorf(
			"decode OSM feature %d tags: %w",
			row.ID,
			err,
		)
	}
	tags := make(map[string]string, len(rawTags))
	for key, value := range rawTags {
		if text, ok := value.(string); ok {
			tags[key] = text
		}
	}

	return domains.OSMFeatureDetail{
		OSMFeature: domains.OSMFeature{
			ID:             row.ID,
			OSMType:        row.OsmType,
			OSMID:          row.OsmID,
			FeatureType:    domains.CanonicalOSMType(row.FeatureType, row.Subtype),
			Subtype:        row.Subtype,
			Name:           row.Name,
			SourceSnapshot: row.SourceSnapshot,
			Geometry:       geometry,
		},
		Tags: tags,
	}, nil
}

func (repository *OSMRepository) GetSummaryByArea(
	ctx context.Context,
	boundarySetID int64,
	area domains.OSMAdminArea,
) (domains.OSMSummary, error) {
	rows, err := repository.querier.GetOSMSummaryByArea(
		ctx,
		dbgen.GetOSMSummaryByAreaParams{
			BoundarySetID: boundarySetID,
			AreaID:        area.ID,
			OsmTypeRules:  domains.OSMTypeRulesJSON(),
		},
	)
	if err != nil {
		return domains.OSMSummary{}, fmt.Errorf("get OSM area summary: %w", err)
	}

	result := domains.OSMSummary{
		AreaID: area.ID, AreaCode: area.Code, AreaName: area.Name,
		AdminLevel: area.AdminLevel,
		Items:      make([]domains.OSMSummaryItem, 0, len(rows)),
	}
	for _, row := range rows {
		item := domains.OSMSummaryItem{
			FeatureType:  row.FeatureType,
			FeatureCount: row.FeatureCount,
			SourceSnapshot: row.SourceSnapshot,
		}
		switch domains.OSMFeatureType(row.FeatureType) {
		case domains.OSMMajorRoad, domains.OSMRailway, domains.OSMWaterway,
			domains.OSMLocalRoad, domains.OSMAlley, domains.OSMServiceRoad, domains.OSMPath:
			length := row.LengthKm
			item.LengthKM = &length
		}
		if row.FeatureType == string(domains.OSMIndustrialArea) ||
			row.FeatureType == string(domains.OSMAirport) ||
			row.FeatureType == string(domains.OSMPort) ||
			row.FeatureType == string(domains.OSMWaterBody) ||
			row.FeatureType == string(domains.OSMWetland) ||
			row.FeatureType == string(domains.OSMBeach) ||
			row.FeatureType == string(domains.OSMProtectedArea) ||
			row.FeatureType == string(domains.OSMMineralSite) {
			area := row.AreaKm2
			item.AreaKM2 = &area
		}
		result.Items = append(result.Items, item)
	}
	if len(rows) > 0 {
		result.Snapshot = rows[0].SourceSnapshot
		for _, row := range rows[1:] {
			if row.SourceSnapshot != result.Snapshot {
				result.Snapshot = ""
				break
			}
		}
	}
	return result, nil
}
