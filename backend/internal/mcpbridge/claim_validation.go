package mcpbridge

import (
	"encoding/json"
	"math"
	"regexp"
	"strconv"
	"strings"

	"app/internal/assistant"
)

var pairedClauses = regexp.MustCompile(`[;\n]|,\s+`)
var expressedYear = regexp.MustCompile(`(?i)(?:năm|nam)\s+([12][0-9]{3})`)
var numberPattern = regexp.MustCompile(`[0-9]+(?:[.,][0-9]+)*`)
var groupedVN = regexp.MustCompile(`^[0-9]{1,3}(?:\.[0-9]{3})+$`)

func statedNumber(s string) (float64, bool) {
	if strings.Contains(s,",") {
		s = strings.ReplaceAll(strings.ReplaceAll(s,".",""),",",".")
	} else if groupedVN.MatchString(s) {
		s = strings.ReplaceAll(s,".","")
	}
	v, err := strconv.ParseFloat(s,64)
	return v, err==nil
}

func displayMatches(n float64, token string, factual float64) bool {
	digits := 0
	if idx := strings.LastIndex(token,","); idx>=0 {
		digits=len(token)-idx-1
	} else if !groupedVN.MatchString(token) {
		if idx := strings.LastIndex(token,"."); idx>=0 { digits=len(token)-idx-1 }
	}
	if digits>2 { return math.Abs(n-factual)<1e-8 }
	scale := math.Pow10(digits)
	return math.Abs(n-math.Round(factual*scale)/scale)<1e-8
}

func normalizedDimensions(raw json.RawMessage) string {
	var value map[string]any
	if json.Unmarshal(raw,&value)!=nil || len(value)==0 { return "" }
	data, _ := json.Marshal(value)
	return string(data)
}

// Numerical assertions are deliberately conservative. Unsupported rescaling,
// ratios and deltas are dropped; server-produced rows can still be presented.
func validateClaim(text string, ids []string, available map[string]assistant.Evidence) bool {
	return claimRejectionReason(text, ids, available) == ""
}

