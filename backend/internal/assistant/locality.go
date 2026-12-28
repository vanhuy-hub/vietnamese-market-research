package assistant

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"

	"app/internal/assistant/tools"
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"

	"github.com/jackc/pgx/v5"
	"golang.org/x/sync/errgroup"
)

type localityReader interface {
	GetAssistantLocalityBoundary(context.Context, dbgen.GetAssistantLocalityBoundaryParams) (dbgen.GetAssistantLocalityBoundaryRow, error)
	ListAssistantLocalityNeighbors(context.Context, dbgen.ListAssistantLocalityNeighborsParams) ([]dbgen.ListAssistantLocalityNeighborsRow, error)
}

func (t Toolset) answerLocality(ctx context.Context, route Route) (Result, error) {
	areas, err := t.findMarketAreas(ctx, route)
	if err != nil {
		return Result{}, err
	}
	if len(areas) != 1 {
		out := pendingMarket(route, "area", "Bạn muốn tra địa phương nào? Có thể nhập tên xã/phường kèm tên tỉnh/thành phố.", nil)
		if len(areas) > 1 {
			out.Message = "Có nhiều địa bàn khớp. Chọn một địa bàn, hoặc ghi rõ tên kèm tỉnh/thành phố."
			out.Areas = candidateAreas(areas)
			out.Pending.AreaChoices = areas[:min(10, len(areas))]
		}
		return out, nil
	}

	area := areas[0]
	data, err := t.localityBoundary(ctx, area)
	if errors.Is(err, pgx.ErrNoRows) {
		return Result{Status: "insufficient_evidence", Message: "Không có hồ sơ địa giới của " + areaLabel(area) + " trong bộ địa giới được chọn."}, nil
	}
	if err != nil {
		return Result{}, err
	}
	area.BoundaryCode = data.BoundaryCode
	var out Result
	switch route.Intent {
	case IntentLocalityNeighbors:
		if adminAdjacentAreaRankQuestion(foldQuestion(route.Question)) {
			out, err = t.adminAdjacentAreaRank(ctx, route, area, data)
		} else {
			out, err = t.localityNeighbors(ctx, area, data)
		}
	case IntentLocalityOverview:
		out, err = t.localityOverview(ctx, route, area, data)
	default:
		return Result{}, errors.New("intent địa phương không được hỗ trợ")
	}
	out.Market = &MarketContext{Areas: []AreaContext{area}, BoundaryCode: area.BoundaryCode, Year: route.Year}
	return out, err
}

func (t Toolset) localityBoundary(ctx context.Context, area AreaContext) (dbgen.GetAssistantLocalityBoundaryRow, error) {
	if t.Locality == nil {
		return dbgen.GetAssistantLocalityBoundaryRow{}, errors.New("thiếu công cụ tra địa giới địa phương")
	}
	data, err := t.Locality.GetAssistantLocalityBoundary(ctx, dbgen.GetAssistantLocalityBoundaryParams{
		AreaID: area.ID, BoundaryCode: area.BoundaryCode,
	})
	if err != nil {
		return dbgen.GetAssistantLocalityBoundaryRow{}, fmt.Errorf("tra ranh giới địa phương: %w", err)
	}
	return data, nil
}

func (t Toolset) localityNeighbors(ctx context.Context, area AreaContext, data dbgen.GetAssistantLocalityBoundaryRow) (Result, error) {
	rows, err := t.Locality.ListAssistantLocalityNeighbors(ctx, dbgen.ListAssistantLocalityNeighborsParams{
		AreaID: area.ID, BoundaryCode: data.BoundaryCode,
	})
	if err != nil {
		return Result{}, fmt.Errorf("tra địa phương tiếp giáp: %w", err)
	}
	note := "Cùng cấp hành chính; chỉ tính chung đoạn ranh giới, không tính chạm tại một điểm."
	if len(rows) == 0 {
		return Result{Status: "insufficient_evidence", Message: areaLabel(area) + ": bộ địa giới này chưa ghi nhận địa phương chung đoạn ranh giới. " + note}, nil
	}
	out := Result{
		Status: "answered",
		Message: fmt.Sprintf("%s · %d địa phương tiếp giáp. %s", areaLabel(area), len(rows), note),
	}
	for i, row := range rows[:min(20, len(rows))] {
		neighbor := AreaContext{ID: row.ID, Name: row.Name, FullName: row.FullName, Code: row.Code,
			AdminLevel: row.AdminLevel, AdminType: row.AdminType, ParentID: row.ParentID, ParentName: row.ParentName}
		ref := localityReference(neighbor, data)
		id := fmt.Sprintf("G%d", i+1)
		out.Evidence = append(out.Evidence, Evidence{ID: id, Kind: "geography", Area: &ref,
			CatalogText: localitySource(data) + " · Đối chiếu ranh giới chung."})
		out.Claims = append(out.Claims, Claim{Text: areaLabel(neighbor) + " · mã " + row.Code + ".", EvidenceIDs: []string{id}})
	}
	if len(rows) > 20 {
		out.Message += " Hiển thị 20 địa phương đầu theo tên."
	}
	return out, nil
}

