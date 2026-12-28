package mcpagent

import (
	"encoding/json"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"
)

// CompactComposerEvidence is a conservative, deterministic selection of already
// projected evidence for synthesis. It never retrieves, rewrites or merges a
// row. The original source IDs, data, units, period, and caveats stay intact.
// Use the complete source set for fallback/audit, and validate model citations
// against the rows actually supplied to that model pass.
//
// Direct enumeration, broad legal reading, unknown questions and CLI tool
// envelopes are deliberately left unchanged. This is not an intent router.
func CompactComposerEvidence(question string, sources []Evidence) []Evidence {
	q := composerSearchText(question)
	criteria := composerQuestionCriteria(q)
	decision := composerContains(q, "so sanh", "nen ", "chon ", "danh gia", "phan tich", "dau tu", "phu hop", "uu tien", "mo sieu thi", "mo nha may", "mo cua hang", "mo kho", "xay dung ", "khao sat")
	enumeration := composerContains(q, "tat ca", "toan bo", "day du", "liet ke", "danh sach", "xep hang", "top ")
	// Explicit commercial/industrial land questions can compact even when not
	// phrased as recommendations, but never truncate a full land-type list.
	target := composerLandTarget(q)
	focusedPlanning := criteria["planning"] && target != "" && !enumeration
	multiCriteria := decision && len(criteria) >= 2 && !enumeration
	if !focusedPlanning && !multiCriteria {
		return sources
	}

	rows := make([]composerEvidenceRow, len(sources))
	for i, source := range sources {
		if !json.Valid(source.Data) || json.Unmarshal(source.Data, &rows[i]) != nil ||
			rows[i].Kind == "" || rows[i].ID != source.ID {
			// Raw tool envelopes are not projected facts. Avoid guessing their
			// field meaning; they remain unchanged (notably the CLI path).
			return sources
		}
	}

	// Preserve individual enterprise profiles; a tool name alone cannot link
	// them to the same area/filter as a projected aggregate.

	selected := make([]composerSelectedEvidence, 0, len(sources))
	for i, row := range rows {
		source := sources[i]
		if multiCriteria && row.Kind == "catalog" && row.Observation == nil && row.Area == nil {
			switch source.Tool {
			case "search_data_catalog", "list_enterprise_catalogs", "list_planning_layers":
				// Tool schema/catalog metadata is a planning aid, not a
				// substantive comparison fact.
				continue
			}
		}
		if row.Kind == "planning" && source.Tool == "get_planning_coverage" && focusedPlanning {
			// The group label is the significant field. Do not match terms
			// elsewhere in the repeated prefix/caveat, e.g. "diện tích địa
			// giới" or "khả năng đầu tư". Summary rows are retained once per
			// area and layer as context, not as proof of target land supply.
			if group := composerPlanningGroup(row.CatalogText); group != "" && !composerLandMatches(target, group) {
				continue
			}
		}
		if multiCriteria {
			metric := composerRowMetric(row, source.Tool)
			if metric != "" && !criteria[metric] {
				// A question about population for site selection also benefits
				// from density, if retrieved. Do not infer either value.
				if !(metric == "density" && criteria["population"]) {
					continue
				}
			}
		}
		// Resolver alternatives, missingness summaries, legal excerpts, unknown
		// metrics, and accessibility rows are all retained. We never use a
		// global top-N or drop only one side of a comparable metric pair.
		selected = append(selected, composerSelectedEvidence{source: source, priority: composerEvidencePriority(row, source.Tool, criteria, target), group: composerEvidenceGroup(row, source.Tool)})
	}
	if len(selected) == 0 {
		// Explicitly recognized criteria with only unrelated rows are a
		// missing-evidence result, not a reason to send unrelated facts
		// back to the model. The authoritative full set stays with the host.
		return nil
	}
	// Prioritize substantive requested criteria before metadata and repeated
	// coverage context. Within each priority, group equal metrics/land labels
	// together so both sides of a comparison precede unrelated groups. No
	// sorting is performed for direct enumeration or unknown questions.
	sort.SliceStable(selected, func(i, j int) bool {
		if selected[i].priority != selected[j].priority {
			return selected[i].priority < selected[j].priority
		}
		return selected[i].group < selected[j].group
	})
	out := make([]Evidence, len(selected))
	for i, item := range selected {
		out[i] = item.source
	}
	return out
}

