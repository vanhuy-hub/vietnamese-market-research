package mcpquery

import (
	"context"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"

	"app/internal/assistant/tools"
	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"

	"golang.org/x/text/unicode/norm"
)

// CatalogReader uses existing parameterized sqlc reads. No SQL comes from the model.
type CatalogReader interface {
	ListAssistantIndicatorAliases(context.Context) ([]dbgen.ListAssistantIndicatorAliasesRow, error)
	ListMarketIndicatorsByCodes(context.Context, []string) ([]dbgen.ListMarketIndicatorsByCodesRow, error)
	ListAssistantIndicatorYears(context.Context, dbgen.ListAssistantIndicatorYearsParams) ([]dbgen.ListAssistantIndicatorYearsRow, error)
	ListAssistantIndicatorCoverage(context.Context, dbgen.ListAssistantIndicatorCoverageParams) ([]dbgen.ListAssistantIndicatorCoverageRow, error)
	GetMarketAreaByID(context.Context, int64) (dbgen.GetMarketAreaByIDRow, error)
}

type Service struct {
	DB          CatalogReader
	ResolveArea func(context.Context, tools.ResolveAdminAreaInput) (tools.ResolveAdminAreaOutput, error)
	Snapshot    func(context.Context, tools.GetAreaIndicatorsInput) (tools.GetAreaIndicatorsOutput, error)
	Series      func(context.Context, tools.GetIndicatorSeriesInput) (tools.GetIndicatorSeriesOutput, error)
	Rank        func(context.Context, tools.ListAreaRankingsInput) (tools.ListAreaRankingsOutput, error)
	Definition  func(context.Context, tools.GetIndicatorDefinitionInput) (tools.GetIndicatorDefinitionOutput, error)
	ListWards   func(context.Context, string, string) ([]domains.WardSummary, error)
}

type Issue struct {
	Code      string                     `json:"code"`
	Area      string                     `json:"area,omitempty"`
	Indicator string                     `json:"indicator,omitempty"`
	Year      int16                      `json:"year,omitempty"`
	Message   string                     `json:"message"`
	Options   []tools.AdminAreaCandidate `json:"options,omitempty"`
}

type Coverage struct {
	AreaID    int64   `json:"area_id"`
	Indicator string  `json:"indicator"`
	Years     []int16 `json:"years"`
}

type CatalogInput struct {
	Query              string   `json:"query" jsonschema:"Tên hoặc cụm tìm chỉ tiêu, ví dụ luồng hàng hoặc freight_volume"`
	Areas              []string `json:"areas,omitempty" jsonschema:"Tối đa 4 tên địa bàn; xã/phường có thể ghi Tên, Tỉnh để phân biệt"`
	Domain             string   `json:"domain,omitempty" jsonschema:"Mã domain, nếu đã biết"`
	BoundaryCode       string   `json:"boundary_code,omitempty"`
	IncludeDefinitions bool     `json:"include_definitions,omitempty" jsonschema:"Lấy thêm nguồn và phương pháp tổng hợp cho tối đa 5 kết quả đầu"`
	Limit              int      `json:"limit,omitempty" jsonschema:"Số kết quả, từ 1 đến 12; mặc định 5"`
}

type CatalogEntry struct {
	Indicator   tools.IndicatorDefinitionOutput         `json:"indicator"`
	MatchedTerm string                                  `json:"matched_term"`
	Sources     []tools.IndicatorSourceDefinitionOutput `json:"sources,omitempty"`
	Aggregation *tools.IndicatorAggregationOutput       `json:"aggregation,omitempty"`
}

type CatalogResult struct {
	Matches  []CatalogEntry              `json:"matches"`
	Areas    []tools.MarketAreaReference `json:"areas,omitempty"`
	Coverage []Coverage                  `json:"coverage,omitempty"`
	Issues   []Issue                     `json:"issues,omitempty"`
}

type rankedTerm struct {
	Code  string
	Term  string
	Score int
}

