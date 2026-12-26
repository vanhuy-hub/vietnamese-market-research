package handlers

import (
	"app/internal/dto/response"
	"app/internal/services"
	"app/internal/utils"
	"net/http"

	"github.com/gin-gonic/gin"
)

type MapSearchHandler struct { service *services.MapSearchService }

func NewMapSearchHandler(s *services.MapSearchService) *MapSearchHandler { return &MapSearchHandler{service:s} }

type mapSearchQuery struct {
	AreaID int64 `form:"area_id"`
	BoundaryCode string `form:"boundary_code" binding:"required"`
	Q string `form:"q"`
	FocusLat *float64 `form:"focus_lat"`
	FocusLon *float64 `form:"focus_lon"`
	TargetAreaID int64 `form:"target_area_id"`
	Token string `form:"token"`
}

func mapSearchReply(ctx *gin.Context, data any, err error) {
	ctx.Header("Cache-Control", "no-store")
	if logger, ok := ctx.Writer.(*utils.HttpResponseLogger); ok { logger.OmitBody() }
	if err != nil { _ = ctx.Error(err); ctx.Abort(); return }
	ctx.JSON(http.StatusOK, response.Success(data))
}

func mapSearchBind(ctx *gin.Context) (mapSearchQuery, bool) {
	var q mapSearchQuery
	if len(ctx.Request.URL.RawQuery) > 8192 || ctx.ShouldBindQuery(&q) != nil {
		mapSearchReply(ctx, nil, utils.NewAppError("VALIDATION_ERROR", "Tham số tìm kiếm không hợp lệ", 422, nil))
		return q, false
	}
	return q, true
}

func (h *MapSearchHandler) Suggestions(ctx *gin.Context) {
	q, ok := mapSearchBind(ctx); if !ok {return}
	data, err := h.service.Suggestions(ctx.Request.Context(), q.BoundaryCode, q.AreaID, q.Q, q.FocusLat, q.FocusLon, ctx.ClientIP())
	mapSearchReply(ctx,data,err)
}
func (h *MapSearchHandler) Resolve(ctx *gin.Context) {
	q, ok := mapSearchBind(ctx); if !ok {return}
	data, err := h.service.Resolve(ctx.Request.Context(), q.BoundaryCode, q.AreaID, q.TargetAreaID, q.Token, ctx.ClientIP())
	mapSearchReply(ctx,data,err)
}