func compactComposerEvidence(question string, sources []Evidence) []Evidence {
	return CompactComposerEvidence(question, sources)
}

// Read only known projected fields for selection. This intentionally does not
// import assistant, avoiding a dependency from model orchestration into bridge.
type composerEvidenceRow struct {
	ID string `json:"id"`
	Kind string `json:"kind"`
	CatalogText string `json:"catalog_text"`
	Area *struct {
		Name string `json:"name"`
		FullName string `json:"full_name"`
	} `json:"area"`
	Observation *struct {
		IndicatorCode string `json:"indicator_code"`
		IndicatorName string `json:"indicator_name"`
	} `json:"observation"`
}

func composerSearchText(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		if unicode.Is(unicode.Mn, r) {
			continue
		}
		if r == 'đ' {
			r = 'd'
		}
		b.WriteRune(r)
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func composerContains(s string, alternatives ...string) bool {
	for _, term := range alternatives {
		if strings.Contains(s, term) {
			return true
		}
	}
	return false
}

// The vocabulary is only used to discard clearly unrelated projected rows.
// Unknown indicators or evidence types are not guessed or discarded.
func composerQuestionCriteria(q string) map[string]bool {
	c := map[string]bool{}
	if composerContains(q, "dan so", "dan cu", "quy mo dan", "nhu cau dan") {
		c["population"] = true
	}
	if composerContains(q, "mat do", "dong dan", "tap trung dan cu") {
		c["density"] = true
	}
	if composerContains(q, "thu nhap", "suc mua", "chi tieu tieu dung") {
		c["income"] = true
	}
	if composerContains(q, "dien tich dia gioi", "dien tich hanh chinh", "dien tich tu nhien", "dien tich,") ||
		(composerContains(q, "dien tich") && !composerContains(q, "quy hoach", "dat ", "mat bang")) {
		c["area"] = true
	}
	if composerContains(q, "doanh nghiep", "canh tranh", "doi thu", "sieu thi", "cua hang", "co so san xuat", "nha cung cap") {
		c["enterprise"] = true
	}
	if composerContains(q, "giao thong", "ha tang", "khoang cach", "san bay", "cang bien", "duong bo", "duong sat", "van tai", "logistics") {
		c["accessibility"] = true
	}
	if composerContains(q, "quy hoach", "loai dat", "dat thuong mai", "dat dich vu", "dat cong nghiep", "mat bang", "dat san xuat") {
		c["planning"] = true
	}
	if composerContains(q, "phap ly", "phap luat", "quy dinh", "thu tuc", "giay phep", "chinh sach", "uu dai", "moi truong") {
		c["legal"] = true
	}
	return c
}

// Distinguish the actual metric from words in the scope, caveat or source
// labels. Only recognized metric rows are eligible for pruning.
func composerRowMetric(row composerEvidenceRow, tool string) string {
	if row.Observation != nil {
		return composerMetricName(composerSearchText(row.Observation.IndicatorCode + " " + row.Observation.IndicatorName))
	}
	if row.Kind != "catalog" || row.Area == nil ||
		(tool != "query_indicators" && tool != "screen_areas") {
		return ""
	}
	text := composerSearchText(row.CatalogText)
	// Snapshot metric rows have exactly "area: metric: value ..."; ranked or
	// multi-condition rows keep full scope and should not be pruned.
	area := composerSearchText(row.Area.FullName)
	if area == "" {
		area = composerSearchText(row.Area.Name)
	}
	prefix := area + ": "
	if area == "" || !strings.HasPrefix(text, prefix) {
		return ""
	}
	tail := strings.TrimPrefix(text, prefix)
	end := strings.Index(tail, ":")
	if end <= 0 || strings.Contains(tail[:end], ",") {
		return ""
	}
	return composerMetricName(tail[:end])
}

func composerMetricName(s string) string {
	switch {
	case composerContains(s, "population_density", "mat do dan so"):
		return "density"
	case composerContains(s, "income_per_capita_annual", "thu nhap binh quan dau nguoi"):
		return "income"
	case composerContains(s, "danang_map_ward_population", "dan so trung binh") || s == "dan so" || s == "population":
		return "population"
	case composerContains(s, "dien tich tu nhien", "dien tich hanh chinh") || s == "dien tich" || s == "area" || strings.HasPrefix(s, "area "):
		return "area"
	default:
		return ""
	}
}

func composerLandTarget(q string) string {
	commercial := composerContains(q, "thuong mai", "dat dich vu", "sieu thi", "ban le", "cua hang")
	industrial := composerContains(q, "cong nghiep", "nha may", "san xuat", "kho tang", "kho bai", "logistics")
	if commercial && industrial {
		return "" // Multiple distinct land objectives: retain all groups.
	}
	if commercial {
		return "commercial"
	}
	if industrial {
		return "industrial"
	}
	return ""
}

func composerPlanningGroup(catalogText string) string {
	s := composerSearchText(catalogText)
	start := strings.Index(s, " nhom dat ")
	if start < 0 {
		return ""
	}
	group := strings.TrimSpace(s[start+len(" nhom dat "):])
	if stop := strings.Index(group, "."); stop >= 0 {
		group = group[:stop]
	}
	return group
}

func composerLandMatches(target, group string) bool {
	switch target {
	case "commercial":
		return composerContains(group, "thuong mai", "ban le", "sieu thi") || (strings.Contains(group, "dich vu") && !composerContains(group, "cong cong", "ha tang", "cong trinh"))
	case "industrial":
		return composerContains(group, "cong nghiep", "san xuat", "kho tang", "kho bai", "logistics")
	default:
		return true
	}
}

func composerEnterpriseTool(tool string) bool {
	switch tool {
	case "search_enterprises", "get_enterprise_detail", "get_enterprise_statistics", "compare_enterprise_areas":
		return true
	default:
		return false
	}
}


type composerSelectedEvidence struct {
	source Evidence
	priority int
	group string
}

func composerEvidencePriority(row composerEvidenceRow, tool string, criteria map[string]bool, target string) int {
	if metric := composerRowMetric(row, tool); metric != "" && (criteria[metric] || (metric == "density" && criteria["population"])) {
		return 0
	}
	if row.Kind == "indicator" || (row.Area != nil && (tool == "query_indicators" || tool == "screen_areas")) {
		return 1
	}
	if composerEnterpriseTool(tool) && strings.Contains(composerSearchText(row.CatalogText), "ho so khop bo loc:") {
		return 2
	}
	if row.Kind == "osm" && criteria["accessibility"] {
		return 3
	}
	if row.Kind == "planning" {
		if target != "" && composerLandMatches(target, composerPlanningGroup(row.CatalogText)) {
			return 4
		}
		return 6
	}
	if row.Kind == "legal" {
		return 5
	}
	if row.Kind == "geography" {
		return 9
	}
	return 7
}

func composerEvidenceGroup(row composerEvidenceRow, tool string) string {
	if metric := composerRowMetric(row, tool); metric != "" {
		return metric
	}
	// Same label/code across localities appears together. The exact data and
	// snapshot remain untouched and validation still checks comparable periods.
	if group := composerPlanningGroup(row.CatalogText); group != "" {
		return group
	}
	return ""
}
