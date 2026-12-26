package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	dbgen "app/internal/platform/database/sqlc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const planningAreaBoundary = "vn_admin_2025_34"

type planningCoverageInput struct {
	AreaID int64 `json:"area_id" jsonschema:"ID tỉnh hoặc xã/phường đã được resolve_admin_area trả về; không tự đoán."`
	LayerID *int `json:"layer_id" jsonschema:"ID lớp 0 đến 8 từ list_planning_layers; chọn đúng một lớp."`
	BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Bộ địa giới vn_admin_2025_34."`
}

type planningProjectsInput struct {
	AreaID int64 `json:"area_id" jsonschema:"ID tỉnh hoặc xã/phường từ resolve_admin_area."`
	LayerID int `json:"layer_id" jsonschema:"7 là ranh giới đồ án chi tiết, 8 là ranh giới đồ án phân khu; chọn một lớp."`
	BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Bộ địa giới vn_admin_2025_34."`
	Query string `json:"query,omitempty" jsonschema:"Từ khóa tên đồ án hoặc số quyết định. Bỏ trống để liệt kê."`
	Limit int `json:"limit,omitempty" jsonschema:"Số bản ghi tối đa 30; mặc định 15."`
}

type planningAreaPayload struct {
	AreaID int64 `json:"area_id"`
	LayerID int `json:"layer_id"`
	BoundaryCode string `json:"boundary_code"`
	Query string `json:"query"`
	Limit int `json:"limit"`
}

func normalizePlanningArea(area int64, layer int, boundary string, query string, limit int) (planningAreaPayload, error) {
	boundary = strings.TrimSpace(boundary)
	if boundary == "" { boundary = planningAreaBoundary }
	query = strings.TrimSpace(query)
	if limit == 0 { limit = 15 }
	if area <= 0 || layer < 0 || layer > 8 || boundary != planningAreaBoundary || len(query) > 240 || limit < 1 || limit > 30 {
		return planningAreaPayload{}, errors.New("invalid planning area query")
	}
	return planningAreaPayload{AreaID:area, LayerID:layer, BoundaryCode:boundary, Query:query, Limit:limit}, nil
}

func registerPlanningAreaTools(server *mcp.Server, q *dbgen.Queries) {
	addRead(server, "list_planning_layers", "Liệt kê lớp quy hoạch Đà Nẵng, mã lớp 0–8, trạng thái dữ liệu và bản nhập mới nhất. Không phải kết luận quy hoạch hoặc hiệu lực dự án.", func(ctx context.Context, _ struct{}) (json.RawMessage,error) {
		out,err:=q.ListMCPPlanningLayers(ctx)
		return json.RawMessage(out),err
	})
	addRead(server, "get_planning_coverage", "Tra tổng quan bản chụp quy hoạch của toàn tỉnh/xã/phường theo đúng một lớp 0–8: phạm vi giao cắt, số đối tượng, diện tích phủ/tỷ lệ hoặc chiều dài (nếu có), nhóm đất. Dùng ID thật từ resolve_admin_area. Nếu thiếu bản nhập/tổng hợp/geometry, không suy ra bằng 0. Số liệu không xác nhận hiện trạng, hiệu lực hoặc tính đủ điều kiện đầu tư.", func(ctx context.Context, in planningCoverageInput) (json.RawMessage,error) {
		if in.LayerID==nil { return nil, errors.New("layer_id is required") }
		payload,err:=normalizePlanningArea(in.AreaID,*in.LayerID,in.BoundaryCode,"",30)
		if err!=nil { return nil,err }
		data,err:=json.Marshal(payload)
		if err!=nil { return nil,err }
		out,err:=q.QueryMCPPlanningCoverage(ctx,string(data))
		return json.RawMessage(out),err
	})
	addRead(server, "search_planning_projects", "Liệt kê hoặc tìm theo tên/số quyết định các ranh đồ án giao địa bàn, chọn lớp 7 chi tiết hoặc 8 phân khu. Dùng ID từ resolve_admin_area, mỗi lớp truy vấn riêng. Dữ liệu đồ án trong bản nhập không xác nhận đã phê duyệt hoặc còn hiệu lực pháp lý.", func(ctx context.Context, in planningProjectsInput) (json.RawMessage,error) {
		if in.LayerID!=7 && in.LayerID!=8 { return nil, errors.New("project layer must be 7 or 8") }
		payload,err:=normalizePlanningArea(in.AreaID,in.LayerID,in.BoundaryCode,in.Query,in.Limit)
		if err!=nil { return nil,err }
		data,err:=json.Marshal(payload)
		if err!=nil { return nil,err }
		out,err:=q.QueryMCPPlanningProjects(ctx,string(data))
		return json.RawMessage(out),err
	})
}
