package assistant

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"app/internal/domains"
)

func withTemporalResult(route Route, result Result) Result {
	result.Intent = route.Intent
	scope := TemporalScope{}
	if route.TemporalScope != nil {
		scope = *route.TemporalScope
	}
	if result.TemporalScope != nil {
		scope = *result.TemporalScope
	}
	if route.Intent == IntentAreaVersionsComparison {
		scope.BoundaryCode, scope.BoundaryAsOf = "", ""
		result.TemporalScope = nonemptyTemporalScope(scope)
		return result
	}
	if scope.BoundaryCode == "" {
		scope.BoundaryCode = route.BoundaryCode
	}
	if scope.BoundaryCode == "" && result.Market != nil {
		scope.BoundaryCode = result.Market.BoundaryCode
		if scope.BoundaryCode == "" && len(result.Market.Areas) == 1 {
			scope.BoundaryCode = result.Market.Areas[0].BoundaryCode
		}
	}
	if scope.BoundaryCode == "" && route.Intent != IntentAreaVersionsComparison {
		for _, item := range result.Evidence {
			if item.Area != nil && item.Area.BoundaryCode != "" {
				scope.BoundaryCode = item.Area.BoundaryCode
				break
			}
		}
	}
	result.TemporalScope = nonemptyTemporalScope(scope)
	if result.Pending != nil {
		result.Pending.TemporalScope = result.TemporalScope
	}
	return result
}

func requestsDatedOSM(scope *TemporalScope) bool {
	return scope != nil && (scope.DataAsOf != "" || scope.SnapshotID > 0)
}

func historicalOSMMessage(scope *TemporalScope) string {
	label := "ảnh chụp đã chọn"
	if scope != nil && scope.DataAsOf != "" {
		label = "mốc " + scope.DataAsOf
	}
	return "Chưa có dữ liệu OpenStreetMap lưu trữ phù hợp với " + label + " cho yêu cầu này. Không dùng dữ liệu bản đồ đang có để thay thế."
}

// The historical path never calls the current OSM tool, even when an archive
// does not cover this locality or cannot answer the requested operation.
func (t Toolset) historicalOSMGap(ctx context.Context, route Route) (Result, error) {
	state := &MarketContext{BoundaryCode: route.BoundaryCode, OSMFeatureTypes: append([]string(nil), route.OSMFeatureTypes...)}
	result := Result{Status: "insufficient_evidence", Message: historicalOSMMessage(route.TemporalScope), Market: state}
	if route.Intent == IntentAreaVersionsComparison {
		return result, nil
	}
	if t.ListProvinces != nil {
		areas, err := t.findMarketAreas(ctx, route)
		if err != nil {
			return Result{}, err
		}
		if len(areas) == 1 {
			state.Areas = areas
			if areas[0].BoundaryCode != "" {
				state.BoundaryCode = areas[0].BoundaryCode
			}
		}
		if route.Intent == IntentOSMFeatureList && t.HistoricalOSM != nil {
			if len(areas) != 1 {
				out := pendingMarket(route, "area", "Hãy chọn một địa bàn trong bộ địa giới rồi tra danh sách của ảnh chụp.", nil)
				if len(areas) > 1 {
					out.Areas = candidateAreas(areas)
					out.Pending.AreaChoices = areas[:min(10, len(areas))]
				}
				return out, nil
			}
			if len(route.OSMFeatureTypes) == 0 {
				return clarification("Bạn muốn xem nhóm đối tượng nào trong ảnh chụp, ví dụ trường học, nhà ga hoặc bệnh viện?"), nil
			}
			scope := route.TemporalScope
			archive, err := t.HistoricalOSM(ctx, areas[0].ID, state.BoundaryCode, scope.DataAsOf, scope.SnapshotID, route.OSMFeatureTypes)
			if err != nil {
				return Result{}, err
			}
			if !archive.Available || !archive.HasPolygon || archive.SnapshotID <= 0 || (scope.SnapshotID > 0 && scope.SnapshotID != archive.SnapshotID) {
				return result, nil
			}
			observed, ok := verifiedObservationDay(archive.ObservedAt)
			if !ok || scope.DataAsOf != "" && observed > scope.DataAsOf {
				return result, nil
			}
			selected := *scope
			selected.SnapshotID, selected.BoundaryCode = archive.SnapshotID, state.BoundaryCode
			result.TemporalScope = &selected
			label := strings.TrimSpace(archive.SourceName)
			if label == "" {
				label = "OpenStreetMap"
			}
			result.Message = fmt.Sprintf("%s · %s, ngày quan sát %s. Đây là kết quả từ ảnh chụp đã lưu, không phải danh mục chính thức.", areaLabel(areas[0]), label, observed)
			if len(archive.Features) == 0 {
				result.Message += " Chưa thấy đối tượng phù hợp trong ảnh chụp này; không kết luận số lượng bằng 0."
				return result, nil
			}
			result.Status = "answered"
			result.Message += fmt.Sprintf(" Hiển thị %d đối tượng truy xuất được, không phải tổng số.", min(12, len(archive.Features)))
			if archive.Truncated || len(archive.Features) > 12 {
				result.Message += " Danh sách có giới hạn."
			}
			result.Message += " Ngày quan sát bản đồ không phải ngày cơ sở bắt đầu hoạt động."
			for _, item := range archive.Features[:min(12, len(archive.Features))] {
				e := osmEvidence(areas[0], domains.OSMFeature{OSMType: item.OSMType, OSMID: item.OSMID, FeatureType: item.FeatureType, Subtype: item.Subtype, Name: item.Name, SourceSnapshot: observed})
				e.ID = fmt.Sprintf("H%d", len(result.Evidence)+1)
				e.OSM.FeatureURL = ""
				e.CatalogText = label + " · Ngày quan sát " + observed
				result.Evidence = append(result.Evidence, e)
				result.Claims = append(result.Claims, Claim{Text: e.OSM.Label, EvidenceIDs: []string{e.ID}})
			}
		}
	}
	return result, nil
}

