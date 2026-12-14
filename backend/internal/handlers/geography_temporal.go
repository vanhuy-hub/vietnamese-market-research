package handlers

import (
	"app/internal/dto/response"
	"app/internal/utils"
	"net/http"
	"strconv"

	"github.com/gin-gonic/gin"
)

func (handler *GeographyHandler) GetBoundaryCoverage(ctx *gin.Context) {
	raw := ctx.DefaultQuery("admin_level", "1")
	level, err := strconv.ParseInt(raw, 10, 16)
	if err != nil {
		handler.abortWithError(ctx, utils.NewAppError("VALIDATION_ERROR", "admin_level phải là số nguyên.", http.StatusUnprocessableEntity, nil))
		return
	}
	result, err := handler.service.GetBoundaryCoverage(ctx.Request.Context(), ctx.Query("boundary_code"), int16(level))
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, response.Success(result))
}

func (handler *GeographyHandler) GetOSMProjection(ctx *gin.Context) {
	result, err := handler.service.GetOSMProjection(ctx.Request.Context(), ctx.Query("boundary_code"))
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, response.Success(result))
}

func (handler *GeographyHandler) ListOSMSnapshots(ctx *gin.Context) {
	result, err := handler.service.ListOSMSnapshots(ctx.Request.Context(), ctx.Query("boundary_code"))
	if err != nil {
		handler.abortWithError(ctx, err)
		return
	}
	ctx.JSON(http.StatusOK, response.Success(result))
}
