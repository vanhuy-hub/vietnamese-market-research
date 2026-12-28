package mcpserver

import (
	"context"

	"app/internal/assistant"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

func RegisterAdvisory(server *mcp.Server, evaluator *assistant.Service) {
	addRead(server,"evaluate_investment_candidates",
		"Sàng lọc hoặc so sánh 1–4 tỉnh/thành cấp tỉnh, KHÔNG nhận xã/phường hoặc địa điểm cụ thể. Khi câu hỏi so sánh các xã/phường, hãy tra chỉ tiêu, doanh nghiệp, hạ tầng, quy hoạch và pháp lý từng xã/phường bằng các tool tương ứng; không dùng điểm sàng lọc cấp tỉnh cho xã/phường. Truyền tên, ngành, năm nếu biết; dùng profile_code=logistics-v1 cho logistics. Trả dữ liệu cùng năm, ràng buộc, độ phủ và điểm Go tính. Không truyền trọng số hay suy ra đủ điều kiện dự án.",
		evaluator.EvaluateMCPInvestment)
	addRead(server,"get_area_investment_profile","Lấy hồ sơ sàng lọc từ số liệu nguồn và OSM; candidate_names chứa một tên tỉnh, không phải kết luận khả thi.",
		evaluator.MCPInvestmentProfile)
	addRead(server,"get_infrastructure_access","Tổng hợp hiện trạng hạ tầng từ bản đồ và chỉ tiêu. Không chứng minh đường tiếp cận thực địa. Dùng list_nearby_osm hoặc distance_to_osm nếu có mốc cụ thể.",
		evaluator.MCPInvestmentInfrastructure)
	addRead(server,"get_investment_incentives","Tra căn cứ ưu đãi địa phương/toàn quốc đã kiểm tra theo ngày. Chỉ trả căn cứ tìm được và phần thiếu, không xác nhận dự án được hưởng.",
		evaluator.MCPInvestmentIncentives)
	addRead(server,"get_data_coverage","Kiểm tra độ phủ bộ tiêu chí đầu tư từ dữ liệu thật. Phân biệt tiêu chí thiếu và các ràng buộc chưa xác minh.",
		func(ctx context.Context,in assistant.MCPInvestmentInput)(assistant.Result,error){
			return evaluator.EvaluateMCPInvestment(ctx,in)
		})
}
