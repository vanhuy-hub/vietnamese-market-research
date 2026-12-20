package handlers

import (
	"app/internal/domains"
	"app/internal/dto/request"
	"app/internal/dto/response"
	"app/internal/services"
	"app/internal/utils"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

type GeographyHandler struct {
	service *services.GeographyService
}

func NewGeographyHandler(
	service *services.GeographyService,
) *GeographyHandler {
	return &GeographyHandler{
		service: service,
	}
}

func (handler *GeographyHandler) SearchAdminAreas(
	ctx *gin.Context,
) {
	var searchRequest request.SearchAdminAreasRequest

	if err := ctx.ShouldBindQuery(&searchRequest); err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid search query",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"limit": {
						"Limit phải là một số nguyên",
					},
				},
			),
		)
		return
	}

	boundaryCode := searchRequest.BoundaryCode
	if date := ctx.Query("boundary_as_of"); date != "" {
		boundary, err := handler.service.ResolveBoundarySetAtDate(ctx.Request.Context(), date)
		if err != nil {
			handler.abortWithError(ctx, err)
			return
		}
		if boundaryCode != "" && boundaryCode != boundary.Code {
			handler.abortWithError(ctx, utils.NewAppError("BOUNDARY_DATE_MISMATCH", "Bộ địa giới không khớp ngày yêu cầu.", http.StatusUnprocessableEntity, nil))
			return
		}
		boundaryCode = boundary.Code
	}
	results, err := handler.service.SearchAdminAreas(
		ctx.Request.Context(),
		boundaryCode,
		domains.AdminAreaSearchFilter{
			Name:   searchRequest.Name,
			Limit:  searchRequest.Limit,
			Offset: searchRequest.Offset,
		},
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	items := make(
		[]response.AdminAreaSearchItem,
		0,
		len(results),
	)

	for _, result := range results {
		items = append(
			items,
			response.AdminAreaSearchItem{
				ID:         result.ID,
				Code:       result.Code,
				Name:       result.Name,
				FullName:   result.FullName,
				AdminLevel: result.AdminLevel,
				AdminType:  result.AdminType,
				ParentID:   result.ParentID,
				ParentCode: result.ParentCode,
				ParentName: result.ParentName,
			},
		)
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(items),
	)
}

func (handler *GeographyHandler) GetAdminAreaByID(
	ctx *gin.Context,
) {
	id, err := strconv.ParseInt(
		ctx.Param("id"),
		10,
		64,
	)
	if err != nil {
		handler.abortWithError(
			ctx,
			utils.NewAppError(
				"VALIDATION_ERROR",
				"Invalid admin area ID",
				http.StatusUnprocessableEntity,
				map[string][]string{
					"id": {
						"ID địa phương phải là số nguyên",
					},
				},
			),
		)
		return
	}

	result, err := handler.service.GetAdminAreaByID(
		ctx.Request.Context(),
		ctx.Query("boundary_code"),
		id,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(
			response.AdminAreaDetail{
				ID:         result.ID,
				Code:       result.Code,
				Name:       result.Name,
				FullName:   result.FullName,
				AdminLevel: result.AdminLevel,
				AdminType:  result.AdminType,

				ParentID:   result.ParentID,
				ParentCode: result.ParentCode,
				ParentName: result.ParentName,

				BoundarySetID: result.BoundarySetID,
				BoundaryCode:  result.BoundaryCode,
				BoundaryName:  result.BoundaryName,

				Center:   result.Center,
				BBox:     result.BBox,
				Geometry: result.Geometry,
			},
		),
	)
}

func (handler *GeographyHandler) abortWithError(
	ctx *gin.Context,
	err error,
) {
	_ = ctx.Error(err)
	ctx.Abort()
}

func (handler *GeographyHandler) GetGeographySummary(
	ctx *gin.Context,
) {
	result, err := handler.service.GetGeographySummary(
		ctx.Request.Context(),
		ctx.Query("boundary_code"),
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.GeographySummary{
			ProvinceCount:    result.ProvinceCount,
			CommuneCount:     result.CommuneCount,
			WardCount:        result.WardCount,
			SpecialZoneCount: result.SpecialZoneCount,
			TotalAreaCount:   result.TotalAreaCount,
		}),
	)
}

func (handler *GeographyHandler) ListActiveProvinces(
	ctx *gin.Context,
) {
	results, err := handler.service.ListProvinces(
		ctx.Request.Context(),
		ctx.Query("boundary_code"),
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	items := make(
		[]response.ProvinceSummary,
		0,
		len(results),
	)

	for _, result := range results {
		items = append(
			items,
			provinceSummaryResponse(result),
		)
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(items),
	)
}

func (handler *GeographyHandler) GetActiveProvinceByCode(
	ctx *gin.Context,
) {
	result, err := handler.service.GetProvinceByCode(
		ctx.Request.Context(),
		ctx.Query("boundary_code"),
		ctx.Param("provinceCode"),
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.ProvinceDetail{
			ProvinceSummary: provinceSummaryResponse(
				result.ProvinceSummary,
			),
			BoundarySetID: result.BoundarySetID,
			BoundaryCode:  result.BoundaryCode,
			BoundaryName:  result.BoundaryName,
			Center:        result.Center,
			BBox:          result.BBox,
			Geometry:      result.Geometry,
		}),
	)
}

