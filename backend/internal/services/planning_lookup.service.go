package services

import (
	"context"
	"math"
	"net/http"
	"time"

	"app/internal/domains"
	"app/internal/utils"
)

type PlanningLookupRepository interface {
	PointInDanang(context.Context, float64, float64) (bool, error)
	Layers(context.Context) ([]domains.PlanningLookupLayer, error)
	PointFeatures(context.Context, int64, float64, float64, int32) ([]domains.PlanningLookupFeature, error)
}

type PlanningLookupService struct {
	repo PlanningLookupRepository
}

func NewPlanningLookupService(repo PlanningLookupRepository) *PlanningLookupService {
	return &PlanningLookupService{repo: repo}
}

const planningPointFeatureLimit = 8

// LookupPoint resolves the latest imported snapshot per polygon layer, then
// checks covering original geometries against the same exact coordinate.
func (s *PlanningLookupService) LookupPoint(ctx context.Context, lon, lat float64) (domains.PlanningLookupResult, error) {
	result := domains.PlanningLookupResult{
		Longitude: lon, Latitude: lat, BoundaryCode: "vn_admin_2025_34",
		Layers: []domains.PlanningLookupLayer{},
		Caveats: []string{
			"Chỉ tra cứu lớp quy hoạch polygon đã nhập từ cổng thông tin quy hoạch Đà Nẵng; nguồn có thể không phủ toàn bộ địa giới hiện hành.",
			"Ngày captured_at là ngày thu thập dữ liệu, không phải ngày phê duyệt hoặc xác nhận hiệu lực pháp lý.",
			"Không có polygon khớp không chứng minh địa điểm không có quy hoạch. Có thể thiếu dữ liệu hoặc hình học nguồn bị lỗi.",
			"Các lớp và đối tượng có thể chồng lấn; giữ nguyên từng kết quả, không tự chọn một lớp là quyết định cuối cùng.",
			"Không xác nhận mục đích sử dụng đất hiện trạng, ranh thửa, quyền sử dụng đất, điều kiện cấp phép xây dựng hay khả năng đầu tư.",
			"Tiêu đề chú giải renderer và trường thuộc tính gốc có thể khác nhau. Trường tình trạng, số quyết định, ngày và năm là metadata nguồn, chưa được kiểm chứng pháp lý.",
		},
	}
	if math.IsNaN(lon) || math.IsInf(lon, 0) || math.IsNaN(lat) || math.IsInf(lat, 0) ||
		lon < -180 || lon > 180 || lat < -90 || lat > 90 {
		return domains.PlanningLookupResult{}, utils.NewAppError("VALIDATION_ERROR", "Tọa độ WGS84 không hợp lệ", http.StatusUnprocessableEntity, nil)
	}
	ctx, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()

	inside, err := s.repo.PointInDanang(ctx, lon, lat)
	if err != nil {
		return domains.PlanningLookupResult{}, err
	}
	if !inside {
		return domains.PlanningLookupResult{}, utils.NewAppError("OUTSIDE_PLANNING_SCOPE", "Tọa độ nằm ngoài địa giới Đà Nẵng có hỗ trợ tra cứu", http.StatusUnprocessableEntity, nil)
	}

	layers, err := s.repo.Layers(ctx)
	if err != nil {
		return domains.PlanningLookupResult{}, err
	}
	for _, layer := range layers {
		layer.Features = []domains.PlanningLookupFeature{}
		if layer.RunID == nil {
			layer.Status = "not_imported"
			result.Layers = append(result.Layers, layer)
			continue
		}
		// Preserve successful layers if a later source query fails. Do not
		// expose database errors or turn a failed query into a no-match result.
		if ctx.Err() != nil {
			layer.Status = "query_error"
			result.Layers = append(result.Layers, layer)
			continue
		}
		features, err := s.repo.PointFeatures(ctx, *layer.RunID, lon, lat, planningPointFeatureLimit+1)
		if err != nil {
			layer.Status = "query_error"
			result.Layers = append(result.Layers, layer)
			continue
		}
		layer.Status = "no_match"
		if len(features) > 0 {
			layer.Status = "matched"
			if len(features) > planningPointFeatureLimit {
				layer.Truncated = true
				features = features[:planningPointFeatureLimit]
			}
			layer.Features = features
		}
		result.Layers = append(result.Layers, layer)
	}
	for _, layer := range result.Layers {
		if layer.Status == "query_error" {
			result.Caveats = append(result.Caveats, "Một số lớp không truy xuất được; kết quả chỉ phản ánh các lớp đã đọc thành công. Không được diễn giải lỗi truy vấn là không có quy hoạch.")
			break
		}
	}
	return result, nil
}
