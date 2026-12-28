package mcpbridge

import (
	"encoding/json"
	"fmt"
	"strings"

	"app/internal/assistant"
	"app/internal/mcpagent"
)

// This is only a fallback for an explicitly named locality and land-use
// layer. It does not infer answers to investment, parcel or legal questions.
func simpleLandUseQuestion(question, areaName string, layer int) bool {
	q, area := foldText(question), foldText(areaName)
	if area == "" { return false }
	prefixes := map[int][]string{
		4: {"quy hoach chi tiet", "quy hoach chi tiet dat", "quy hoach su dung dat chi tiet"},
		5: {"quy hoach chung", "quy hoach chung dat"},
		6: {"quy hoach phan khu", "quy hoach dat phan khu"},
	}
	short := area
	for _, prefix := range []string{"thanh pho ", "phuong ", "xa ", "dac khu "} {
		short = strings.TrimPrefix(short, prefix)
	}
	names := []string{area, short}
	// A type qualifier must not turn a different locality into a match.
	if short == area {
		names = append(names, "phuong "+short, "xa "+short)
	}
	for _, prefix := range prefixes[layer] {
		for _, pre := range []string{"", "thong tin ", "tong quan ", "cho toi biet "} {
			for _, sep := range []string{" ", " tai ", " cua ", " o "} {
				for _, name := range names {
					for _, suffix := range []string{"", " da nang", " tp da nang", " thanh pho da nang", " nhu the nao"} {
						if q == pre+prefix+sep+name+suffix { return true }
					}
				}
			}
		}
	}
	return false
}

// Use the same server-generated, source-checked projection as the normal
// Composer. Reassign IDs within this result, never cite raw resolver data.
func trustedLandUseFallback(question string, raw []mcpagent.Evidence) *assistant.Result {
	var chosen *mcpagent.Evidence
	var row planningAreaRow
	for i := range raw {
		item := &raw[i]
		if item.Tool != "get_planning_coverage" { continue }
		var out struct {
			planningAreaRow
			Items []planningAreaRow `json:"items"`
		}
		if json.Unmarshal(item.Data, &out) != nil || out.Status != "ok" || len(out.Items) != 1 {
			continue
		}
		r := out.Items[0]
		if r.AreaID != out.AreaID || r.LayerID != out.LayerID { continue }
		if r.BoundaryCode == "" { r.BoundaryCode = out.BoundaryCode }
		if !simpleLandUseQuestion(question, r.AreaName, r.LayerID) { continue }
		if chosen != nil { return nil } // multiple candidate lookups are ambiguous
		chosen, row = item, r
	}
	if chosen == nil || row.AreaID <= 0 || row.BoundaryCode != "vn_admin_2025_34" ||
		row.CoverageAreaKm2 == nil || row.AreaKm2 == nil || row.CoveragePct == nil { return nil }
	var groups []struct {
		Label string `json:"label"`
		AreaKm2 *float64 `json:"area_km2"`
		ShareArea *float64 `json:"share_of_area_pct"`
	}
	if json.Unmarshal(row.LandTypes, &groups) != nil || len(groups) == 0 || len(groups) > 50 { return nil }
	for _, group := range groups {
		if group.Label == "" || group.AreaKm2 == nil || *group.AreaKm2 < 0 { return nil }
	}
	out := assistant.Result{Status:"answered",Message:"Tổng hợp từ dữ liệu quy hoạch đã tra cứu. "+planningAreaCaveat}
	projectPlanningArea(*chosen, func(_ string, e assistant.Evidence) {
		e.ID = fmt.Sprintf("E%d",len(out.Evidence)+1)
		out.Evidence = append(out.Evidence,e)
	},func(_ string){})
	if len(out.Evidence) != 1+len(groups) { return nil }
	summary := fmt.Sprintf("Diện tích địa giới %s km²; diện tích phủ %s km² (%s%% địa giới).",
		datasetVNNumber(*row.AreaKm2,2),datasetVNNumber(*row.CoverageAreaKm2,2),datasetVNNumber(*row.CoveragePct,2))
	out.Claims = append(out.Claims,assistant.Claim{Section:row.AreaName+" · "+out.Evidence[0].DisplayValue,
		Label:"Độ phủ dữ liệu",Value:summary,Text:summary,EvidenceIDs:[]string{out.Evidence[0].ID}})
	for i,g := range groups {
		value := datasetVNNumber(*g.AreaKm2,2)+" km²"
		if g.ShareArea!=nil { value += " · "+datasetVNNumber(*g.ShareArea,2)+"% địa giới" }
		out.Claims=append(out.Claims,assistant.Claim{Section:"Cơ cấu loại đất quy hoạch",Label:g.Label,Value:value,
			Text:g.Label+": "+value,EvidenceIDs:[]string{out.Evidence[i+1].ID}})
	}
	return &out
}
