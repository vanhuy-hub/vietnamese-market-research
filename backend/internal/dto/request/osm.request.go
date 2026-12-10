package request

type ListOSMFeaturesRequest struct {
	BBox         string `form:"bbox" binding:"required,max=120"`
	Zoom         int    `form:"zoom" binding:"required,gte=3,lte=18"`
	Types        string `form:"types" binding:"omitempty,max=240"`
	AreaID       int64  `form:"area_id" binding:"omitempty,gte=1"`
	BoundaryCode string `form:"boundary_code" binding:"omitempty,max=100"`
	Limit        int32  `form:"limit,default=2000" binding:"gte=1,lte=2500"`
}

type GetOSMSummaryRequest struct {
	AreaID       int64  `form:"area_id" binding:"required,gt=0"`
	BoundaryCode string `form:"boundary_code" binding:"omitempty,max=100"`
}
