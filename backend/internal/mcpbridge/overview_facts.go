package mcpbridge

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"app/internal/assistant"
	"app/internal/mcpagent"
)

var overviewSectionOrder = map[string]int{
	"Hành chính": 0,
	"Dân số và diện tích": 1,
	"Cơ sở hạ tầng": 2,
	"Tài nguyên thiên nhiên": 3,
	"Chỉ số kinh tế nổi bật": 4,
}

// Only deterministic facts from our MCP server may enter the direct answer.
// Preserve structured claims, but reassign all source IDs and validate each
// reference before rendering; model-authored text never enters this path.
func normalizeOverview(item mcpagent.Evidence) (assistant.Result,bool) {
	var raw assistant.Result
	if item.Tool!="get_area_overview" || json.Unmarshal(item.Data,&raw)!=nil ||
		raw.Status!="answered" || len(raw.Claims)==0 || len(raw.Evidence)==0 || len(raw.Evidence)>80 || len(raw.Claims)>80 {
		return assistant.Result{},false
	}
	out:=assistant.Result{Status:"answered",Intent:assistant.IntentLocalityOverview,Message:raw.Message}
	ids:=map[string]string{}
	used:=map[string]bool{}
	for _, row:=range raw.Evidence {
		if row.ID=="" || ids[row.ID]!="" || row.Kind=="" { return assistant.Result{},false }
		ids[row.ID]=fmt.Sprintf("E%d",len(ids)+1)
	}
	for _, claim:=range raw.Claims {
		if _,ok:=overviewSectionOrder[claim.Section];!ok || len(claim.EvidenceIDs)==0 ||
			strings.TrimSpace(claim.Label)=="" || strings.TrimSpace(claim.Value)=="" {
			return assistant.Result{},false
		}
		for _, id:=range claim.EvidenceIDs {
			if ids[id]=="" { return assistant.Result{},false }
			used[id]=true
		}
	}
	for _, row:=range raw.Evidence {
		if !used[row.ID] { continue }
		row.ID=ids[row.ID]
		out.Evidence=append(out.Evidence,row)
	}
	for _, claim:=range raw.Claims {
		mapped:=make([]string,0,len(claim.EvidenceIDs))
		for _, id:=range claim.EvidenceIDs { mapped=append(mapped,ids[id]) }
		claim.EvidenceIDs=mapped
		if strings.TrimSpace(claim.Text)=="" { claim.Text=claim.Label+": "+claim.Value }
		out.Claims=append(out.Claims,claim)
	}
	sort.SliceStable(out.Claims,func(i,j int)bool {
		return overviewSectionOrder[out.Claims[i].Section]<overviewSectionOrder[out.Claims[j].Section]
	})
	return out,true
}

func projectOverview(item mcpagent.Evidence,add func(string,assistant.Evidence),note func(string)) {
	if result,ok:=normalizeOverview(item);ok {
		for _, row:=range result.Evidence { add(item.Tool,row) }
		note(result.Message)
		return
	}
	var result assistant.Result
	if json.Unmarshal(item.Data,&result)==nil && result.Message!="" {
		note(result.Message)
	} else {
		note("Chưa tìm được dữ liệu tổng quan địa phương có nguồn hợp lệ.")
	}
}

func singleTrustedOverview(raw []mcpagent.Evidence) *assistant.Result {
	var result *assistant.Result
	count:=0
	for _, item:=range raw {
		if item.Tool!="get_area_overview" { continue }
		count++
		if parsed,ok:=normalizeOverview(item);ok { result=&parsed }
	}
	// Multiple locality lookups (including invalid scopes) are not an
	// unambiguous single-locality overview. Leave them to normal composition.
	if count!=1 { return nil }
	return result
}