func (s Service) Search(ctx context.Context, in CatalogInput) (CatalogResult, error) {
	out := CatalogResult{Matches: []CatalogEntry{}}
	query := normalize(in.Query)
	limit := in.Limit
	if limit == 0 {
		limit = 5
	}
	if query == "" || utf8.RuneCountInString(in.Query) > 160 || limit < 1 || limit > 12 ||
		len(in.Areas) > 4 || len(in.BoundaryCode) > 100 || len(in.Domain) > 100 {
		out.Issues = []Issue{{Code: "invalid_input", Message: "Cần từ khóa hợp lệ, tối đa 4 địa bàn và limit từ 1 đến 12."}}
		return out, nil
	}
	aliases, err := s.DB.ListAssistantIndicatorAliases(ctx)
	if err != nil {
		return out, err
	}
	matches := matchTerms(aliases, query)
	if len(matches) == 0 {
		out.Issues = []Issue{{Code: "no_catalog_match", Message: "Không tìm thấy chỉ tiêu theo từ khóa này; không có nghĩa toàn bộ kho không có dữ liệu liên quan."}}
		return out, nil
	}
	codes := make([]string, 0, len(matches))
	for _, hit := range matches {
		codes = append(codes, hit.Code)
	}
	defs, err := s.DB.ListMarketIndicatorsByCodes(ctx, codes)
	if err != nil {
		return out, err
	}
	byCode := make(map[string]dbgen.ListMarketIndicatorsByCodesRow, len(defs))
	for _, d := range defs {
		byCode[d.Code] = d
	}
	selected := make([]string, 0, limit)
	domain := strings.TrimSpace(in.Domain)
	for _, hit := range matches {
		d, ok := byCode[hit.Code]
		if !ok || (domain != "" && !strings.EqualFold(domain, d.Domain)) {
			continue
		}
		entry := CatalogEntry{Indicator: tools.IndicatorDefinitionOutput{
			ID: d.ID, Code: d.Code, Name: d.Name, Domain: d.Domain, Description: clip(d.Description, 360),
			DefaultUnit: d.DefaultUnit, HigherIsBetter: d.HigherIsBetter,
		}, MatchedTerm: hit.Term}
		if in.IncludeDefinitions && len(out.Matches) < 5 {
			detail, err := s.Definition(ctx, tools.GetIndicatorDefinitionInput{IndicatorCode: d.Code})
			if err != nil {
				if ctx.Err() != nil {
					return out, ctx.Err()
				}
				out.Issues = append(out.Issues, Issue{Code: "definition_unavailable", Indicator: d.Code, Message: "Chưa đọc được nguồn/định nghĩa chi tiết."})
			} else {
				entry.Sources = detail.Sources[:min(len(detail.Sources), 3)]
				entry.Aggregation = detail.Aggregation
			}
		}
		out.Matches = append(out.Matches, entry)
		selected = append(selected, d.Code)
		if len(out.Matches) >= limit {
			break
		}
	}
	if len(selected) == 0 {
		out.Issues = append(out.Issues, Issue{Code: "no_catalog_match", Message: "Không có kết quả trong domain đã chọn."})
		return out, nil
	}
	out.Areas, out.Issues = s.resolveAreas(ctx, in.Areas, strings.TrimSpace(in.BoundaryCode), out.Issues)
	if len(out.Areas) > 0 {
		out.Coverage, err = s.coverage(ctx, out.Areas, selected)
		if err != nil {
			return out, err
		}
	}
	return out, nil
}

func matchTerms(rows []dbgen.ListAssistantIndicatorAliasesRow, query string) []rankedTerm {
	best := map[string]rankedTerm{}
	for _, r := range rows {
		term := normalize(r.NormalizedAlias)
		if term == "" {
			continue
		}
		n := utf8.RuneCountInString(term)
		score := 0
		switch {
		case term == query:
			score = 1000 + n
		case containsPhrase(query, term) && n >= 3:
			score = 500 + n
		case containsPhrase(term, query):
			score = 300 - min(n, 100)
		}
		prior := best[r.Code]
		if score > 0 && (score > prior.Score || (score == prior.Score && r.NormalizedAlias < prior.Term)) {
			best[r.Code] = rankedTerm{Code: r.Code, Term: clip(r.NormalizedAlias, 160), Score: score}
		}
	}
	out := make([]rankedTerm, 0, len(best))
	for _, hit := range best {
		out = append(out, hit)
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score == out[j].Score {
			return out[i].Code < out[j].Code
		}
		return out[i].Score > out[j].Score
	})
	return out
}

func containsPhrase(s, phrase string) bool {
	return strings.Contains(" "+s+" ", " "+phrase+" ")
}

func normalize(s string) string {
	var b strings.Builder
	for _, r := range norm.NFD.String(strings.ToLower(s)) {
		switch {
		case unicode.Is(unicode.Mn, r):
		case r == 'đ':
			b.WriteByte('d')
		case unicode.IsLetter(r) || unicode.IsDigit(r):
			b.WriteRune(r)
		default:
			b.WriteByte(' ')
		}
	}
	return strings.Join(strings.Fields(b.String()), " ")
}

