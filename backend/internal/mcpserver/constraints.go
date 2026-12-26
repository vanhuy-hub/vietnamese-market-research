package mcpserver

import (
	"context"
	"strings"
	"unicode/utf8"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type constraintCoverageInput struct {
	AreaQuery string `json:"area_query,omitempty"`
	BoundaryCode string `json:"boundary_code,omitempty"`
	AsOf string `json:"as_of,omitempty"`
}

type constraintCoverage struct {
	Status string `json:"status"`
	Category string `json:"category"`
	Message string `json:"message"`
}

// No structured, authoritative parcel/zoning, restriction, land-price,
// recovery-project or incentive registry is wired in this backend. These
// tools communicate the gap, not an assertion about the requested locality.
func registerConstraintCoverage(server *mcp.Server) {
	for _, tool := range []struct{ name, category, gap string }{
		{"get_planning_constraints", "planning", "Tra điểm cụ thể tại Đà Nẵng bằng get_planning_at_point; chưa có công cụ xác nhận điều kiện pháp lý hoặc ranh thửa trên toàn quốc."},
		{"get_environmental_constraints", "environment", "Chưa có lớp vùng hạn chế môi trường chính thức cho khu đất. Không suy ra dự án được miễn nghĩa vụ môi trường."},
		{"get_land_policy", "land_policy", "Chưa có hồ sơ chính sách gắn với thửa đất đã xác minh. Tra văn bản để đọc quy định hoặc kiểm tra căn cứ áp dụng bằng công cụ pháp luật."},
		{"search_land_prices", "land_prices", "Chưa có bảng giá đất chính thức theo tuyến đường, vị trí và thời kỳ trong kho truy vấn."},
		{"list_land_recovery_projects", "land_recovery", "Chưa có danh mục dự án thu hồi đất chính thức theo địa bàn và thời kỳ trong kho truy vấn."},
	} {
		addRead(server, tool.name, "Kiểm tra khả năng xác minh dữ liệu: " + tool.gap, func(_ context.Context, in constraintCoverageInput) (constraintCoverage, error) {
			if utf8.RuneCountInString(in.AreaQuery) > 200 || utf8.RuneCountInString(in.BoundaryCode) > 100 ||
				utf8.RuneCountInString(in.AsOf) > 10 || strings.ContainsRune(in.AreaQuery, 0) {
				return constraintCoverage{Status:"invalid_input", Category:tool.category, Message:"Tham số tra cứu dài quá giới hạn."}, nil
			}
			return constraintCoverage{Status:"unknown", Category:tool.category, Message:tool.gap}, nil
		})
	}
}
