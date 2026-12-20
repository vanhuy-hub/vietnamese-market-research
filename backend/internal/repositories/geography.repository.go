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

type GeographyRepository struct {
	querier dbgen.Querier
}

func NewSQLCGeographyRepository(
	databasePool *pgxpool.Pool,
) *GeographyRepository {
	return &GeographyRepository{
		querier: dbgen.New(databasePool),
	}
}

func (repository *GeographyRepository) SearchAdminAreas(
	ctx context.Context,
	filter domains.AdminAreaSearchFilter,
) ([]domains.AdminAreaSearchResult, error) {
	rows, err := repository.querier.SearchAdminAreas(
		ctx,
		dbgen.SearchAdminAreasParams{
			BoundarySetID: filter.BoundarySetID,
			SearchName:    filter.Name,
			ResultLimit:   filter.Limit,
			ResultOffset:  filter.Offset,
		},
	)
	if err != nil {
		return nil, fmt.Errorf(
			"search admin areas: %w",
			err,
		)
	}

	results := make(
		[]domains.AdminAreaSearchResult,
		0,
		len(rows),
	)

	for _, row := range rows {
		results = append(
			results,
			domains.AdminAreaSearchResult{
				ID:         row.ID,
				Code:       row.Code,
				Name:       row.Name,
				FullName:   row.FullName,
				AdminLevel: row.AdminLevel,
				AdminType:  row.AdminType,
				ParentID:   row.ParentID,
				ParentCode: row.ParentCode,
				ParentName: row.ParentName,
			},
		)
	}

	return results, nil
}

func (repository *GeographyRepository) GetAdminAreaByID(
	ctx context.Context,
	boundarySetID int64,
	id int64,
) (domains.AdminAreaDetail, error) {
	row, err := repository.querier.GetAdminAreaByID(
		ctx,
		dbgen.GetAdminAreaByIDParams{
			BoundarySetID: boundarySetID,
			ID:            id,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.AdminAreaDetail{},
			domains.ErrAdminAreaNotFound
	}
	if err != nil {
		return domains.AdminAreaDetail{}, fmt.Errorf(
			"get admin area by ID: %w",
			err,
		)
	}

	geometry := json.RawMessage(row.GeometryJson)

	if !json.Valid(geometry) {
		return domains.AdminAreaDetail{}, fmt.Errorf(
			"admin area %d contains invalid GeoJSON",
			id,
		)
	}

	return domains.AdminAreaDetail{
		ID:         row.ID,
		Code:       row.Code,
		Name:       row.Name,
		FullName:   row.FullName,
		AdminLevel: row.AdminLevel,
		AdminType:  row.AdminType,

		ParentID:   row.ParentID,
		ParentCode: row.ParentCode,
		ParentName: row.ParentName,

		BoundarySetID: row.BoundarySetID,
		BoundaryCode:  row.BoundaryCode,
		BoundaryName:  row.BoundaryName,

		Center: [2]float64{
			row.CenterLng,
			row.CenterLat,
		},

		BBox: [4]float64{
			row.MinLng,
			row.MinLat,
			row.MaxLng,
			row.MaxLat,
		},

		Geometry: geometry,
	}, nil
}

func (repository *GeographyRepository) GetGeographySummary(
	ctx context.Context,
	boundarySetID int64,
) (domains.GeographySummary, error) {
	row, err := repository.querier.GetGeographySummaryByBoundarySet(
		ctx,
		boundarySetID,
	)
	if err != nil {
		return domains.GeographySummary{}, fmt.Errorf(
			"query geography summary: %w",
			err,
		)
	}

	return domains.GeographySummary{
		ProvinceCount:    row.ProvinceCount,
		CommuneCount:     row.CommuneCount,
		WardCount:        row.WardCount,
		SpecialZoneCount: row.SpecialZoneCount,
		TotalAreaCount:   row.TotalAreaCount,
	}, nil
}

func (repository *GeographyRepository) ListProvinces(
	ctx context.Context,
	boundarySetID int64,
) ([]domains.ProvinceSummary, error) {
	rows, err := repository.querier.ListProvincesByBoundarySet(
		ctx,
		boundarySetID,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"query active provinces: %w",
			err,
		)
	}

	results := make(
		[]domains.ProvinceSummary,
		0,
		len(rows),
	)

	for _, row := range rows {
		results = append(
			results,
			provinceSummaryFromListRow(row),
		)
	}

	return results, nil
}

