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
	Industry string `json:"industry,omitempty" jsonschema:"Mã ngành hoặc cụm ngành như dệt may, cơ khí; không cộng số đếm từ các từ đồng nghĩa"`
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

type enterpriseAreaCompareInput struct {
    AreaIDs []int64 `json:"area_ids" jsonschema:"2–4 ID địa bàn khác nhau từ resolve_admin_area; không dùng mã hành chính làm ID"`
    Source string `json:"source,omitempty" jsonschema:"all hoặc mã danh mục đã xác minh"`
    Industry string `json:"industry,omitempty" jsonschema:"Mã hoặc cụm ngành; cùng bộ lọc cho tất cả địa bàn"`
    BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Cùng bộ địa giới hiện tại vn_admin_2025_34"`
}

type enterpriseNearbyInput struct {
	Source string `json:"source,omitempty" jsonschema:"Mã danh mục lấy từ list_enterprise_catalogs, hoặc all (mặc định, không trùng doanh nghiệp). Không tự đoán mã."`
	Longitude *float64 `json:"longitude,omitempty" jsonschema:"Kinh độ WGS84 thật; chỉ dùng cùng latitude và không truyền anchor_feature_id"`
	Latitude *float64 `json:"latitude,omitempty" jsonschema:"Vĩ độ WGS84 thật; chỉ dùng cùng longitude và không truyền anchor_feature_id"`
	AnchorFeatureID int64 `json:"anchor_feature_id,omitempty" jsonschema:"ID đối tượng OSM thật từ search_named_osm; chọn đúng đối tượng, dùng thay cặp longitude/latitude"`
	RadiusM float64 `json:"radius_m" jsonschema:"Bán kính do người dùng yêu cầu, từ 1 đến 30000 mét"`
	Industry string `json:"industry,omitempty" jsonschema:"Mã ngành hoặc cụm ngành"`
	AreaID int64 `json:"area_id,omitempty" jsonschema:"Nếu cần giới hạn địa bàn: ID từ resolve_admin_area"`
	BoundaryCode string `json:"boundary_code,omitempty" jsonschema:"Bộ địa giới khớp với area_id; mặc định vn_admin_2025_34"`
	Limit int `json:"limit,omitempty" jsonschema:"Số hồ sơ tối đa 20; mặc định 10"`
}

type enterpriseRequest struct {
	Mode string `json:"mode"`
	AnchorFeatureID int64 `json:"anchor_feature_id"`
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
    addRead(server,"compare_enterprise_areas","So sánh số hồ sơ doanh nghiệp trong cùng danh mục và bộ lọc ngành ở 2–4 địa bàn Đà Nẵng đã resolve. Trả kết quả độc lập từng địa bàn, không cộng địa bàn chồng lấn, không coi dữ liệu thiếu hay ngoài phạm vi bằng 0. Điểm doanh nghiệp có thể chưa xác minh; không phải tổng doanh nghiệp đang hoạt động hoặc điểm phù hợp đầu tư.",func(ctx context.Context,in enterpriseAreaCompareInput)(json.RawMessage,error){
        if len(in.AreaIDs)<2 || len(in.AreaIDs)>4 {return nil,errors.New("choose 2–4 area IDs")}
        seen:=map[int64]bool{}
        for _,id:=range in.AreaIDs {
            if id<=0 || seen[id] {return nil,errors.New("area IDs must be distinct and positive")}
            seen[id]=true
        }
        results:=make([]json.RawMessage,0,len(in.AreaIDs))
        status:="ok"
        for _,id:=range in.AreaIDs {
            if err:=ctx.Err();err!=nil {return nil,err}
            row,err:=run(ctx,enterpriseRequest{Mode:"statistics",Source:in.Source,Industry:in.Industry,AreaID:id,BoundaryCode:in.BoundaryCode,Limit:10})
            if err!=nil {return nil,err}
            var summary struct { ScopeValid bool `json:"scope_valid"`; Status string `json:"status"` }
            if json.Unmarshal(row,&summary)!=nil {return nil,errors.New("invalid enterprise result")}
            if !summary.ScopeValid || summary.Status=="missing_data" {status="partial"}
            results=append(results,row)
        }
        raw,err:=json.Marshal(struct { Status string `json:"status"`; Results []json.RawMessage `json:"results"`; Note string `json:"note"` }{status,results,"Các địa bàn đối chiếu độc lập, không cộng dồn; số hồ sơ theo điểm bản đồ và nguồn đã nhập, không phải thống kê chính thức."})
        return json.RawMessage(raw),err
    })
	addRead(server,"find_enterprises_nearby","Tìm văn phòng doanh nghiệp trong bán kính do người dùng nêu quanh một tọa độ thật HOẶC anchor_feature_id đã xác minh từ search_named_osm (sân bay, cảng, KCN...). Với OSM, đo khoảng cách ngắn nhất từ điểm doanh nghiệp tới geometry thật của đối tượng, không dùng tâm polygon hay đường bộ. Điểm doanh nghiệp gồm ứng viên chưa xác minh; không xác nhận vị trí công ty. Không tự đoán mốc, tọa độ hay bán kính.",func(ctx context.Context,in enterpriseNearbyInput)(json.RawMessage,error){
        if math.IsNaN(in.RadiusM) || math.IsInf(in.RadiusM,0) || in.RadiusM<1 || in.RadiusM>30000 || in.AnchorFeatureID<0 {
            return nil,errors.New("invalid radius or anchor feature")
        }
        var lon,lat float64
        if in.AnchorFeatureID>0 {
            if in.Longitude!=nil || in.Latitude!=nil { return nil,errors.New("choose OSM feature or coordinate pair, not both") }
        } else {
            if in.Longitude==nil || in.Latitude==nil { return nil,errors.New("a real coordinate pair or OSM feature ID is required") }
            lon,lat=*in.Longitude,*in.Latitude
            if math.IsNaN(lon) || math.IsNaN(lat) || lon < -180 || lon > 180 || lat < -90 || lat > 90 || (lon==0 && lat==0) {
                return nil,errors.New("invalid coordinate")
            }
        }
        return run(ctx,enterpriseRequest{Mode:"nearby",Source:in.Source,Industry:in.Industry,AreaID:in.AreaID,BoundaryCode:in.BoundaryCode,Limit:in.Limit,Longitude:lon,Latitude:lat,RadiusM:in.RadiusM,AnchorFeatureID:in.AnchorFeatureID})
	})
}
