package handlers

import (
	"app/internal/dto/request"
	"app/internal/dto/response"
	"app/internal/services"
	"app/internal/utils"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

type OSMHandler struct {
	service *services.OSMService
}

func NewOSMHandler(service *services.OSMService) *OSMHandler {
	return &OSMHandler{service: service}
}

func (handler *OSMHandler) ListLayers(ctx *gin.Context) {
	layers := handler.service.ListLayers()
	items := make([]response.OSMLayerDefinition, 0, len(layers))
	for _, layer := range layers {
		items = append(items, response.OSMLayerDefinition{
			Code:           string(layer.Code),
			Group:          layer.Group,
			Name:           layer.Name,
			Geometry:       layer.Geometry,
			Measurement:    layer.Measurement,
			Color:          layer.Color,
			MinimumZoom:    layer.MinimumZoom,
			DefaultVisible: layer.DefaultVisible,
		})
	}
	ctx.JSON(http.StatusOK, response.Success(items))
}

func (handler *OSMHandler) ListFeatures(ctx *gin.Context) {
	var query request.ListOSMFeaturesRequest
	if err := ctx.ShouldBindQuery(&query); err != nil {
		handler.abortValidation(ctx, "Invalid OSM feature query")
		return
	}
	types := strings.FieldsFunc(query.Types, func(character rune) bool {
		return character == ','
	})
	result, err := handler.service.ListFeatures(
		ctx.Request.Context(),
		services.ListOSMFeaturesInput{
			BoundaryCode: query.BoundaryCode,
			AreaID:       query.AreaID,
			BBox:         query.BBox,
			Zoom:         query.Zoom,
			FeatureTypes: types,
			Limit:        query.Limit,
		},
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}

	features := make([]response.OSMGeoJSONFeature, 0, len(result.Features))
	for _, feature := range result.Features {
		features = append(features, response.OSMGeoJSONFeature{
			Type:     "Feature",
			ID:       feature.ID,
			Geometry: feature.Geometry,
			Properties: response.OSMFeatureProperties{
				FeatureType: feature.FeatureType,
				Subtype:     feature.Subtype,
				Name:        feature.Name,
				OSMType:     feature.OSMType,
				OSMID:       feature.OSMID,
			},
		})
	}
	ctx.Header("Cache-Control", "public, max-age=300")
	if logger, ok := ctx.Writer.(*utils.HttpResponseLogger); ok {
		logger.OmitBody()
	}
	ctx.JSON(http.StatusOK, response.Success(response.OSMFeatureCollection{
		Type:     "FeatureCollection",
		Features: features,
		Meta: response.OSMFeatureCollectionMeta{
			Count:          result.Count,
			Truncated:      result.Truncated,
			SourceSnapshot: result.SourceSnapshot,
			VisibleTypes:   result.VisibleTypes,
			Attribution:    services.OSMAttribution,
		},
	}))
}

func (handler *OSMHandler) GetFeatureByID(ctx *gin.Context) {
	featureID, err := strconv.ParseInt(ctx.Param("featureID"), 10, 64)
	if err != nil {
		handler.abortValidation(ctx, "Invalid OSM feature ID")
		return
	}
	feature, err := handler.service.GetFeatureByID(
		ctx.Request.Context(),
		featureID,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}
	ctx.Header("Cache-Control", "public, max-age=300")
	ctx.JSON(http.StatusOK, response.Success(response.OSMFeatureDetail{
		ID:             feature.ID,
		OSMType:        feature.OSMType,
		OSMID:          feature.OSMID,
		FeatureType:    feature.FeatureType,
		Subtype:        feature.Subtype,
		Name:           feature.Name,
		Tags:           feature.Tags,
		Geometry:       feature.Geometry,
		SourceSnapshot: feature.SourceSnapshot,
		OSMURL:         osmObjectURL(feature.OSMType, feature.OSMID),
	}))
}

func (handler *OSMHandler) GetSummary(ctx *gin.Context) {
	var query request.GetOSMSummaryRequest
	if err := ctx.ShouldBindQuery(&query); err != nil {
		handler.abortValidation(ctx, "Invalid OSM summary query")
		return
	}
	result, err := handler.service.GetSummary(
		ctx.Request.Context(),
		query.BoundaryCode,
		query.AreaID,
	)
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}
	items := make([]response.OSMSummaryItem, 0, len(result.Items))
	for _, item := range result.Items {
		items = append(items, response.OSMSummaryItem{
			FeatureType:  item.FeatureType,
			FeatureCount: item.FeatureCount,
			LengthKM:     item.LengthKM,
			AreaKM2:      item.AreaKM2,
		})
	}
	ctx.Header("Cache-Control", "public, max-age=300")
	ctx.JSON(http.StatusOK, response.Success(response.OSMSummary{
		AreaID: result.AreaID, AreaCode: result.AreaCode,
		AreaName: result.AreaName, AdminLevel: result.AdminLevel,
		Items: items, Snapshot: result.Snapshot,
		Attribution: services.OSMAttribution,
	}))
}

func (handler *OSMHandler) abortValidation(ctx *gin.Context, message string) {
	handler.abortWithError(ctx, utils.NewAppError(
		"VALIDATION_ERROR",
		message,
		http.StatusUnprocessableEntity,
		nil,
	))
}

func (handler *OSMHandler) abortWithError(ctx *gin.Context, err error) {
	_ = ctx.Error(err)
	ctx.Abort()
}

func osmObjectURL(osmType string, osmID int64) string {
	objectType := map[string]string{"n": "node", "w": "way", "r": "relation"}[osmType]
	if objectType == "" {
		return ""
	}
	return fmt.Sprintf("https://www.openstreetmap.org/%s/%d", objectType, osmID)
}