func verifiedObservationDay(raw string) (string, bool) {
	if len(raw) < 10 {
		return "", false
	}
	date := raw[:10]
	_, err := time.Parse(time.DateOnly, date)
	return date, err == nil
}

func (t Toolset) scopeDatedLegalRequest(ctx context.Context, route Route) (Route, *Result, error) {
	n := foldQuestion(route.Question)
	scope := route.TemporalScope
	hasDay := route.AsOf != "" && !route.legalDateDefaulted
	explicitBoundary, _ := questionBoundary(n)
	hasNamedScope := route.AreaName != "" || namedWardMention(n) || namedProvinceMention(n)
	hasExplicitScope := hasNamedScope || explicitBoundary != "" || scope != nil && scope.BoundaryAsOf != ""
	if !hasDay {
		if route.BoundaryCode == boundaryBefore2025 {
			out := clarification("Bạn muốn xét quy định có hiệu lực vào ngày nào trước sáp nhập? Ngày địa giới không thay cho ngày xét hiệu lực.")
			return route, &out, nil
		}
		if legalRelativeYear.MatchString(n) {
			out:=clarification("Hãy ghi một ngày cụ thể trong năm bạn muốn xét. Hiệu lực có thể thay đổi trong năm.")
			return route,&out,nil
		}
		if scope!=nil && scope.BoundaryAsOf!="" {
			selected,stop,err:=t.selectTemporalBoundary(ctx,route)
			if err!=nil || stop!=nil{return selected,stop,err}
			if selected.BoundaryCode==boundaryBefore2025 {
				out:=clarification("Bạn muốn xét quy định có hiệu lực vào ngày nào trước sáp nhập? Ngày địa giới không thay cho ngày xét hiệu lực.")
				return selected,&out,nil
			}
		}
		if !hasExplicitScope && t.ListProvinces!=nil && !explicitlyNationwideLegal(n) {
			probe:=route
			probe.BoundaryCode=""
			areas,err:=t.findMarketAreas(ctx,probe)
			if err!=nil{return route,nil,err}
			hasNamedScope=len(areas)>0
			hasExplicitScope=hasNamedScope
		}
		if !hasExplicitScope{return route,nil,nil}
		route.AsOf=legalDate("")
	} else if !hasExplicitScope && explicitlyNationwideLegal(n) {
		return route,nil,nil
	}
	if t.ResolveBoundaryAtDate == nil {
		if !hasExplicitScope {
			return route, nil, nil
		}
		return route, &Result{Status: "insufficient_evidence", Message: "Chưa xác minh được bộ địa giới tại ngày xét hiệu lực."}, nil
	}
	boundary, err := t.ResolveBoundaryAtDate(ctx, route.AsOf)
	if errors.Is(err, domains.ErrBoundarySetNotFound) || err == nil && boundary.Code == "" {
		if !hasExplicitScope && t.ListProvinces != nil {
			// If date metadata is absent, check for a possible locality
			// in both known catalogs only to abstain, never to borrow its ID.
			for _, code := range []string{boundaryBefore2025, boundaryAfter2025} {
				probe := route
				probe.BoundaryCode = code
				areas, e := t.findMarketAreas(ctx, probe)
				if e != nil && !errors.Is(e, domains.ErrBoundarySetNotFound) {
					return route, nil, e
				}
				if len(areas) > 0 {
					hasExplicitScope = true
					break
				}
			}
		}
		if !hasExplicitScope {
			return route, nil, nil
		}
		return route, &Result{Status: "insufficient_evidence", Message: "Chưa xác minh được bộ địa giới có hiệu lực ngày " + route.AsOf + "; không lấy địa bàn hiện tại làm đại diện."}, nil
	}
	if err != nil {
		return route, nil, err
	}
	if explicit, _ := questionBoundary(foldQuestion(route.Question)); explicit != "" && explicit != boundary.Code {
		out := clarification("Bộ địa giới trước/sau được hỏi không phù hợp với ngày xét hiệu lực. Hãy chọn lại ngày.")
		return route, &out, nil
	}
	if scope != nil && scope.BoundaryAsOf != "" {
		chosen, err := t.ResolveBoundaryAtDate(ctx, scope.BoundaryAsOf)
		if errors.Is(err, domains.ErrBoundarySetNotFound) || err == nil && chosen.Code != boundary.Code {
			out := clarification("Mốc địa giới và ngày xét hiệu lực thuộc hai phiên bản khác nhau. Hãy chọn hai mốc nhất quán.")
			return route, &out, nil
		}
		if err != nil {
			return route, nil, err
		}
	}
	// Ignore a default selector provided by the UI; resolve the locality
	// again using the version effective at the legal date.
	selected := TemporalScope{BoundaryCode: boundary.Code, BoundaryAsOf: route.AsOf}
	route.BoundaryCode, route.TemporalScope = boundary.Code, &selected
	if t.ListProvinces == nil {
		return route, nil, nil
	}
	areas, err := t.findMarketAreas(ctx, route)
	if err != nil {
		return route, nil, err
	}
	if len(areas) > 1 || len(areas) == 0 && hasNamedScope {
		out := clarification("Chưa xác định được một địa bàn tại ngày xét hiệu lực. Hãy ghi rõ tên theo bộ địa giới khi đó; không dùng mã địa bàn hiện tại.")
		out.Areas = candidateAreas(areas)
		return route, &out, nil
	}
	if len(areas) == 1 {
		route.resolvedLegalAreaID = areas[0].ID
	} else if !hasExplicitScope {
		// A day can be relevant to nationwide law without a geographic
		// selector. Remove the probe scope if it found no place.
		route.BoundaryCode,route.TemporalScope="",nil
	}
	return route, nil, nil
}

