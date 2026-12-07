package request

type GetAreaIndicatorsRequest struct {
	Year int16 `form:"year" binding:"required,gte=1800,lte=2200"`
}

type GetIndicatorSeriesRequest struct {
	FromYear int16 `form:"from_year" binding:"required,gte=1800,lte=2200"`
	ToYear   int16 `form:"to_year" binding:"required,gte=1800,lte=2200"`
}

type ListAvailableIndicatorsRequest struct {
	Domain string `form:"domain" binding:"omitempty,max=100"`
	AreaID int64  `form:"area_id" binding:"required,gt=0"`
}

type GetMarketMapLayerRequest struct {
	Year         int16  `form:"year" binding:"required,gte=1800,lte=2200"`
	BoundaryCode string `form:"boundary_code" binding:"required,max=100"`
}

type ListMarketRankingsRequest struct {
	Year         int16  `form:"year" binding:"required,gte=1800,lte=2200"`
	BoundaryCode string `form:"boundary_code" binding:"required,max=100"`
	Order        string `form:"order" binding:"omitempty,oneof=asc desc"`
	Limit        int32  `form:"limit,default=20" binding:"gte=1,lte=100"`
	Offset       int32  `form:"offset,default=0" binding:"gte=0"`
}

type ScreeningCriterionRequest struct {
	IndicatorCode string  `json:"indicator_code" binding:"required,max=100"`
	Operator      string  `json:"operator" binding:"required,oneof=gte lte gt lt eq"`
	Value         float64 `json:"value"`
}

type ScreeningSortRequest struct {
	IndicatorCode string `json:"indicator_code" binding:"required,max=100"`
	Direction     string `json:"direction" binding:"omitempty,oneof=asc desc"`
}

type ScreenMarketAreasRequest struct {
	BoundaryCode string                      `json:"boundary_code" binding:"required,max=100"`
	Year         int16                       `json:"year" binding:"required,gte=1800,lte=2200"`
	Criteria     []ScreeningCriterionRequest `json:"criteria" binding:"required,min=1,max=10,dive"`
	Sort         ScreeningSortRequest        `json:"sort" binding:"required"`
	Limit        int32                       `json:"limit" binding:"omitempty,gte=1,lte=100"`
	Offset       int32                       `json:"offset" binding:"omitempty,gte=0"`
}

type GetMarketHighlightsRequest struct {
	Year int16 `form:"year" binding:"required,gte=1800,lte=2200"`
}