// The fallback answers about this boundary version, not an observation for a specific year.
func (t Toolset) wardAreaFallback(ctx context.Context, route Route, area AreaContext) (Result, error) {
	if area.AdminLevel != 3 || route.Year != 0 {
		return noIndicatorAtArea(area), nil
	}
	data, err := t.localityBoundary(ctx, area)
	if errors.Is(err, pgx.ErrNoRows) {
		return noIndicatorAtArea(area), nil
	}
	if err != nil {
		return Result{}, err
	}
	claim, ok := localityAreaClaim(data, "G1")
	if !ok {
		return noIndicatorAtArea(area), nil
	}
	ref := localityReference(area, data)
	return Result{Status: "answered", Message: areaLabel(area),
		Claims: []Claim{claim},
		Evidence: []Evidence{{ID: "G1", Kind: "geography", Area: &ref, CatalogText: localityAreaSource(data), DisplayValue: claim.Value}}}, nil
}

func localityAreaClaim(data dbgen.GetAssistantLocalityBoundaryRow, citation string) (Claim, bool) {
	if data.AreaKm2 <= 0 || math.IsNaN(data.AreaKm2) || math.IsInf(data.AreaKm2, 0) {
		return Claim{}, false
	}
	label := "Diện tích theo hồ sơ bộ địa giới"
	formatted := quantity(data.AreaKm2, "km²")
	if formatIndicatorNumber(data.AreaKm2) == "0" {
		formatted = "dưới 0,01 km²"
	}
	if data.AreaMethod != "source_metadata" {
		label = "Diện tích ước tính từ ranh giới bản đồ"
		formatted = approximateMeasure(data.AreaKm2, "km²") + " (không phải số liệu thống kê chính thức)"
	}
	return sectionClaim("Dân cư và diện tích", label, formatted, citation), true
}

func localityAreaSource(data dbgen.GetAssistantLocalityBoundaryRow) string {
	if data.AreaMethod == "source_metadata" {
		return localitySource(data) + " · Diện tích trong hồ sơ bộ địa giới."
	}
	return localitySource(data) + " · Diện tích tính từ polygon ranh giới (PostGIS, WGS84)."
}

func localitySource(data dbgen.GetAssistantLocalityBoundaryRow) string {
	label := strings.TrimSpace(data.BoundaryName)
	if label == "" {
		label = data.BoundaryCode
	}
	if source := strings.TrimSpace(data.SourceName); source != "" && !strings.EqualFold(source, label) {
		label += " · " + source
	}
	return label
}

func localityReference(area AreaContext, data dbgen.GetAssistantLocalityBoundaryRow) tools.MarketAreaReference {
	return tools.MarketAreaReference{ID: area.ID, Code: area.Code, Name: area.Name, FullName: area.FullName,
		AdminLevel: area.AdminLevel, AdminType: area.AdminType, ParentName: area.ParentName,
		BoundarySetID: data.BoundarySetID, BoundaryCode: data.BoundaryCode, BoundaryName: data.BoundaryName}
}