func explicitlyNationwideLegal(text string)bool{
	return hasPhrase(text,"ca nuoc","toan quoc","tren toan quoc","hieu luc tu ngay nao","co hieu luc ngay nao","co hieu luc tu khi nao")
}

func namedProvinceMention(text string) bool {
	text = " " + text + " "
	for _, generic := range []string{"quy hoach tinh", "cap tinh", "cac tinh", "nhung tinh", "cua tinh", "toan tinh", "tinh nao", "tinh do", "tinh den", "tinh theo", "thanh pho truc thuoc trung uong"} {
		text = strings.ReplaceAll(text, " "+generic+" ", " ")
	}
	return hasPhrase(strings.TrimSpace(text), "tinh", "thanh pho")
}

func (t Toolset) answerBoundaryCoverage(ctx context.Context, route Route) (Result, error) {
	if t.GetBoundaryCoverage == nil {
		return Result{Status: "insufficient_evidence", Message: "Chưa có danh mục độ phủ của bộ địa giới."}, nil
	}
	level := int16(1)
	if wardLanguage(route.Question) || hasPhrase(foldQuestion(route.Question), "cap xa") {
		level = 3
	}
	coverage, err := t.GetBoundaryCoverage(ctx, route.BoundaryCode, level)
	if errors.Is(err, domains.ErrBoundarySetNotFound) {
		return Result{Status: "insufficient_evidence", Message: "Không tìm thấy bộ địa giới đã chọn."}, nil
	}
	if err != nil {
		return Result{}, err
	}
	if coverage.AreaCount == 0 {
		return Result{Status: "insufficient_evidence", Message: "Bộ địa giới này chưa có danh mục cấp được hỏi."}, nil
	}
	selected := TemporalScope{BoundaryCode: coverage.BoundaryCode}
	if route.TemporalScope != nil {
		selected = *route.TemporalScope
		selected.BoundaryCode = coverage.BoundaryCode
	}
	out := Result{Status: "answered", TemporalScope: &selected,
		Message:  "Độ phủ cấp " + adminLevelLabel(level) + " trong " + coverage.BoundaryCode + ". Liên kết OSM là của dữ liệu đang có, không phải độ phủ lịch sử.",
		Evidence: []Evidence{{ID: "G1", Kind: "catalog", CatalogText: "Danh mục địa giới " + coverage.BoundaryCode}}}
	for _, v := range []struct {
		label string
		n     int64
	}{{"Đơn vị trong danh mục", coverage.AreaCount}, {"Đơn vị có ranh giới bản đồ", coverage.PolygonCount}, {"Đơn vị có liên kết OSM", coverage.OSMLinkedAreaCount}} {
		out.Claims = append(out.Claims, sectionClaim("Độ phủ địa giới", v.label, formatOSMCount(v.n), "G1"))
	}
	return out, nil
}

