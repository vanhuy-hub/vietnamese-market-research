package handlers

import (
	"app/internal/dto/response"
	"app/internal/services"
	"app/internal/utils"
	"net/http"
	"strconv"
	"github.com/gin-gonic/gin"
)

type PlanningHandler struct { service *services.PlanningService }

func NewPlanningHandler(s *services.PlanningService) *PlanningHandler {return &PlanningHandler{service:s}}

type planningMapQuery struct {
	AreaID int64 `form:"area_id" binding:"required,gt=0"`
	BoundaryCode string `form:"boundary_code" binding:"required"`
	RunID int64 `form:"run_id"`
	BBox string `form:"bbox"`
	Zoom int `form:"zoom"`
}

func planningReply(ctx *gin.Context, data any, err error) {
	if err!=nil { _=ctx.Error(err);ctx.Abort();return }
	ctx.Header("Cache-Control","public, max-age=60")
	if logger,ok:=ctx.Writer.(*utils.HttpResponseLogger);ok {logger.OmitBody()}
	ctx.JSON(http.StatusOK,response.Success(data))
}

func planningBind(ctx *gin.Context) (planningMapQuery,bool) {
	var q planningMapQuery
	if err:=ctx.ShouldBindQuery(&q);err!=nil {
		planningReply(ctx,nil,utils.NewAppError("VALIDATION_ERROR","Tham số quy hoạch không hợp lệ",422,nil))
		return q,false
	}
	return q,true
}

func (h *PlanningHandler) Layers(ctx *gin.Context) {
	q,ok:=planningBind(ctx);if !ok{return}
	data,err:=h.service.Layers(ctx.Request.Context(),q.AreaID,q.BoundaryCode)
	planningReply(ctx,data,err)
}

func (h *PlanningHandler) Features(ctx *gin.Context) {
	q,ok:=planningBind(ctx);if !ok{return}
	data,err:=h.service.Features(ctx.Request.Context(),q.AreaID,q.RunID,q.BoundaryCode,q.BBox,q.Zoom)
	planningReply(ctx,data,err)
}

func (h *PlanningHandler) Feature(ctx *gin.Context) {
	q,ok:=planningBind(ctx);if !ok{return}
	id,err:=strconv.ParseInt(ctx.Param("featureID"),10,64)
	if err!=nil || id<=0 {planningReply(ctx,nil,utils.NewAppError("VALIDATION_ERROR","ID không hợp lệ",422,nil));return}
	data,err:=h.service.Feature(ctx.Request.Context(),q.AreaID,q.RunID,id,q.BoundaryCode)
	planningReply(ctx,data,err)
}

func (h *PlanningHandler) Coverage(ctx *gin.Context) {
	q, ok := planningBind(ctx)
	if !ok { return }
	data, err := h.service.Coverage(ctx.Request.Context(), q.AreaID, q.RunID, q.BoundaryCode)
	planningReply(ctx, data, err)
}
