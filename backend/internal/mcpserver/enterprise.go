package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"regexp"
	"strings"

	dbgen "app/internal/platform/database/sqlc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

const enterpriseBoundary = "vn_admin_2025_34"

var enterpriseSourceCode = regexp.MustCompile(`^[a-z][a-z0-9_]{0,63}$`)

type enterpriseSearchInput struct {
	Source string `json:"source,omitempty" jsonschema:"Mã danh mục lấy từ list_enterprise_catalogs, hoặc all (mặc định, không trùng doanh nghiệp). Không tự đoán mã."`
	Query string `json:"query,omitempty" jsonschema:"Tên doanh nghiệp hoặc mã số thuế, không gửi cả câu hỏi"`
	Industry string `json:"industry,omitempty" jsonschema:"Mã ngành hoặc cụm ngành như dệt may, cơ khí"`
	AreaID int64 `json:"area_id,omitempty" jsonschema:"ID xã/phường hoặc thành phố từ resolve_admin_area. Bỏ trống nếu tra toàn danh mục Đà Nẵng"`
	BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Bộ địa giới khớp với area_id; mặc định vn_admin_2025_34"`
	Limit int `json:"limit,omitempty" jsonschema:"Số hồ sơ tối đa 20; mặc định 10"`
}

type enterpriseDetailInput struct {
	Source string `json:"source,omitempty" jsonschema:"Mã danh mục lấy từ list_enterprise_catalogs, hoặc all (mặc định, không trùng doanh nghiệp). Không tự đoán mã."`
	EnterpriseID int64 `json:"enterprise_id" jsonschema:"ID doanh nghiệp từ search_enterprises; không dùng area_id hay mã số thuế làm ID"`
}

type enterpriseStatsInput struct {
	Source string `json:"source,omitempty" jsonschema:"Mã danh mục lấy từ list_enterprise_catalogs, hoặc all (mặc định, không trùng doanh nghiệp). Không tự đoán mã."`
	Industry string `json:"industry,omitempty" jsonschema:"Mã ngành hoặc cụm ngành; bỏ trống để thống kê mọi nhóm trong kho"`
	AreaID int64 `json:"area_id,omitempty" jsonschema:"ID từ resolve_admin_area, bỏ trống cho toàn danh mục Đà Nẵng"`
	BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Bộ địa giới khớp với area_id; mặc định vn_admin_2025_34"`
}

type enterpriseNearbyInput struct {
	Source string `json:"source,omitempty" jsonschema:"Mã danh mục lấy từ list_enterprise_catalogs, hoặc all (mặc định, không trùng doanh nghiệp). Không tự đoán mã."`
	Longitude float64 `json:"longitude" jsonschema:"Kinh độ WGS84 đã có từ dữ liệu hoặc do người dùng cung cấp"`
	Latitude float64 `json:"latitude" jsonschema:"Vĩ độ WGS84 đã có từ dữ liệu hoặc do người dùng cung cấp"`
	RadiusM float64 `json:"radius_m" jsonschema:"Bán kính do người dùng yêu cầu, từ 1 đến 30000 mét"`
	Industry string `json:"industry,omitempty" jsonschema:"Mã ngành hoặc cụm ngành"`
	AreaID int64 `json:"area_id,omitempty" jsonschema:"Nếu cần giới hạn địa bàn: ID từ resolve_admin_area"`
	BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Bộ địa giới khớp với area_id; mặc định vn_admin_2025_34"`
	Limit int `json:"limit,omitempty" jsonschema:"Số hồ sơ tối đa 20; mặc định 10"`
}

type enterpriseRequest struct {
	Mode string `json:"mode"`
	Source string `json:"source"`
	Query string `json:"query"`
	Industry string `json:"industry"`
	AreaID int64 `json:"area_id"`
	BoundaryCode string `json:"boundary_code"`
	EnterpriseID int64 `json:"enterprise_id"`
	Limit int `json:"limit"`
	Longitude float64 `json:"longitude"`
	Latitude float64 `json:"latitude"`
	RadiusM float64 `json:"radius_m"`
}