func (t Toolset) answerAreaVersionsComparison(ctx context.Context, route Route) (Result, error) {
	if route.TemporalScope != nil && route.TemporalScope.BoundaryAsOf != "" {
		return clarification("Câu hỏi so sánh cần hai bộ địa giới; bỏ ngày địa giới đơn lẻ hoặc tra từng mốc riêng."), nil
	}
	kinds := append([]string(nil), route.OSMFeatureTypes...)
	if len(kinds) == 0 {
		kinds = osmTypes(foldQuestion("đường chính, đường sắt, ga đường sắt, cảng, sân bay, khu công nghiệp, bệnh viện, trường học"))
	}
	out := Result{Status: "answered", Message: "Đối chiếu hạ tầng OpenStreetMap đang có theo hai ranh giới. Kết quả không đo hạ tầng thay đổi theo thời gian."}
	for i, side := range []struct{ code, label string }{
		{boundaryBefore2025, "Trước sáp nhập"}, {boundaryAfter2025, "Sau sáp nhập"},
	} {
		probe := route
		probe.BoundaryCode = side.code
		probe.TemporalScope = nil
		areas, err := t.findMarketAreas(ctx, probe)
		if err != nil {
			return Result{}, err
		}
		if len(areas) != 1 {
			out.Message += " " + side.label + ": chưa xác định duy nhất địa bàn theo bộ " + side.code + "."
			continue
		}
		area := areas[0]
		part, err := t.osmFacts(ctx, area, kinds, 0)
		if err != nil {
			return Result{}, err
		}
		if len(part.Claims) == 0 {
			out.Message += " " + side.label + " (" + areaLabel(area) + "): chưa có dữ liệu bản đồ đủ để đối chiếu."
			continue
		}
		prefix := "V" + strconv.Itoa(i+1) + "_"
		for _, item := range part.Evidence {
			item.ID = prefix + item.ID
			out.Evidence = append(out.Evidence, item)
		}
		for _, claim := range part.Claims {
			claim.Section = side.label + " · " + areaLabel(area)
			for j, id := range claim.EvidenceIDs {
				claim.EvidenceIDs[j] = prefix + id
			}
			out.Claims = append(out.Claims, claim)
		}
	}
	if len(out.Claims) == 0 {
		out.Status = "insufficient_evidence"
	}
	return out, nil
}
