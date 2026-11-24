package request

type SearchAdminAreasRequest struct {
	BoundaryCode string `form:"boundary_code"`
	Name         string `form:"name"`
	Offset       int32  `form:"offset"`
	Limit        int32  `form:"limit"`
}
