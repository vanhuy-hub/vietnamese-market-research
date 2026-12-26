package mcpserver

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	dbgen "app/internal/platform/database/sqlc"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type enterpriseWardRankingInput struct {
	Industry string `json:"industry" jsonschema:"Mã ngành hoặc cụm từ tên/nhóm ngành thật, ví dụ cơ khí hoặc chế biến thực phẩm. Bỏ trống nếu hỏi mọi ngành."`
	Source string `json:"source,omitempty" jsonschema:"all (mặc định), hoặc mã danh mục thực tế từ list_enterprise_catalogs."`
	WardType string `json:"ward_type,omitempty" jsonschema:"ward nếu chỉ phường, commune nếu chỉ xã, township nếu thị trấn, special_zone nếu đặc khu, all nếu xã/phường hoặc không giới hạn. Mặc định all."`
	Limit int `json:"limit,omitempty" jsonschema:"Số địa bàn đứng đầu, mặc định 10, tối đa 30."`
	OrderBy string `json:"order_by,omitempty" jsonschema:"enterprise_count (mặc định) hoặc share_pct; sắp giảm dần."`
}

func registerEnterpriseRankingTool(server *mcp.Server, q *dbgen.Queries) {
	addRead(server, "rank_enterprise_wards", "Xếp hạng các phường/xã/đặc khu Đà Nẵng theo số hồ sơ doanh nghiệp thuộc ngành hoặc danh mục đã nhập, dựa trên điểm bản đồ (gồm điểm tham khảo MVP). Chọn ward_type=ward nếu hỏi phường, commune nếu hỏi xã, all nếu hỏi xã/phường. Một doanh nghiệp chỉ tính một lần; tỷ trọng là tỷ trọng trong các doanh nghiệp có điểm đủ điều kiện trước giới hạn top-N. Không phải thống kê doanh nghiệp đang hoạt động hay theo năm; không xác nhận địa chỉ thực tế.", func(ctx context.Context, in enterpriseWardRankingInput) (json.RawMessage,error) {
		order:=strings.TrimSpace(in.OrderBy)
		if order=="" { order="enterprise_count" }
		if order!="enterprise_count" && order!="share_pct" { return nil,errors.New("unsupported rank order") }
		source:=strings.TrimSpace(in.Source)
		if source=="" { source="all" }
		kind:=strings.TrimSpace(in.WardType)
		if kind=="" { kind="all" }
		request,err:=normalizeDatasetQuery(datasetQuery{
			Dataset:allEnterpriseDataset,
			Metrics:[]string{"enterprise_count","mapped_count","reference_count","share_pct"},
			GroupBy:[]string{"ward"},
			Filters:datasetFilters{Industry:in.Industry,Source:source,WardType:kind},
			OrderBy:order,
			Limit:in.Limit,
		})
		if err!=nil { return nil,err }
		payload,err:=json.Marshal(request)
		if err!=nil { return nil,err }
		raw,err:=datasetRegistry[request.Dataset].Execute(ctx,q,string(payload))
		return json.RawMessage(raw),err
	})
}
