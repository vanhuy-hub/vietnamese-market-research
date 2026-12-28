package mcpserver

import (
	"context"

	"app/internal/assistant/tools"
	"app/internal/domains"
	"app/internal/services"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type osmFeatureInput struct {
	AreaID int64 `json:"area_id"`
	Boundary string `json:"boundary_code,omitempty"`
	FeatureID int64 `json:"feature_id"`
}

type osmAnchorInput struct {
	AreaID int64 `json:"anchor_area_id,omitempty" jsonschema:"ID địa bàn làm mốc; chỉ truyền một trong hai loại mốc"`
	FeatureID int64 `json:"anchor_feature_id,omitempty" jsonschema:"ID đối tượng OSM làm mốc; chỉ truyền một trong hai loại mốc"`
}

func registerOSM(s *mcp.Server, osm *services.OSMService, geo *services.GeographyService) {
	summary := tools.GetAreaOSMSummaryTool{Reader: osm}
	features := tools.ListAreaOSMFeaturesTool{Reader: osm}
	spatial := tools.OSMSpatialTool{Reader: osm}
	accessibility := tools.AreaAccessibilityTool{GetArea:geo.GetAdminAreaByID, Nearby:osm.NearbyOSM}
	addRead(s, "analyze_area_accessibility", "So sánh hoặc khảo sát khoảng cách đường chim bay từ điểm đại diện các địa bàn tới đối tượng OSM gần nhất theo từng loại và số đối tượng trong cùng bán kính. Dùng ID địa bàn đã resolve, cùng cấp; mặc định 5 km nếu không nêu bán kính, tối đa 25 km. Không phải tuyến đường, thời gian đi lại hay chứng minh lối vào dự án.", accessibility.Execute)
	addRead(s, "get_area_osm_summary", "Tổng hợp hạ tầng/tài nguyên OSM trong ranh giới: số đối tượng, chiều dài/diện tích và snapshot nếu có. Không phải thống kê chính thức, quỹ đất hay xác nhận khả năng tiếp cận.", func(ctx context.Context, in areaInput) (domains.OSMSummary, error) {
		return summary.Execute(ctx, in.Boundary, in.AreaID)
	})
	addRead(s, "list_area_osm_features", "Liệt kê đối tượng OSM thuộc địa bàn, có thể lọc loại và tên; dùng khi hỏi danh sách hiện trạng bản đồ, không dùng để quyết định mở khu công nghiệp.", func(ctx context.Context, in struct {
		AreaID int64 `json:"area_id"`
		Boundary string `json:"boundary_code,omitempty"`
		Types []string `json:"feature_types,omitempty" jsonschema:"Mã loại OSM trong kho, ví dụ industrial_area, hospital, port, airport"`
		Name string `json:"search_name,omitempty"`
		NamedOnly bool `json:"named_only,omitempty"`
		Limit int32 `json:"limit,omitempty"`
		Offset int32 `json:"offset,omitempty"`
	}) (domains.AreaOSMFeatureList, error) {
		return features.Execute(ctx, in.Boundary, domains.AreaOSMFeatureFilter{AreaID: in.AreaID, FeatureTypes: in.Types, SearchName: in.Name, NamedOnly: in.NamedOnly, Limit: limit20(in.Limit), Offset: in.Offset})
	})
	addRead(s, "get_area_osm_feature", "Đọc chi tiết một đối tượng OSM theo feature_id do tool tìm kiếm trả, trong địa bàn đã xác minh. Không dùng OSM ID tự đoán.", func(ctx context.Context, in osmFeatureInput) (domains.OSMFeatureDetail, error) {
		return features.Detail(ctx, in.Boundary, in.AreaID, in.FeatureID)
	})
	addRead(s, "list_osm_feature_wards", "Liệt kê xã/phường giao với đối tượng OSM đã xác định trong địa bàn.", func(ctx context.Context, in osmFeatureInput) ([]domains.AreaOSMWard, error) {
		return features.Wards(ctx, in.Boundary, in.AreaID, in.FeatureID)
	})
	addRead(s, "search_named_osm", "Tìm đối tượng OSM theo tên, ví dụ sân bay Nội Bài, làm mốc truy vấn bán kính hoặc đo khoảng cách.", func(ctx context.Context, in struct {
		AreaID int64 `json:"area_id"`
		Boundary string `json:"boundary_code,omitempty"`
		Name string `json:"name"`
		Types []string `json:"feature_types,omitempty"`
	}) ([]domains.OSMFeature, error) {
		return spatial.Reader.SearchNamedOSM(ctx, in.Boundary, in.AreaID, in.Name, in.Types)
	})
	addRead(s, "get_osm_feature_by_id", "Đọc chi tiết một đối tượng từ feature_id nội bộ đã được tool OSM trả, không giới hạn bởi một địa bàn nhập thêm.", func(ctx context.Context, in struct {
		FeatureID int64 `json:"feature_id"`
	}) (domains.OSMFeatureDetail, error) { return spatial.Reader.GetFeatureByID(ctx, in.FeatureID) })
	addRead(s, "get_osm_geometry", "Đọc tọa độ đại diện và diện tích (gồm phần giao nếu có) của đối tượng OSM trong một địa bàn.", func(ctx context.Context, in osmFeatureInput) (domains.OSMSpatialGeometry, error) {
		return spatial.Reader.OSMGeometry(ctx, in.Boundary, in.AreaID, in.FeatureID)
	})
	addRead(s, "list_nearby_osm", "Tìm OSM trong bán kính đường chim bay tính bằng mét quanh địa bàn hoặc đối tượng đã xác định. Không thay bằng danh sách trong ranh giới và không suy ra thời gian chạy xe.", func(ctx context.Context, in struct {
		Anchor osmAnchorInput `json:"anchor"`
		Boundary string `json:"boundary_code,omitempty"`
		Types []string `json:"feature_types"`
		Radius float64 `json:"radius_m"`
		Limit int32 `json:"limit,omitempty"`
	}) (domains.OSMSpatialResults, error) {
		return spatial.Reader.NearbyOSM(ctx, in.Boundary, domains.OSMSpatialAnchor{AreaID: in.Anchor.AreaID, FeatureID: in.Anchor.FeatureID}, in.Types, in.Radius, limit20(in.Limit))
	})
	addRead(s, "distance_to_osm", "Đo khoảng cách đường chim bay từ mốc tới một đối tượng OSM, đơn vị mét; không phải chiều dài tuyến đường.", func(ctx context.Context, in struct {
		Anchor osmAnchorInput `json:"anchor"`
		Boundary string `json:"boundary_code,omitempty"`
		TargetID int64 `json:"target_feature_id"`
	}) (domains.OSMSpatialDistance, error) {
		return spatial.Reader.DistanceToOSM(ctx, in.Boundary, domains.OSMSpatialAnchor{AreaID: in.Anchor.AreaID, FeatureID: in.Anchor.FeatureID}, in.TargetID)
	})
	addRead(s, "rank_area_osm", "Xếp hạng hồ/hồ chứa theo diện tích phần thuộc địa bàn (metric=area), hoặc đỉnh theo độ cao (metric=elevation). Không phải xếp hạng diện tích tỉnh.", func(ctx context.Context, in struct {
		AreaID int64 `json:"area_id"`
		Boundary string `json:"boundary_code,omitempty"`
		Metric string `json:"metric"`
		Limit int32 `json:"limit,omitempty"`
	}) (domains.OSMSpatialResults, error) {
		return spatial.Reader.RankOSM(ctx, in.Boundary, in.AreaID, in.Metric, limit20(in.Limit))
	})
	addRead(s, "list_osm_snapshots", "Liệt kê snapshot OSM có sẵn cho bộ địa giới; ngày dữ liệu OSM khác ngày hiệu lực địa giới.", func(ctx context.Context, in boundaryInput) ([]domains.OSMSnapshotInfo, error) {
		return geo.ListOSMSnapshots(ctx, in.Boundary)
	})
	addRead(s, "list_historical_osm", "Đọc các đối tượng thuộc snapshot lịch sử theo địa giới, snapshot_id hoặc ngày dữ liệu data_as_of. Nếu không có dữ liệu, không suy diễn từ OSM hiện tại.", func(ctx context.Context, in struct {
		AreaID int64 `json:"area_id"`
		Boundary string `json:"boundary_code"`
		DataAsOf string `json:"data_as_of,omitempty"`
		SnapshotID int64 `json:"snapshot_id,omitempty"`
		Types []string `json:"feature_types,omitempty"`
	}) (domains.HistoricalOSMList, error) {
		return geo.HistoricalOSM(ctx, in.AreaID, in.Boundary, in.DataAsOf, in.SnapshotID, in.Types)
	})
}

func limit20(n int32) int32 {
	if n < 1 || n > 20 { return 10 }
	return n
}