func (repository *GeographyRepository) GetProvinceByCode(
	ctx context.Context,
	boundarySetID int64,
	provinceCode string,
) (domains.ProvinceDetail, error) {
	row, err := repository.querier.GetProvinceByBoundarySetAndCode(
		ctx,
		dbgen.GetProvinceByBoundarySetAndCodeParams{
			BoundarySetID: boundarySetID,
			ProvinceCode:  provinceCode,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.ProvinceDetail{},
			domains.ErrAdminAreaNotFound
	}
	if err != nil {
		return domains.ProvinceDetail{}, fmt.Errorf(
			"query active province by code: %w",
			err,
		)
	}

	geometry, err := validGeoJSON(
		row.GeometryJson,
		"province",
		provinceCode,
	)
	if err != nil {
		return domains.ProvinceDetail{}, err
	}

	return domains.ProvinceDetail{
		ProvinceSummary: domains.ProvinceSummary{
			ID:               row.ID,
			Code:             row.Code,
			Name:             row.Name,
			FullName:         row.FullName,
			AdminLevel:       row.AdminLevel,
			AdminType:        row.AdminType,
			AreaSquareKM:     positiveFloatPointer(row.AreaKm2),
			PostalCodePrefix: nonBlankStringPointer(row.PostalCodePrefix),
			CommuneCount:     row.CommuneCount,
			WardCount:        row.WardCount,
			TownshipCount:    row.TownshipCount,
			SpecialZoneCount: row.SpecialZoneCount,
			TotalChildren:    row.TotalChildren,
		},

		BoundarySetID: row.BoundarySetID,
		BoundaryCode:  row.BoundaryCode,
		BoundaryName:  row.BoundaryName,

		Center: [2]float64{
			row.CenterLng,
			row.CenterLat,
		},

		BBox: [4]float64{
			row.MinLng,
			row.MinLat,
			row.MaxLng,
			row.MaxLat,
		},

		Geometry: geometry,
	}, nil
}

func (repository *GeographyRepository) ProvinceExists(
	ctx context.Context,
	boundarySetID int64,
	provinceCode string,
) (bool, error) {
	exists, err := repository.querier.ProvinceExistsInBoundarySet(
		ctx,
		dbgen.ProvinceExistsInBoundarySetParams{
			BoundarySetID: boundarySetID,
			ProvinceCode:  provinceCode,
		},
	)
	if err != nil {
		return false, fmt.Errorf(
			"query active province existence: %w",
			err,
		)
	}

	return exists, nil
}

func (repository *GeographyRepository) ListWardsByProvinceCode(
	ctx context.Context,
	boundarySetID int64,
	provinceCode string,
) ([]domains.WardSummary, error) {
	rows, err := repository.querier.ListWardsByBoundarySetAndProvinceCode(
		ctx,
		dbgen.ListWardsByBoundarySetAndProvinceCodeParams{
			BoundarySetID: boundarySetID,
			ProvinceCode:  provinceCode,
		},
	)
	if err != nil {
		return nil, fmt.Errorf(
			"query active wards by province: %w",
			err,
		)
	}

	results := make(
		[]domains.WardSummary,
		0,
		len(rows),
	)

	for _, row := range rows {
		results = append(results, domains.WardSummary{
			ID:         row.ID,
			Code:       row.Code,
			Name:       row.Name,
			FullName:   row.FullName,
			AdminLevel: row.AdminLevel,
			AdminType:  row.AdminType,

			ParentID:   row.ParentID,
			ParentCode: row.ParentCode,
			ParentName: row.ParentName,

			AreaSquareKM: positiveFloatPointer(row.AreaKm2),
			PostalCode:   nonBlankStringPointer(row.PostalCode),
			ComparisonMetrics: json.RawMessage(row.ComparisonMetricsJson),
		})
	}

	return results, nil
}

func (repository *GeographyRepository) ListWardBoundariesByProvinceCode(
	ctx context.Context,
	boundarySetID int64,
	provinceCode string,
) ([]domains.WardBoundary, error) {
	rows, err := repository.querier.ListWardBoundariesByBoundarySetAndProvinceCode(
		ctx,
		dbgen.ListWardBoundariesByBoundarySetAndProvinceCodeParams{
			BoundarySetID: boundarySetID,
			ProvinceCode:  provinceCode,
		},
	)
	if err != nil {
		return nil, fmt.Errorf("query ward boundaries by province: %w", err)
	}

	results := make([]domains.WardBoundary, 0, len(rows))
	for _, row := range rows {
		geometry, geometryErr := validGeoJSON(row.GeometryJson, "ward", row.Code)
		if geometryErr != nil {
			return nil, geometryErr
		}

		results = append(results, domains.WardBoundary{
			ID:        row.ID,
			Code:      row.Code,
			Name:      row.Name,
			FullName:  row.FullName,
			AdminType: row.AdminType,
			Geometry:  geometry,
		})
	}

	return results, nil
}

func (repository *GeographyRepository) GetWardByProvinceAndCode(
	ctx context.Context,
	boundarySetID int64,
	provinceCode string,
	wardCode string,
) (domains.WardDetail, error) {
	row, err := repository.querier.GetWardByBoundarySetProvinceAndCode(
		ctx,
		dbgen.GetWardByBoundarySetProvinceAndCodeParams{
			BoundarySetID: boundarySetID,
			ProvinceCode:  provinceCode,
			WardCode:      wardCode,
		},
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.WardDetail{},
			domains.ErrAdminAreaNotFound
	}
	if err != nil {
		return domains.WardDetail{}, fmt.Errorf(
			"query active ward by province and code: %w",
			err,
		)
	}

	geometry, err := validGeoJSON(
		row.GeometryJson,
		"ward",
		wardCode,
	)
	if err != nil {
		return domains.WardDetail{}, err
	}

	return domains.WardDetail{
		WardSummary: domains.WardSummary{
			ID:         row.ID,
			Code:       row.Code,
			Name:       row.Name,
			FullName:   row.FullName,
			AdminLevel: row.AdminLevel,
			AdminType:  row.AdminType,

			ParentID:   row.ParentID,
			ParentCode: row.ParentCode,
			ParentName: row.ParentName,

			AreaSquareKM: positiveFloatPointer(row.AreaKm2),
			PostalCode:   nonBlankStringPointer(row.PostalCode),
		},

		BoundarySetID: row.BoundarySetID,
		BoundaryCode:  row.BoundaryCode,
		BoundaryName:  row.BoundaryName,

		Center: [2]float64{
			row.CenterLng,
			row.CenterLat,
		},

		BBox: [4]float64{
			row.MinLng,
			row.MinLat,
			row.MaxLng,
			row.MaxLat,
		},

		Geometry: geometry,
		PopulationSnapshot: json.RawMessage(row.PopulationSnapshotJson),
	}, nil
}

// ResolveBoundarySet biến boundary_code public thành khóa nội bộ. Chuỗi rỗng
// được SQL hiểu là yêu cầu dùng boundary set mặc định đang active.
func (repository *GeographyRepository) ResolveBoundarySet(
	ctx context.Context,
	boundaryCode string,
) (domains.BoundarySet, error) {
	row, err := repository.querier.ResolveBoundarySet(
		ctx,
		boundaryCode,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return domains.BoundarySet{}, domains.ErrBoundarySetNotFound
	}
	if err != nil {
		return domains.BoundarySet{}, fmt.Errorf(
			"resolve boundary set: %w",
			err,
		)
	}

	return domains.BoundarySet{
		ID:       row.ID,
		Code:     row.Code,
		Name:     row.Name,
		IsActive: row.IsActive,
	}, nil
}

// ListBoundarySets trả metadata và số lượng đơn vị hành chính của từng phiên
// bản để frontend hiển thị bộ chọn trước/sau sáp nhập.
func (repository *GeographyRepository) ListBoundarySets(
	ctx context.Context,
) ([]domains.BoundarySet, error) {
	rows, err := repository.querier.ListBoundarySets(ctx)
	if err != nil {
		return nil, fmt.Errorf("list boundary sets: %w", err)
	}

	results := make([]domains.BoundarySet, 0, len(rows))
	for _, row := range rows {
		results = append(results, domains.BoundarySet{
			ID:             row.ID,
			Code:           row.Code,
			Name:           row.Name,
			SourceName:     row.SourceName,
			SourceURL:      row.SourceUrl,
			EffectiveFrom:  row.EffectiveFrom,
			EffectiveTo:    row.EffectiveTo,
			SRID:           row.Srid,
			IsActive:       row.IsActive,
			ProvinceCount:  row.ProvinceCount,
			ChildAreaCount: row.ChildAreaCount,
			TotalAreaCount: row.TotalAreaCount,
		})
	}

	return results, nil
}

func provinceSummaryFromListRow(
	row dbgen.ListProvincesByBoundarySetRow,
) domains.ProvinceSummary {
	return domains.ProvinceSummary{
		ID:               row.ID,
		Code:             row.Code,
		Name:             row.Name,
		FullName:         row.FullName,
		AdminLevel:       row.AdminLevel,
		AdminType:        row.AdminType,
		AreaSquareKM:     positiveFloatPointer(row.AreaKm2),
		PostalCodePrefix: nonBlankStringPointer(row.PostalCodePrefix),
		CommuneCount:     row.CommuneCount,
		WardCount:        row.WardCount,
		TownshipCount:    row.TownshipCount,
		SpecialZoneCount: row.SpecialZoneCount,
		TotalChildren:    row.TotalChildren,
	}
}

// Diện tích 0 trong query đại diện cho source_properties không có areaKm2.
// API chuyển giá trị đó thành null.
func positiveFloatPointer(value float64) *float64 {
	if value <= 0 {
		return nil
	}

	return &value
}

func nonBlankStringPointer(value string) *string {
	if value == "" {
		return nil
	}

	return &value
}

func validGeoJSON(
	value string,
	areaType string,
	areaCode string,
) (json.RawMessage, error) {
	geometry := json.RawMessage(value)

	if !json.Valid(geometry) {
		return nil, fmt.Errorf(
			"%s %s contains invalid GeoJSON",
			areaType,
			areaCode,
		)
	}

	return geometry, nil
}

// GetProvinceBoundaryMap tải toàn bộ lớp cấp tỉnh trong một truy vấn.
func (repository *GeographyRepository) GetProvinceBoundaryMap(
	ctx context.Context,
	boundarySetID int64,
) (string, error) {
	return repository.querier.GetProvinceBoundaryMap(ctx, boundarySetID)
}
