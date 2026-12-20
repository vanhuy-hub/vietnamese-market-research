package handlers

import (
    "app/internal/dto/response"
    "app/internal/services"
    "app/internal/utils"
    "net/http"

    "github.com/gin-gonic/gin"
)

type EnterpriseHandler struct { service *services.EnterpriseService }

func NewEnterpriseHandler(service *services.EnterpriseService) *EnterpriseHandler {
    return &EnterpriseHandler{service: service}
}

func (h *EnterpriseHandler) ListDirectory(ctx *gin.Context) {
    var input struct {
        AreaID int64 `form:"area_id" binding:"required,gt=0"`
        BoundaryCode string `form:"boundary_code" binding:"required"`
        Limit int32 `form:"limit"`
    }
    if err := ctx.ShouldBindQuery(&input); err != nil {
        _ = ctx.Error(utils.NewAppError("VALIDATION_ERROR", "Invalid enterprise directory query", http.StatusUnprocessableEntity, nil))
        ctx.Abort()
        return
    }
    result, err := h.service.ListDirectory(ctx.Request.Context(), input.AreaID, input.BoundaryCode, input.Limit)
    if err != nil {
        _ = ctx.Error(err)
        ctx.Abort()
        return
    }
    items := make([]response.EnterpriseLocation, 0, len(result.Locations))
    for _, item := range result.Locations {
        items = append(items, response.EnterpriseLocation(item))
    }
    if logger, ok := ctx.Writer.(*utils.HttpResponseLogger); ok { logger.OmitBody() }
    ctx.JSON(http.StatusOK, response.Success(response.EnterpriseDirectory{Locations: items, Truncated: result.Truncated}))
}