// claimRejectionReason returns fixed diagnostic codes; it never includes data
// from the claim, the question, or the actual unsupported numeric value.
func claimRejectionReason(text string, ids []string, available map[string]assistant.Evidence) string {
	if len(ids)==0 { return "missing_citation" }
	var facts, metrics []assistant.Evidence
	for _, id := range ids {
		e, ok := available[id]
		if !ok { return "unknown_citation" }
		facts=append(facts,e)
		if e.Observation!=nil { metrics=append(metrics,e) }
	}
	q := foldText(text)
	// Planning snapshot evidence is not a parcel/permit/legal eligibility determination.
	hasPlanning := false
	for _, row := range facts { if row.Kind == "planning" { hasPlanning = true; break } }
	if hasPlanning && hasWords(q,"duoc phep xay dung","du dieu kien cap phep","duoc cap phep","du an du dieu kien","khong vuong quy hoach","khong co quy hoach","duoc chuyen muc dich","chac chan duoc dau tu","quy hoach dang co hieu luc") && !hasWords(q,"khong xac nhan","chua xac nhan","chua the ket luan","khong ket luan","khong du can cu","khong chung minh","khong khang dinh") { return "planning_claim_exceeds_snapshot" }
	hasSourceOnly, hasVerifiedLegal := false, false
	for _, row := range facts {
		if row.Legal==nil { continue }
		if row.Legal.DateRank<0 { hasSourceOnly=true } else if row.Legal.DateRank==0 { hasVerifiedLegal=true }
	}
	if hasSourceOnly && !hasVerifiedLegal &&
		hasWords(q,"dang co hieu luc","van con hieu luc","dang ap dung cho","du an du dieu kien","chac chan duoc huong","du an duoc huong") {
		return "legal_applicability_unverified"
	}
	tokens := numberPattern.FindAllString(text,-1)
	if len(tokens)==0 { return "" }
	if len(metrics)==0 {
		var refs []string
		for _, e := range facts {
			if e.Legal!=nil {
				refs=append(refs,e.Legal.DocumentNumber,e.Legal.Article,e.Legal.Clause,e.Legal.Content,e.Legal.EffectiveFrom,e.Legal.IssuedAt)
			}
			if e.Area!=nil { refs=append(refs,e.Area.Code) }
			if e.OSM!=nil || e.CatalogText!="" { refs=append(refs,e.DisplayValue,e.CatalogText) }
		}
		supported:=map[string]bool{}
		for _, v := range numberPattern.FindAllString(strings.Join(refs," "),-1) { supported[v]=true }
		for _, token := range tokens { if !supported[token] { return "numeric_literal_not_in_citation" } }
		return ""
	}

	comparison := hasWords(q,"cao hon","thap hon","nhieu hon","it hon","lon hon","nho hon","gap","chenh lech","so voi","lan luot","tang","giam","hon","kem")
	if comparison && len(metrics)>1 {
		first:=metrics[0]
		for _, row:=range metrics[1:] {
			a,b:=first.Observation,row.Observation
			if a.IndicatorCode!=b.IndicatorCode || a.Year!=b.Year || foldText(a.Unit)!=foldText(b.Unit) ||
				normalizedDimensions(a.Dimensions)!=normalizedDimensions(b.Dimensions) { return "incompatible_indicator_period_unit_dimensions" }
			if first.Area!=nil && row.Area!=nil && (first.Area.AdminLevel!=row.Area.AdminLevel ||
				first.Area.BoundaryCode!=row.Area.BoundaryCode) { return "incompatible_boundary_or_admin_level" }
		}
	}
	var named []assistant.Evidence
	namedPlaces:=map[string]bool{}
	for _, row:=range metrics {
		if row.Area==nil { continue }
		short, full:=foldText(row.Area.Name),foldText(row.Area.FullName)
		if (short!="" && hasWords(q,short)) || (full!="" && hasWords(q,full)) {
			named=append(named,row)
			if short=="" { short=full }
			namedPlaces[short]=true
		}
	}
	if len(namedPlaces)>1 {
		// Bind each explicit number to its own locality clause. Never match
		// swapped numbers by looking across the union of the cited rows.
		clauses:=pairedClauses.Split(text,-1)
		if len(clauses)<2 { return "multi_area_numeric_clause_missing" }
		for _, part:=range clauses {
			if !numberPattern.MatchString(part) { continue }
			place:=foldText(part)
			bound:=map[string]bool{}
			for name:=range namedPlaces { if hasWords(place,name) { bound[name]=true } }
			if len(bound)!=1 { return "ambiguous_numeric_area_binding" }
			if reason:=claimRejectionReason(part,ids,available); reason!="" { return reason }
		}
		return ""
	}
	candidates:=metrics
	if len(named)>0 { candidates=named }
	for _, match:=range expressedYear.FindAllStringSubmatch(text,-1) {
		year, _:=strconv.Atoi(match[1])
		found:=false
		for _, row:=range candidates { if int(row.Observation.Year)==year { found=true } }
		if !found { return "unsupported_observation_year" }
	}
	// Annual resident income is not a monthly salary or GRDP indicator.
	incomeOnly:=len(candidates)>0
	for _, row:=range candidates { if row.Observation.IndicatorCode!="income_per_capita_annual" { incomeOnly=false;break } }
	if incomeOnly && hasWords(q,"thu nhap thang","thu nhap binh quan thang","luong thang","dong nguoi thang","moi thang","grdp") { return "annual_income_unit_or_metric_mismatch" }
	for _, unit:=range []string{"trieu dong nguoi nam","trieu dong","nguoi tren km","nguoi km","trieu tan","trieu usd","ty dong","ha","km","tan","nguoi","doanh nghiep"} {
		if !hasWords(q,unit) { continue }
		// Treat labels such as 'doanh nghiệp đang hoạt động' as labels, not units,
		// unless immediately preceded by a numeric literal.
		if !regexp.MustCompile(`(?i)[0-9] +`+regexp.QuoteMeta(unit)+`\b`).MatchString(q) { continue }
		known:=false
		for _, row:=range candidates { if hasWords(foldText(row.Observation.Unit),unit) { known=true } }
		if !known { return "unsupported_observation_unit" }
		break
	}
	// Every literal must be a sourced observation, its year, or a server-provided rank.
	for _, token:=range tokens {
		n,ok:=statedNumber(token)
		if !ok { return "invalid_numeric_literal" }
		found:=false
		for _, row:=range candidates {
			o:=row.Observation
			if n==float64(o.Year) || displayMatches(n,token,o.Value) { found=true;break }
			if strings.HasPrefix(row.DisplayValue,"Hạng ") {
				rank:=numberPattern.FindString(row.DisplayValue)
				if rank==token && hasWords(q,"hang "+rank) { found=true;break }
			}
		}
		if !found { return "unsupported_observation_value" }
	}
	// If quantities were explicitly given with a known unit, don't allow
	// a different unit or an invented year to stand in for it.
	if strings.Contains(text,"%") {
		known:=false
		for _, row:=range candidates { if strings.Contains(row.Observation.Unit,"%") { known=true } }
		if !known { return "unsupported_percentage" }
	}
	return ""
}