func (t Toolset) localityOverview(ctx context.Context, route Route, area AreaContext, data dbgen.GetAssistantLocalityBoundaryRow) (Result, error) {
	ref := localityReference(area, data)
	out := Result{Status: "answered", Message: "Tổng quan " + areaLabel(area) + " · Chỉ tổng hợp dữ liệu đang có cho địa bàn này."}
	out.Evidence = append(out.Evidence, Evidence{ID: "G1", Kind: "geography", Area: &ref, CatalogText: localitySource(data)})
	out.Claims = append(out.Claims, sectionClaim("Hành chính", "Địa bàn", areaLabel(area)+" · mã "+area.Code, "G1"))

	var statistics, spatial Result
	var neighbors []dbgen.ListAssistantLocalityNeighborsRow
	var childCounts dbgen.GetAssistantLocalityChildCountsRow
	g, gctx := errgroup.WithContext(ctx)
	if reader, ok := t.Locality.(localityExtraReader); ok && area.AdminLevel == 1 && data.BoundaryCode == boundaryBefore2025 {
		g.Go(func() error {
			var err error
			childCounts, err = reader.GetAssistantLocalityChildCounts(gctx, dbgen.GetAssistantLocalityChildCountsParams{
				AreaID: area.ID, BoundaryCode: data.BoundaryCode,
			})
			return err
		})
	}
	g.Go(func() error {
		var err error
		neighbors, err = t.Locality.ListAssistantLocalityNeighbors(gctx, dbgen.ListAssistantLocalityNeighborsParams{
			AreaID: area.ID, BoundaryCode: data.BoundaryCode,
		})
		return err
	})
	g.Go(func() error {
		var err error
		statistics, err = t.profileIndicators(gctx, area, []profileGroup{
			{"Dân cư và diện tích", []string{"population", "population_density", "area"}},
			{"Tự nhiên và thổ nhưỡng", []string{"annual_precipitation", "soil_ph_h2o_0_5cm"}},
			{"Kinh tế và đầu tư", []string{"income_per_capita_annual", "grdp_per_capita", "active_enterprises", "annual_fdi_registered_capital", "retail_and_service_revenue"}},
		}, route.Year)
		return err
	})
	if route.Year == 0 && !requestsDatedOSM(route.TemporalScope) {
		g.Go(func() error {
			var err error
			spatial, err = t.osmFacts(gctx, area, []string{
				string(domains.OSMWaterway), string(domains.OSMWaterBody), string(domains.OSMWetland), string(domains.OSMProtectedArea),
				string(domains.OSMMajorRoad), string(domains.OSMRailway), string(domains.OSMRailwayStation), string(domains.OSMAirport),
				string(domains.OSMPort), string(domains.OSMIndustrialArea), string(domains.OSMHospital), string(domains.OSMEducation),
				string(domains.OSMUniversity), string(domains.OSMSpringWaterfall), string(domains.OSMCave),
				string(domains.OSMPeak), string(domains.OSMBeach), string(domains.OSMMineralSite),
			}, 0)
			return err
		})
	}
	if err := g.Wait(); err != nil {
		return Result{}, err
	}

	if childCounts.Total > 0 {
		value := fmt.Sprintf("%s gồm %s xã, %s phường, %s thị trấn",
			formatOSMCount(childCounts.Total), formatOSMCount(childCounts.Communes),
			formatOSMCount(childCounts.Wards), formatOSMCount(childCounts.Townships))
		if childCounts.SpecialZones > 0 {
			value += ", " + formatOSMCount(childCounts.SpecialZones) + " đặc khu"
		}
		out.Claims = append(out.Claims, sectionClaim("Hành chính", "Đơn vị cấp xã trong danh mục địa giới cũ", value, "G1"))
	}

	hasAreaObservation := false
	for _, evidence := range statistics.Evidence {
		if evidence.Observation != nil && evidence.Observation.IndicatorCode == "area" {
			hasAreaObservation = true
			break
		}
	}
	if len(neighbors) > 0 {
		names := make([]string, 0, min(4, len(neighbors)))
		for _, item := range neighbors[:min(4,len(neighbors))] {
			name := item.FullName
			if name == "" { name = item.Name }
			if item.ParentName != "" && item.ParentName != area.ParentName { name += " ("+item.ParentName+")" }
			names = append(names, name)
		}
		text := strings.Join(names, ", ")
		if skipped := len(neighbors) - len(names); skipped > 0 {
			text += " và " + formatOSMCount(int64(skipped)) + " địa phương khác"
		}
		out.Evidence = append(out.Evidence, Evidence{ID:"G3", Kind:"geography", Area:&ref, CatalogText:localitySource(data)+" · Đường ranh giới chung."})
		label := "Tiếp giáp " + formatOSMCount(int64(len(neighbors))) + " địa phương cùng cấp"
		out.Claims = append(out.Claims, sectionClaim("Hành chính", label, text, "G3"))
	}
	if !hasAreaObservation && route.Year == 0 {
		if claim, ok := localityAreaClaim(data, "G2"); ok {
			out.Evidence = append(out.Evidence, Evidence{ID: "G2", Kind: "geography", Area: &ref, CatalogText: localityAreaSource(data), DisplayValue: claim.Value})
			out.Claims = append(out.Claims, claim)
		}
	}
	out.Claims = append(out.Claims, statistics.Claims...)
	out.Evidence = append(out.Evidence, statistics.Evidence...)
	if len(statistics.Claims) == 0 {
		out.Message += " Chưa có chỉ tiêu thống kê phù hợp."
	}
	if len(spatial.Claims) > 0 {
		out.Message += " Sông hồ và hạ tầng lấy từ OpenStreetMap, không phải thống kê chính thức."
		// Start with natural features, even when the OSM tool's internal order starts with roads.
		for _, section := range []string{claimSectionNatural, claimSectionInfrastructure} {
			for _, claim := range spatial.Claims {
				if claim.Section == section {
					out.Claims = append(out.Claims, claim)
				}
			}
		}
		out.Evidence = append(out.Evidence, spatial.Evidence...)
	} else if requestsDatedOSM(route.TemporalScope) {
		out.Message += " "+historicalOSMMessage(route.TemporalScope)
	} else if route.Year == 0 {
		out.Message += " Chưa có bản ghi OpenStreetMap phù hợp."
	} else {
		out.Message += fmt.Sprintf(" Chỉ lọc chỉ tiêu thống kê năm %d; OpenStreetMap không hỗ trợ tra theo năm.", route.Year)
	}
	return out, nil
}