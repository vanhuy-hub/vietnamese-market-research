package mcpbridge

import (
	"strings"
	"fmt"
	"regexp"

	"app/internal/assistant"
)

// Conditional recommendations are a separate kind of claim. They may combine
// verified observations for qualitative interpretation, but never grant a
// license/benefit, invent ROI, or promote a tool's metadata to a market fact.
// The ordinary numerical validator is still run before this check.
func validateConditionalClaim(question,kind,text string,ids []string,available map[string]assistant.Evidence,provenance map[string]string)bool {
	return conditionalClaimRejectionReason(question,kind,text,ids,available,provenance)==""
}

func conditionalClaimRejectionReason(question,kind,text string,ids []string,available map[string]assistant.Evidence,provenance map[string]string)string {
	q,t:=foldText(question),foldText(text)
	if !hasWords(q,"phan tich","so sanh","dau tu","nen","mo","lua chon","chon","tiem nang","danh gia","co hoi","khao sat","goi y","de xuat","xu huong","y nghia","tai sao","nhan dinh") {return "analysis_intent_required"}
	if !hasWords(t,"neu","xet rieng","voi muc tieu","voi uu tien","co the","dang khao sat","goi y","dau hieu","chi bao","tham khao","chua du","can xac minh","nen khao sat","uu tien khao sat") {return "conditional_language_required"}
	// A recommendation about where to investigate is not a guarantee that
	// the project is feasible, legal, profitable or entitled to incentives.
	if hasWords(t,"chac chan","dam bao loi nhuan","se co loi nhuan","chac chan sinh loi","doanh thu du kien","ty suat loi nhuan","bao dam cap phep","duoc cap phep xay dung","du an du dieu kien","duoc huong uu dai","duoc mien thue","khong vuong quy hoach","khong co canh tranh","khong co doi thu") {
		return "investment_guarantee_or_eligibility_claim"
	}
	substantive:=false
	comparable:=map[string]map[int64]bool{}
	addComparable:=func(key string, areaID int64){
		if comparable[key]==nil {comparable[key]=map[int64]bool{}}
		comparable[key][areaID]=true
	}
	for _,id:=range ids {
		row,ok:=available[id];if !ok {return "unknown_citation"}
		tool:=provenance[id]
		// Trust typed observations and explicit projected data results only.
		// Legal excerpts alone cannot establish commercial demand or site
		// feasibility; document reading still uses ordinary fact claims.
		valid:=false
		snapshotKeys:=conditionalWardSnapshotKeys(row,tool)
		if len(snapshotKeys)>0 {valid=true}
		if row.Observation!=nil && row.Area!=nil && row.Observation.IndicatorCode!="" {
			switch tool {case "query_indicators","get_area_indicators","get_indicator_series","screen_areas","list_area_rankings","get_area_highlights","get_area_overview":valid=true}
		}
		if row.OSM!=nil {
			switch tool {case "get_area_osm_summary","list_area_osm_features","search_named_osm","list_nearby_osm","get_area_osm_feature","get_area_overview":valid=true}
		}
		if strings.TrimSpace(row.CatalogText)!="" || strings.TrimSpace(row.DisplayValue)!="" {
			switch tool {case "compare_enterprise_areas","get_enterprise_statistics","rank_enterprise_wards","search_enterprises","query_dataset","analyze_area_accessibility","get_planning_coverage","search_planning_projects","get_area_investment_profile","get_infrastructure_access":valid=true}
		}
		if row.AdvisoryReport!=nil && tool=="evaluate_investment_candidates" {valid=true}
		if valid {
			substantive=true
			if row.Area!=nil && row.Area.ID>0 {
				for _,key:=range snapshotKeys {addComparable(key,row.Area.ID)}
				if o:=row.Observation;o!=nil && o.IndicatorCode!="" && o.Unit!="" && row.Area.BoundaryCode!="" {
					key:=fmt.Sprintf("indicator:%s:%d:%s:%s:%d:%s",o.IndicatorCode,o.Year,foldText(o.Unit),normalizedDimensions(o.Dimensions),row.Area.AdminLevel,row.Area.BoundaryCode)
					addComparable(key,row.Area.ID)
				}
				if o:=row.OSM;o!=nil && o.FeatureType!="" && o.Snapshot!="" && row.Area.BoundaryCode!="" {
					key:=fmt.Sprintf("osm:%s:%s:%d:%s",o.FeatureType,o.Snapshot,row.Area.AdminLevel,row.Area.BoundaryCode)
					addComparable(key,row.Area.ID)
				}
			}
		}
	}
	if !substantive {return "substantive_citation_required"}
	// On explicit locality alternatives do not select a winner from one
	// locality's data only. A server-scored advisory report has its own
	// candidate comparison and may be used without per-row Area references.
	if kind=="recommendation" && (hasWords(q,"so sanh","giua","nen chon") || strings.Contains(strings.ToLower(question)," hay ")) {
		hasComparison:=false
		for _, group:=range comparable {if len(group)>=2 {hasComparison=true}}
		for _,id:=range ids {
			e:=available[id]
			if provenance[id]=="evaluate_investment_candidates" && e.AdvisoryReport!=nil && len(e.AdvisoryReport.Candidates)>=2 {hasComparison=true}
			// Do not count unrelated geographic rows as comparison
			// evidence for a catalog result that lacks an area/metric pair.
		}
		if !hasComparison {return "comparable_area_pair_required"}
	}
	return ""
}


