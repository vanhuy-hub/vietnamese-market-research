package routes

import (
	"app/internal/handlers"

	"github.com/gin-gonic/gin"
)

type GeographyRouter struct {
	handler *handlers.GeographyHandler
}

func NewGeographyRouter(
	handler *handlers.GeographyHandler,
) Router {
	return &GeographyRouter{
		handler: handler,
	}
}

func (router *GeographyRouter) Register(
	apiV1 *gin.RouterGroup,
) {
	// Danh sách phiên bản địa giới cho bộ chọn trước/sau sáp nhập.
	// Endpoint chỉ đọc; lựa chọn của người dùng được gửi lại bằng
	// query parameter boundary_code ở các geography API.
	apiV1.GET(
		"/boundary-sets",
		router.handler.ListBoundarySets,
	)

	// Tổng quan địa giới.
	apiV1.GET(
		"/geography/summary",
		router.handler.GetGeographySummary,
	)

	apiV1.GET(
		"/geography/province-boundaries",
		router.handler.GetProvinceBoundaryMap,
	)

	apiV1.GET("/geography/boundary-coverage", router.handler.GetBoundaryCoverage)
	apiV1.GET("/geography/osm-projection", router.handler.GetOSMProjection)
	apiV1.GET("/geography/osm-snapshots", router.handler.ListOSMSnapshots)

	// API tìm kiếm hiện tại vẫn được giữ nguyên.
	areaGroup := apiV1.Group("/areas")

	areaGroup.GET(
		"/search",
		router.handler.SearchAdminAreas,
	)

	areaGroup.GET(
		"/:id",
		router.handler.GetAdminAreaByID,
	)

	// API phục vụ hệ thống trang tỉnh -> xã/phường.
	provinceGroup := apiV1.Group("/provinces")

	provinceGroup.GET(
		"",
		router.handler.ListActiveProvinces,
	)

	provinceGroup.GET(
		"/:provinceCode",
		router.handler.GetActiveProvinceByCode,
	)

	provinceGroup.GET(
		"/:provinceCode/wards",
		router.handler.ListActiveWardsByProvinceCode,
	)

	// Đăng ký route tĩnh trước :wardCode để "map" không bị hiểu là mã xã.
	provinceGroup.GET(
		"/:provinceCode/wards/map",
		router.handler.ListWardBoundariesByProvinceCode,
	)

	provinceGroup.GET(
		"/:provinceCode/wards/:wardCode",
		router.handler.GetActiveWardByProvinceAndCode,
	)
}