func registerEnterpriseTools(server *mcp.Server, q *dbgen.Queries) {
    addRead(server,"list_enterprise_catalogs","Liệt kê danh mục doanh nghiệp đã đăng ký trong kho, mã source, nhãn và mô tả. Dùng mã thật làm source cho search_enterprises và get_enterprise_statistics, không tự đoán.",func(ctx context.Context,_ struct{})(json.RawMessage,error) {
        rows,err:=q.ListEnterpriseCatalogs(ctx)
        if err!=nil { return nil,err }
        type entry struct { Source string `json:"source"`; Label string `json:"label"`; Description string `json:"description"` }
        result:=make([]entry,0,len(rows))
        for _, row:=range rows { result=append(result,entry{Source:row.Source,Label:row.Label,Description:row.Description}) }
        data,err:=json.Marshal(result)
        return json.RawMessage(data),err
    })
	run := func(ctx context.Context, in enterpriseRequest) (json.RawMessage, error) {
		in.Source = strings.TrimSpace(in.Source)
        if in.Source=="" { in.Source="all" }
        switch in.Source {
        case "supporting": in.Source="danang_supporting_industries"
        case "industrial": in.Source="danang_industrial_enterprises"
        }
        if !enterpriseSourceCode.MatchString(in.Source) {
            return json.RawMessage(`{"scope_valid":false,"message":"Mã danh mục không hợp lệ; dùng list_enterprise_catalogs."}`),nil
        }
        in.Query = strings.TrimSpace(in.Query)
		in.Industry = strings.TrimSpace(in.Industry)
		in.BoundaryCode = strings.TrimSpace(in.BoundaryCode)
		if in.BoundaryCode == "" { in.BoundaryCode = enterpriseBoundary }
		if in.BoundaryCode != enterpriseBoundary {
			return json.RawMessage(`{"scope_valid":false,"message":"Kho doanh nghiệp chưa có dữ liệu cho bộ địa giới này. Không dùng địa giới khác để thay thế."}`), nil
		}
		if in.Limit == 0 { in.Limit = 10 }
		if len(in.Query)>240 || len(in.Industry)>160 || in.AreaID<0 || in.Limit<1 || in.Limit>20 {
			return nil, errors.New("invalid enterprise query")
		}
		payload, err := json.Marshal(in)
		if err != nil { return nil, err }
		out, err := q.QueryMCPEnterpriseDirectory(ctx, string(payload))
		if err != nil { return nil, err }
		return json.RawMessage(out), nil
	}
	addRead(server,"search_enterprises","Tìm hồ sơ trong các danh mục doanh nghiệp Đà Nẵng đã nhập theo tên, mã số thuế, ngành hoặc địa bàn. Có thể liệt kê theo xã/phường đã resolve. Lọc địa bàn theo điểm văn phòng trên bản đồ, gồm ứng viên MVP chưa xác minh; chỉ tham khảo, không xác nhận địa chỉ hay thống kê toàn bộ doanh nghiệp.",func(ctx context.Context,in enterpriseSearchInput)(json.RawMessage,error){
		return run(ctx,enterpriseRequest{Mode:"search",Source:in.Source,Query:in.Query,Industry:in.Industry,AreaID:in.AreaID,BoundaryCode:in.BoundaryCode,Limit:in.Limit})
	})
	addRead(server,"get_enterprise_detail","Đọc hồ sơ theo enterprise_id thật từ search_enterprises. Trả thông tin nguồn, mã số thuế, ngành, địa chỉ hồ sơ và điểm bản đồ (kể cả ứng viên MVP) cùng mức tin cậy; phân biệt địa chỉ hồ sơ với tọa độ tham khảo. Không suy ra tình trạng hoạt động hoặc ngày thành lập khi thiếu.",func(ctx context.Context,in enterpriseDetailInput)(json.RawMessage,error){
		if in.EnterpriseID<=0 { return nil, errors.New("enterprise_id is required") }
		return run(ctx,enterpriseRequest{Mode:"detail",Source:in.Source,EnterpriseID:in.EnterpriseID,Limit:1})
	})
	addRead(server,"get_enterprise_statistics","Đếm doanh nghiệp duy nhất trong các danh mục Đà Nẵng đã nhập; chọn nguồn cụ thể nếu yêu cầu, có thể lọc nhóm ngành và địa bàn. Trả tổng hồ sơ, số có điểm và nhóm đứng đầu theo ngành/xã phường. Điểm và địa bàn gồm cả ứng viên MVP chưa xác minh, không xác nhận địa chỉ thực tế. Không phải tổng doanh nghiệp đang hoạt động hay thống kê theo năm.",func(ctx context.Context,in enterpriseStatsInput)(json.RawMessage,error){
		return run(ctx,enterpriseRequest{Mode:"statistics",Source:in.Source,Industry:in.Industry,AreaID:in.AreaID,BoundaryCode:in.BoundaryCode,Limit:10})
	})
	addRead(server,"find_enterprises_nearby","Tìm văn phòng doanh nghiệp quanh một tọa độ có thật và bán kính do người dùng nêu. Khoảng cách đường chim bay tới điểm bản đồ, gồm ứng viên MVP chưa xác minh, không phải khoảng cách đường bộ hay xác nhận vị trí công ty; nếu điểm gốc tham khảo thì cả hai đầu có thể gần đúng. Không tự đoán tọa độ hay bán kính.",func(ctx context.Context,in enterpriseNearbyInput)(json.RawMessage,error){
		if math.IsNaN(in.Longitude) || math.IsNaN(in.Latitude) || math.IsNaN(in.RadiusM) ||
			in.Longitude < -180 || in.Longitude > 180 || in.Latitude < -90 || in.Latitude > 90 ||
			(in.Longitude==0 && in.Latitude==0) || in.RadiusM<1 || in.RadiusM>30000 {
			return nil,errors.New("invalid coordinate or radius")
		}
		return run(ctx,enterpriseRequest{Mode:"nearby",Source:in.Source,Industry:in.Industry,AreaID:in.AreaID,BoundaryCode:in.BoundaryCode,Limit:in.Limit,Longitude:in.Longitude,Latitude:in.Latitude,RadiusM:in.RadiusM})
	})
}
