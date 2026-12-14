package assistant

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"app/internal/assistant/tools"
	"app/internal/domains"
)

type OSMEvidence struct {
	FeatureID int64 `json:"feature_id,omitempty"`
	FeatureURL string `json:"feature_url,omitempty"`
	IsFeature bool `json:"is_feature,omitempty"`
	FeatureType string `json:"feature_type"`
	Label string `json:"label"`
	FeatureCount int64 `json:"feature_count"`
	LengthKM *float64 `json:"length_km,omitempty"`
	AreaKM2 *float64 `json:"area_km2,omitempty"`
	Snapshot string `json:"source_snapshot,omitempty"`
}

func (t Toolset) osmFacts(ctx context.Context, area AreaContext, types []string, requestedYear int16) (Result,error) {
	if requestedYear != 0 {
		return Result{Status:"insufficient_evidence",Message:"Kho OpenStreetMap hiện không hỗ trợ tra theo năm. Bạn có thể hỏi số liệu bản đồ hiện có."},nil
	}
	if t.GetAreaOSMSummary == nil { return Result{},errors.New("thiếu tool tổng hợp OpenStreetMap") }
	out,err := t.GetAreaOSMSummary.Execute(ctx,area.BoundaryCode,area.ID)
	if err != nil { return Result{},fmt.Errorf("tra OpenStreetMap: %w",err) }
	return formatOSMFacts(area,types,out),nil
}

func formatOSMFacts(area AreaContext, types []string, out domains.OSMSummary) Result {
	included := make(map[string]bool,len(types))
	for _, kind := range types { included[kind] = true }
	byType := make(map[string]domains.OSMSummaryItem,len(out.Items))
	for _, item := range out.Items { byType[item.FeatureType] = item }
	areaRef := tools.MarketAreaReference{ID:area.ID,Code:area.Code,Name:area.Name,FullName:area.FullName,AdminLevel:area.AdminLevel,BoundaryCode:area.BoundaryCode,ParentName:area.ParentName}
	result := Result{Status:"answered"}
	for _, concept := range osmConcepts {
		kind := string(concept.code)
		if !included[kind] { continue }
		item,ok := byType[kind]
		if !ok || item.FeatureCount <= 0 { continue }
		parts := []string{formatOSMCount(item.FeatureCount)+" đối tượng"}
		if item.LengthKM != nil && *item.LengthKM > 0 {
			parts = append(parts,approximateMeasure(*item.LengthKM,"km"))
		}
		if item.AreaKM2 != nil && *item.AreaKM2 > 0 {
			parts = append(parts,approximateMeasure(*item.AreaKM2,"km²"))
		}
		id := fmt.Sprintf("O%d",len(result.Evidence)+1)
		display := strings.Join(parts, ", ")
		result.Evidence = append(result.Evidence,Evidence{ID:id,Kind:"osm",Area:&areaRef,DisplayValue:display,OSM:&OSMEvidence{
			FeatureType:kind, Label:concept.label, FeatureCount:item.FeatureCount,
			LengthKM:item.LengthKM, AreaKM2:item.AreaKM2, Snapshot:item.SourceSnapshot,
		}})
		result.Claims=append(result.Claims,sectionClaim(osmClaimSection(concept.code),concept.label,display,id))
	}
	if len(result.Claims)==0 {
		return Result{Status:"insufficient_evidence",Message:"Chưa có bản ghi OpenStreetMap phù hợp tại "+area.Name+"; không thể kết luận số lượng bằng 0."}
	}
	result.Message = areaLabel(area)+" · OpenStreetMap"
	if out.Snapshot!="" { result.Message += " (bản "+out.Snapshot+")" }
	result.Message += ". Đây là dữ liệu bản đồ, không phải thống kê chính thức."
	return result
}

func formatOSMCount(value int64) string {
	digits := strconv.FormatInt(value,10)
	var text strings.Builder
	for i := range digits {
		if i>0 && (len(digits)-i)%3==0 { text.WriteByte('.') }
		text.WriteByte(digits[i])
	}
	return text.String()
}