func clip(s string, maxRunes int) string {
	for i := range s {
		if maxRunes == 0 {
			return s[:i] + "…"
		}
		maxRunes--
	}
	return s
}

func (s Service) resolveAreas(ctx context.Context, names []string, boundary string, issues []Issue) ([]tools.MarketAreaReference, []Issue) {
	areas := make([]tools.MarketAreaReference, 0, len(names))
	seen := make(map[int64]bool, len(names))
	for _, input := range names {
		label := strings.TrimSpace(input)
		name, parent, _ := strings.Cut(label, ",")
		name, parent = strings.TrimSpace(name), strings.TrimSpace(parent)
		if utf8.RuneCountInString(name) < 2 || utf8.RuneCountInString(label) > 120 || strings.ContainsAny(label, "%_") {
			issues = append(issues, Issue{Code: "invalid_area", Area: clip(label, 120), Message: "Tên địa bàn không hợp lệ."})
			continue
		}
		result, err := s.ResolveArea(ctx, tools.ResolveAdminAreaInput{Query: name, BoundaryCode: boundary, Limit: 20})
		if err != nil {
			issues = append(issues, Issue{Code: "area_lookup_failed", Area: label, Message: "Chưa phân giải được địa bàn hoặc bộ địa giới."})
			continue
		}
		candidates := exactAreas(result.Candidates, name, parent)
		if len(candidates) != 1 {
			issue := Issue{Code: "area_not_resolved", Area: label, Message: "Chưa khớp chính xác tên địa bàn; không tự chọn kết quả gần đúng."}
			if len(candidates) > 1 {
				issue.Code = "ambiguous_area"
				issue.Message = "Có nhiều địa bàn cùng tên; cần bổ sung tên tỉnh hoặc cấp hành chính."
			} else {
				candidates = result.Candidates
			}
			issue.Options = candidates[:min(len(candidates), 8)]
			issues = append(issues, issue)
			continue
		}
		c := candidates[0]
		if seen[c.ID] {
			issues = append(issues, Issue{Code: "duplicate_area", Area: label, Message: "Địa bàn này trùng với một vế khác."})
			continue
		}
		m, err := s.DB.GetMarketAreaByID(ctx, c.ID)
		if err != nil {
			issues = append(issues, Issue{Code: "area_lookup_failed", Area: label, Message: "Không đọc được bộ địa giới của địa bàn."})
			continue
		}
		a := tools.MarketAreaReference{ID: m.ID, Code: m.Code, Name: m.Name, FullName: m.FullName,
			AdminLevel: m.AdminLevel, AdminType: m.AdminType, BoundarySetID: m.BoundarySetID,
			BoundaryCode: m.BoundaryCode, BoundaryName: m.BoundaryName}
		if c.ParentName != nil {
			a.ParentName = *c.ParentName
		}
		seen[c.ID] = true
		areas = append(areas, a)
	}
	return areas, issues
}

func exactAreas(candidates []tools.AdminAreaCandidate, name, parent string) []tools.AdminAreaCandidate {
	var out []tools.AdminAreaCandidate
	n, p := normalize(name), normalize(parent)
	for _, c := range candidates {
		if n != normalize(c.Name) && n != normalize(c.FullName) {
			continue
		}
		if p != "" && (c.ParentName == nil || p != normalize(*c.ParentName)) {
			continue
		}
		out = append(out, c)
	}
	return out
}

func (s Service) coverage(ctx context.Context, areas []tools.MarketAreaReference, codes []string) ([]Coverage, error) {
	ids := make([]int64, 0, len(areas))
	for _, a := range areas {
		ids = append(ids, a.ID)
	}
	rows, err := s.DB.ListAssistantIndicatorYears(ctx, dbgen.ListAssistantIndicatorYearsParams{
		AreaIds: ids, IndicatorCodes: codes, NotAfterYear: 2200,
	})
	if err != nil {
		return nil, err
	}
	type key struct {
		AreaID int64
		Code   string
	}
	byKey := map[key][]int16{}
	for _, row := range rows {
		k := key{row.AreaID, row.Code}
		byKey[k] = append(byKey[k], row.PeriodYear)
	}
	var result []Coverage
	for _, a := range areas {
		for _, code := range codes {
			years := byKey[key{a.ID, code}]
			if years == nil {
				years = []int16{}
			}
			result = append(result, Coverage{AreaID: a.ID, Indicator: code, Years: years})
		}
	}
	return result, nil
}
