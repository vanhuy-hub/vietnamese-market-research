package mcpserver

import (
	"context"
	"fmt"

	dbgen "app/internal/platform/database/sqlc"
)

const (
	enterpriseDataset = "danang_supporting_industries"
	allEnterpriseDataset = "danang_enterprises"
	wardDataset       = "ward_indicators"
	planningLandDataset = "planning_land_use"
	planningProjectsDataset = "planning_projects"
)

type datasetDescription struct {
	ID           string            `json:"id"`
	Description  string            `json:"description"`
	BoundaryCode string            `json:"boundary_code"`
	Grain        string            `json:"grain"`
	Metrics      map[string]string `json:"metrics"`
	Dimensions   map[string]string `json:"dimensions"`
	Filters      map[string]string `json:"filters"`
	MaxRows      int               `json:"max_rows"`
	Unsupported  []string          `json:"unsupported"`
}

type datasetSpec struct {
	Description datasetDescription

	Validate func(datasetQuery) error

	Execute func(
		context.Context,
		*dbgen.Queries,
		string,
	) (string, error)
}

// Chỉ đọc sau khi khởi tạo, không thay đổi trong các request.
var datasetRegistry = map[string]datasetSpec{
	enterpriseDataset: {
		Description: datasetDescription{
			ID:           enterpriseDataset,
			Description:  "Danh mục doanh nghiệp công nghiệp hỗ trợ Đà Nẵng đã import, không phải tổng doanh nghiệp thành phố.",
			BoundaryCode: enterpriseBoundary,
			Grain:        "Một hồ sơ doanh nghiệp; tối đa một điểm văn phòng.",
			Metrics: map[string]string{
				"enterprise_count": "Số hồ sơ trong danh mục.",
				"mapped_count":     "Số hồ sơ có điểm bản đồ gắn địa bàn; gồm ứng viên MVP chưa xác minh, không xác nhận vị trí thực tế.",
			},
			Dimensions: map[string]string{
				"ward":           "Mã và tên xã/phường theo điểm bản đồ, có thể là điểm tham khảo chưa xác minh; không phải địa chỉ đăng ký.",
				"industry_group": "Nhóm ngành.",
			},
			Filters: map[string]string{
				"ward_code": "Mã xã/phường 5 chữ số theo vị trí điểm bản đồ, kể cả điểm tham khảo.",
				"industry":  "Mã hoặc cụm từ tên/nhóm ngành.",
			},
			MaxRows: 30,
			Unsupported: []string{
				"SQL tùy ý", "thống kê theo năm",
				"tổng doanh nghiệp đang hoạt động",
			},
		},
		Validate: func(in datasetQuery) error {
			if in.Filters.MinPopulation != nil {
				return fmt.Errorf("min_population is not supported")
			}
			return nil
		},
		// Entry doanh nghiệp
		Execute: func(ctx context.Context, q *dbgen.Queries, payload string) (string, error) {
			return q.QueryMCPSupportingIndustryDataset(ctx, payload)
		},
	},

	allEnterpriseDataset: {
		Description: datasetDescription{
			ID: allEnterpriseDataset,
			Description: "Danh mục doanh nghiệp Đà Nẵng mọi nguồn đã nhập; đếm hoặc xếp hạng xã/phường theo ngành, không phải tổng điều tra doanh nghiệp.",
			BoundaryCode: enterpriseBoundary,
			Grain: "Một doanh nghiệp sau lọc nguồn/ngành và khử trùng; ưu tiên membership có điểm bản đồ, sau đó hồ sơ chính và mới hơn.",
			Metrics: map[string]string{
				"enterprise_count": "Số doanh nghiệp đã khử trùng.",
				"mapped_count": "Số doanh nghiệp có điểm bản đồ gắn xã/phường.",
				"reference_count": "Số doanh nghiệp có điểm tham khảo chưa xác minh.",
				"share_pct": "Tỷ trọng của một xã/phường trên tổng doanh nghiệp cùng bộ lọc có điểm trong phạm vi địa bàn trước LIMIT; chỉ group_by ward.",
			},
			Dimensions: map[string]string{
				"ward": "Mã, tên và loại xã/phường theo điểm bản đồ; bỏ hồ sơ chưa có điểm khỏi xếp hạng.",
				"industry_group": "Nhóm ngành nguồn; bỏ nhóm chưa phân loại, không tự suy diễn.",
			},
			Filters: map[string]string{
				"source": "all (mặc định) hoặc mã nguồn từ list_enterprise_catalogs.",
				"industry": "Mã ngành chính xác hoặc cụm từ tên/nhóm ngành không phân biệt hoa thường và dấu.",
				"ward_code": "Mã đơn vị cấp xã 5 chữ số.",
				"ward_type": "all, ward, commune, township hoặc special_zone.",
			},
			MaxRows: 30,
			Unsupported: []string{"Thống kê toàn bộ doanh nghiệp thành phố", "Năm thống kê", "Xác nhận địa chỉ", "SQL tùy ý"},
		},
		Validate: func(in datasetQuery) error {
			switch in.Filters.WardType {
			case "", "all", "ward", "commune", "township", "special_zone":
			default:
				return fmt.Errorf("invalid ward_type")
			}
			if len(in.Filters.Source) > 160 {
				return fmt.Errorf("invalid source")
			}
			for _, r := range in.Filters.Source {
				if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '-') {
					return fmt.Errorf("invalid source")
				}
			}
			for _, metric := range in.Metrics {
				if metric == "share_pct" && (len(in.GroupBy) != 1 || in.GroupBy[0] != "ward") {
					return fmt.Errorf("share_pct requires group_by ward")
				}
			}
			return nil
		},
		Execute: func(ctx context.Context, q *dbgen.Queries, payload string) (string, error) {
			return q.QueryMCPAllEnterpriseDataset(ctx, payload)
		},
	},

	wardDataset: {
		Description: datasetDescription{
			ID:           wardDataset,
			Description:  "Dân số, mật độ bản chụp mới nhất đã nhập và diện tích địa giới cấp xã Đà Nẵng.",
			BoundaryCode: "vn_admin_2025_34",
			Grain:        "Một đơn vị cấp xã, thuộc đúng một bộ địa giới. Dân số và mật độ cùng lần import.",
			Metrics: map[string]string{
				"population":         "Dân số (người). Có thể cộng các địa bàn không trùng; tổng NULL nếu thiếu dữ liệu.",
				"population_density": "Mật độ dân số (người/km²). Chỉ hỗ trợ group_by ward; không cộng mật độ.",
				"area_km2":           "Diện tích địa giới (km²), không phải diện tích đất sử dụng. Tổng NULL nếu thiếu dữ liệu.",
			},
			Dimensions: map[string]string{
				"ward": "Mã và tên xã/phường/đặc khu.",
			},
			Filters: map[string]string{
				"ward_code":      "Mã địa bàn 5 chữ số.",
				"min_population": "Dân số lớn hơn hoặc bằng ngưỡng, đơn vị người.",
			},
			MaxRows: 30,
			Unsupported: []string{
				"Năm thống kê", "chuỗi thời gian",
				"tổng mật độ", "tỉnh ngoài Đà Nẵng",
				"SQL hoặc JOIN tùy ý",
			},
		},
		Validate: func(in datasetQuery) error {
			if in.Filters.Industry != "" {
				return fmt.Errorf("industry is not supported")
			}

			for _, metric := range in.Metrics {
				if metric == "population_density" &&
					(len(in.GroupBy) != 1 || in.GroupBy[0] != "ward") {
					return fmt.Errorf(
						"population_density requires group_by ward",
					)
				}
			}
			return nil
		},
		// Entry xã/phường
		Execute: func(ctx context.Context, q *dbgen.Queries, payload string) (string, error) {
			return q.QueryMCPWardIndicatorsDataset(ctx, payload)
		},
	},

	planningLandDataset: {
		Description: datasetDescription{
			ID: planningLandDataset,
			Description: "Diện tích đất quy hoạch theo mã loại đất trong từng địa bàn Đà Nẵng, từ bản chụp đã nhập và tổng hợp hình học.",
			BoundaryCode: "vn_admin_2025_34",
			Grain: "Một mã đất trong một địa bàn và một lớp. Không cộng loại đất, lớp hoặc địa bàn. Xếp hạng chỉ trong các dòng có diện tích dương; kiểm tra status và độ phủ.",
			Metrics: map[string]string{
				"land_area_km2": "Diện tích giao đã hợp hình học theo mã đất (km²).",
				"land_share_pct": "Tỷ lệ loại đất trên diện tích địa giới (%).",
				"land_coverage_share_pct": "Tỷ lệ loại đất trên phần phủ quy hoạch (%); các loại đất có thể chồng lặp.",
				"feature_count": "Số đối tượng nguồn giao địa bàn trong loại đất.",
			},
			Dimensions: map[string]string{
				"land_type": "Mã và nhãn loại đất nguồn. Khi không có ward, dùng city hoặc ward_code cụ thể.",
				"ward": "Mã và tên xã/phường; phải dùng cùng land_type hoặc lọc đúng land_type_code.",
			},
			Filters: map[string]string{
				"layer_id": "Bắt buộc chọn đúng một lớp: 4 chi tiết, 5 chung, 6 phân khu.",
				"ward_code": "Mã xã/phường 5 chữ số. Bỏ trống khi xét toàn thành phố hoặc nhóm ward.",
				"land_type_code": "Mã loại đất chính xác, phân biệt hoa thường; khám phá bằng bảng nhóm land_type trước khi lọc.",
				"land_type_name": "Cụm từ nhãn loại đất nguồn, không phân biệt dấu và hoa thường; vẫn nhóm theo mã.",
			},
			MaxRows: 30,
			Unsupported: []string{"Cộng nhiều mã đất hoặc lớp", "Suy ra diện tích bằng 0 từ thiếu dữ liệu", "Hiện trạng sử dụng", "Pháp lý", "SQL tùy ý"},
		},
		Validate: func(in datasetQuery) error {
			if in.Filters.LayerID == nil || *in.Filters.LayerID < 4 || *in.Filters.LayerID > 6 {
				return fmt.Errorf("planning_land_use requires layer_id 4, 5 or 6")
			}
			if !datasetGroupContains(in.GroupBy, "land_type") && in.Filters.LandTypeCode == "" {
				return fmt.Errorf("planning_land_use requires group_by land_type or exact land_type_code")
			}
			return nil
		},
		Execute: func(ctx context.Context, q *dbgen.Queries, payload string) (string, error) {
			return q.QueryMCPPlanningLandUseDataset(ctx, payload)
		},
	},
	planningProjectsDataset: {
		Description: datasetDescription{
			ID: planningProjectsDataset,
			Description: "Đồ án quy hoạch có ranh giới giao địa bàn Đà Nẵng từ một lớp đã nhập. Có thể tìm tên, số quyết định hoặc đếm theo xã/phường.",
			BoundaryCode: "vn_admin_2025_34",
			Grain: "Một đối tượng ranh giới đồ án trong một địa bàn và lớp. Một đồ án có thể giao nhiều địa bàn.",
			Metrics: map[string]string{
				"project_count": "Số đối tượng ranh giới đồ án khác nhau có dữ liệu trong địa bàn.",
			},
			Dimensions: map[string]string{
				"project": "Liệt kê tên đồ án, số quyết định, năm nguyên bản từ nguồn và ID đối tượng; không xác minh hiệu lực.",
				"ward": "Đếm theo từng xã/phường; không cộng tổng các xã/phường.",
			},
			Filters: map[string]string{
				"layer_id": "Bắt buộc chọn đúng một lớp: 7 đồ án chi tiết, 8 đồ án phân khu.",
				"ward_code": "Mã xã/phường 5 chữ số; bỏ trống cho toàn thành phố hoặc tất cả xã/phường.",
				"project_name": "Cụm từ tên đồ án.",
				"decision": "Cụm từ số quyết định nguồn.",
				"term": "Cụm từ trong tên hoặc số quyết định.",
			},
			MaxRows: 30,
			Unsupported: []string{"Cộng số đồ án các xã/phường", "Xác nhận phê duyệt/hiệu lực", "SQL tùy ý"},
		},
		Validate: func(in datasetQuery) error {
			if in.Filters.LayerID == nil || (*in.Filters.LayerID != 7 && *in.Filters.LayerID != 8) {
				return fmt.Errorf("planning_projects requires layer_id 7 or 8")
			}
			if len(in.GroupBy) > 1 {
				return fmt.Errorf("planning_projects supports group_by project or ward, not both")
			}
			return nil
		},
		Execute: func(ctx context.Context, q *dbgen.Queries, payload string) (string, error) {
			return q.QueryMCPPlanningProjectsDataset(ctx, payload)
		},
	},
}

func datasetGroupContains(groups []string, name string) bool {
	for _, group := range groups {
		if group == name {
			return true
		}
	}
	return false
}