// Only guard clear investment recommendations in an investment/choice
// question; ordinary factual descriptions and legal citations are unaffected.
func isPrescriptiveInvestmentClaim(question,text string)bool {
	q,t:=foldText(question),foldText(text)
	return hasWords(q,"dau tu","nen chon","nen mo","de mo","lua chon","khao sat","tiem nang") &&
		hasWords(t,"nen dau tu","nen chon","nen mo","nen uu tien","uu tien khao sat","dang khao sat truoc","goi y chon","khuyen nghi chon")
}


// Ward snapshot projectors intentionally keep non-annual rows as CatalogText.
// Recognize only their exact population/density fact shape, explicit source
// and snapshot label. Do not parse arbitrary catalog descriptions, ranking
// coverage counts, or mix snapshot statistics with annual observations.
var wardSnapshotFactRE=regexp.MustCompile(`(?i)(?:^|[:;,]\s*)(Dân số|Mật độ dân số):\s*([0-9][0-9.,]*)\s+(người(?:/km²|/km2)?)\s*\((Bản chụp [^,;()]+), chưa rõ kỳ thống kê; nguồn ([^()]+?)(?:\s+\(chưa rõ kỳ thống kê\))?\)`)
var legacyWardSnapshotFactRE=regexp.MustCompile(`(?i)(Mật độ dân số|Dân số):\s*([0-9][0-9.,]*)\s+(người(?:/km²|/km2)?)(?:[;. ]|$)`)
var legacyWardSnapshotPeriodRE=regexp.MustCompile(`(?i)\. (Bản chụp [^,.;()]+), chưa rõ kỳ thống kê\. Nguồn: (.+)\.$`)

func conditionalWardSnapshotKeys(row assistant.Evidence,tool string) []string {
	if (tool!="query_indicators" && tool!="screen_areas") || row.Kind!="catalog" || row.Observation!=nil || row.Area==nil || row.Area.ID<=0 || row.Area.AdminLevel!=3 || row.Area.BoundaryCode!="vn_admin_2025_34" {return nil}
	text:=strings.TrimSpace(row.CatalogText)
	name:=fallbackAreaName(row.Area)
	if name=="" || (!strings.HasPrefix(text,name+":") && !strings.HasPrefix(text,name+" thỏa tất cả điều kiện:")) || strings.ContainsAny(text,"{}[]") {return nil}
	var keys []string
	seen:=map[string]bool{}
	add:=func(metric,value,unit,period,source string){
		if _,ok:=statedNumber(value);!ok {return}
		metric=foldText(metric);unit=strings.ToLower(unit)
		switch metric {
		case "dan so":
			if unit!="người" {return}
			metric="danang_map_ward_population"
		case "mat do dan so":
			if unit!="người/km²" && unit!="người/km2" {return}
			metric="danang_map_ward_population_density";unit="người/km²"
		default:return
		}
		if strings.TrimSpace(source)=="" || strings.TrimSpace(period)=="" {return}
		key:=fmt.Sprintf("ward_snapshot:%s:%s:%s:%s:%s",metric,unit,foldText(period),foldText(source),row.Area.BoundaryCode)
		if !seen[key] {seen[key]=true;keys=append(keys,key)}
	}
	for _,m:=range wardSnapshotFactRE.FindAllStringSubmatch(text,-1) {
		add(m[1],m[2],m[3],m[4],m[5])
	}
	// Older snapshot-screen projector emits one shared period/source after
	// the metrics. Require the complete structured suffix and known tool.
	if tool=="screen_areas" && len(keys)==0 {
		if period:=legacyWardSnapshotPeriodRE.FindStringSubmatch(text);len(period)==3 {
			for _,m:=range legacyWardSnapshotFactRE.FindAllStringSubmatch(text,-1) {add(m[1],m[2],m[3],period[1],period[2])}
		}
	}
	return keys
}
