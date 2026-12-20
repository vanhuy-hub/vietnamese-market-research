package mcpbridge

import (
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

var sharedTools = []string{"resolve_admin_area", "search_data_catalog", "query_indicators"}
var domainTools = map[string][]string{
	"enterprise": {"search_enterprises","get_enterprise_detail","get_enterprise_statistics","find_enterprises_nearby","get_admin_area","search_named_osm"},
	"market": {"get_indicator_definition","list_indicator_coverage","get_area_highlights","screen_areas","list_available_years","list_boundary_sets"},
	"geography": {"resolve_admin_area_at_date","list_boundary_sets","list_provinces","list_wards","get_admin_area","get_locality_boundary","list_locality_neighbors","list_province_lineage","get_boundary_coverage"},
	"osm": {"get_area_osm_summary","list_area_osm_features","search_named_osm","list_nearby_osm","distance_to_osm","list_osm_snapshots","list_historical_osm","list_boundary_sets","rank_area_osm","get_area_osm_feature","list_osm_feature_wards"},
	"legal": {"resolve_legal_document","search_legal_evidence","list_local_legal_documents","get_legal_document","get_legal_document_section","get_investment_incentives","get_land_policy"},
	"advisory": {"evaluate_investment_candidates","get_area_investment_profile","get_infrastructure_access","get_investment_incentives","get_planning_constraints","get_environmental_constraints","get_data_coverage","search_land_prices","list_land_recovery_projects","get_area_osm_summary","search_legal_evidence","resolve_legal_document"},
	"general": {"resolve_legal_document","search_legal_evidence","get_area_osm_summary","list_area_osm_features","list_locality_neighbors","list_province_lineage","list_provinces","list_wards","get_boundary_coverage","evaluate_investment_candidates","get_indicator_definition","search_land_prices"},
}

func foldText(s string) string {
	s = strings.ReplaceAll(strings.ToLower(s), "đ", "d")
	var b strings.Builder
	for _, r := range norm.NFD.String(s) {
		if unicode.Is(unicode.Mn,r) { continue }
		if unicode.IsLetter(r) || unicode.IsDigit(r) { b.WriteRune(r) } else { b.WriteByte(' ') }
	}
	return strings.Join(strings.Fields(b.String())," ")
}

func hasWords(q string, phrases ...string) bool {
	for _, phrase := range phrases {
		if strings.Contains(" "+q+" "," "+phrase+" ") { return true }
	}
	return false
}

// This selects a small catalog, not the answer route. Ambiguous questions
// still go to Gemini with a mixed catalog rather than a clarification menu.
func chooseDomain(question, previous string) string {
	q := foldText(question)
	switch {
	case hasWords(q,"luat","dieu khoan","khoan luat","nghi dinh","nghi quyet","van ban","hieu luc","phap ly","trach nhiem doanh nghiep","trach nghiem doanh nghiep"):
		return "legal"
	case hasWords(q,"ma so thue","mst","cong ty","ho so doanh nghiep","danh muc doanh nghiep","doanh nghiep cong nghiep ho tro","liet ke doanh nghiep","tim doanh nghiep","doanh nghiep gan","danh sach doanh nghiep") ||
		(hasWords(q,"doanh nghiep") && hasWords(q,"xa","phuong","nhom nganh","co khi","det may","ban kinh") && !hasWords(q,"nam","dang hoat dong","chuoi nam")):
		return "enterprise"
	case hasWords(q,"doanh nghiep dang hoat dong","so doanh nghiep") && hasWords(q,"nam","dang hoat dong"):
		return "market"
	case hasWords(q,"dau tu","nen mo","de mo","dia diem dat kho","uu tien gia dat","gia dat","quy hoach","ra quyet dinh","danh gia phu hop","uu dai","logistics","logictic","kho lanh","kho hang","dat kho","mo kho","trung tam phan phoi","ship hang"):
		return "advisory"
	case hasWords(q,"osm","openstreetmap","benh vien","truong hoc","song ho","san bay","cang bien","cao toc","ban kinh","khu cong nghiep","co so ha tang","ha tang"):
		return "osm"
	case hasWords(q,"tiep giap","dia gioi","sap nhap","sat nhap","ma tinh","ma xa","liet ke tinh","danh sach phuong","danh sach xa","ranh gioi"):
		return "geography"
	case hasWords(q,"dan so","mat do","chi tieu","xep hang","kim ngach","grdp","fdi","van chuyen","bao nhieu doanh nghiep","ty le","chuoi nam","hang hoa"):
		return "market"
	case hasWords(q,"con","uu tien","loai","them","thay","doi","nam","truoc","sau","von","lao dong","tieu chi") && len(strings.Fields(q))<=12:
		if _, known := domainTools[previous]; known { return previous }
	}
	return "general"
}

func toolsForDomain(domain string) map[string]bool {
	if _, ok := domainTools[domain]; !ok { domain = "general" }
	out := make(map[string]bool,15)
	for _, t := range sharedTools { out[t] = true }
	for _, t := range domainTools[domain] { out[t] = true }
	return out
}