func (handler *GeographyHandler) ListActiveWardsByProvinceCode(
	ctx *gin.Context,
) {
	results, err :=
		handler.service.ListWardsByProvinceCode(
			ctx.Request.Context(),
			ctx.Query("boundary_code"),
			ctx.Param("provinceCode"),
		)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	items := make(
		[]response.WardSummary,
		0,
		len(results),
	)

	for _, result := range results {
		items = append(
			items,
			wardSummaryResponse(result),
		)
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(items),
	)
}

func (handler *GeographyHandler) ListWardBoundariesByProvinceCode(
	ctx *gin.Context,
) {
	results, err := handler.service.ListWardBoundariesByProvinceCode(
		ctx.Request.Context(),
		ctx.Query("boundary_code"),
		ctx.Param("provinceCode"),
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	features := make([]response.WardBoundaryFeature, 0, len(results))
	for _, result := range results {
		features = append(features, response.WardBoundaryFeature{
			Type: "Feature",
			ID:   result.ID,
			Properties: response.WardBoundaryProperties{
				Code:      result.Code,
				Name:      result.Name,
				FullName:  result.FullName,
				AdminType: result.AdminType,
			},
			Geometry: result.Geometry,
		})
	}

	ctx.JSON(http.StatusOK, response.Success(
		response.WardBoundaryFeatureCollection{
			Type:     "FeatureCollection",
			Features: features,
		},
	))
}

func (handler *GeographyHandler) GetActiveWardByProvinceAndCode(
	ctx *gin.Context,
) {
	result, err :=
		handler.service.GetWardByProvinceAndCode(
			ctx.Request.Context(),
			ctx.Query("boundary_code"),
			ctx.Param("provinceCode"),
			ctx.Param("wardCode"),
		)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	ctx.JSON(
		http.StatusOK,
		response.Success(response.WardDetail{
			WardSummary: wardSummaryResponse(
				result.WardSummary,
			),
			BoundarySetID: result.BoundarySetID,
			BoundaryCode:  result.BoundaryCode,
			BoundaryName:  result.BoundaryName,
			Center:        result.Center,
			BBox:          result.BBox,
			Geometry:      result.Geometry,
			PopulationSnapshot: result.PopulationSnapshot,
		}),
	)
}

func provinceSummaryResponse(
	value domains.ProvinceSummary,
) response.ProvinceSummary {
	return response.ProvinceSummary{
		ID:               value.ID,
		Code:             value.Code,
		Name:             value.Name,
		FullName:         value.FullName,
		AdminLevel:       value.AdminLevel,
		AdminType:        value.AdminType,
		AreaSquareKM:     value.AreaSquareKM,
		PostalCodePrefix: value.PostalCodePrefix,
		CommuneCount:     value.CommuneCount,
		WardCount:        value.WardCount,
		TownshipCount:    value.TownshipCount,
		SpecialZoneCount: value.SpecialZoneCount,
		TotalChildren:    value.TotalChildren,
	}
}

func wardSummaryResponse(
	value domains.WardSummary,
) response.WardSummary {
	return response.WardSummary{
		ID:           value.ID,
		Code:         value.Code,
		Name:         value.Name,
		FullName:     value.FullName,
		AdminLevel:   value.AdminLevel,
		AdminType:    value.AdminType,
		ParentID:     value.ParentID,
		ParentCode:   value.ParentCode,
		ParentName:   value.ParentName,
		AreaSquareKM: value.AreaSquareKM,
		PostalCode:   value.PostalCode,
		ComparisonMetrics: value.ComparisonMetrics,
	}
}

// ListBoundarySets trả các phiên bản địa giới để frontend cho phép người dùng
// lựa chọn độc lập mà không thay đổi is_active toàn hệ thống.
func (handler *GeographyHandler) ListBoundarySets(
	ctx *gin.Context,
) {
	results, err := handler.service.ListBoundarySets(
		ctx.Request.Context(),
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	items := make([]response.BoundarySet, 0, len(results))
	for _, result := range results {
		items = append(items, response.BoundarySet{
			ID:             result.ID,
			Code:           result.Code,
			Name:           result.Name,
			SourceName:     result.SourceName,
			SourceURL:      result.SourceURL,
			EffectiveFrom:  result.EffectiveFrom,
			EffectiveTo:    result.EffectiveTo,
			SRID:           result.SRID,
			IsActive:       result.IsActive,
			ProvinceCount:  result.ProvinceCount,
			ChildAreaCount: result.ChildAreaCount,
			TotalAreaCount: result.TotalAreaCount,
		})
	}

	ctx.JSON(http.StatusOK, response.Success(items))
}

func (handler *GeographyHandler) GetProvinceBoundaryMap(ctx *gin.Context) {
	layer, err := handler.service.GetProvinceBoundaryMap(
		ctx.Request.Context(),
		ctx.Query("boundary_code"),
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, response.Success(json.RawMessage(layer)))
}
