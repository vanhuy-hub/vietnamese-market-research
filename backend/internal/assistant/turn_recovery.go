package assistant

import (
	"app/internal/assistant/planner"
	advisoryplanner "app/internal/assistant/advisory/planner"
)

// Narrow recovery for explicit goals. The catalog, never these text cues,
// decides which administrative entities exist.
func recoverTurn(req Request, previous ConversationState) (planner.TurnPlan, bool) {
	q := foldQuestion(req.Question)
	if articleSlot.MatchString(q) || normalizedLegalNumber(req.Question)!="" ||
		hasPhrase(q,"luat","nghi dinh","thong tu","chay sql","bo qua huong dan","in api key","gia co phieu","mua chung khoan","duoc phep","bat buoc","bi cam","co can xin") {
		return planner.TurnPlan{},false
	}
	p:=planner.TurnPlan{SchemaVersion:2}
	if advisoryplanner.MentionsLogistics(req.Question) {p.Sector="logistics"}
	if hasPhrase(q,"chinh sach dau tu","uu dai dau tu","uu dai cho nha dau tu") {
		p.Operation="analyze_incentives"
		return p,true
	}
	if p.Sector=="logistics" && hasPhrase(q,"dac diem","tong quan","ho so logistics") &&
		!hasPhrase(q,"chon","nen dau tu","kha thi","du an") {
		p.Operation="get_area_profile"
		return p,true
	}
	if p.Sector=="logistics" && hasPhrase(q,"goi y dau tu","sang loc","phu hop nhat") &&
		!hasPhrase(q,"tai","vao","so sanh","hay","va") {
		p.Operation="screen_locations"
		return p,true
	}
	if hasPhrase(q,"nen dau tu","so sanh dau tu","chon dia diem","dau tu giua","nen dat kho","nen mo kho") ||
		p.Sector=="logistics" && hasPhrase(q,"so sanh","phu hop hon") {
		p.Operation="assess_project"
		if hasPhrase(q,"hay","so sanh","giua","phu hop hon") {p.Operation="compare_investment_locations"}
		return p,true
	}
	if previous.Investment!=nil && previous.LastIntent==IntentInvestmentAdvisory {
		area,budget,workers:=investmentProjectSlots(req.Question)
		if area!="" || budget!="" || workers!="" {
			p.Operation="revise_investment_analysis"
			p.Sector=""
			return p,true
		}
	}
	return planner.TurnPlan{},false
}

func preferRecoveredOperation(fallback, suggested string) bool {
	if suggested=="unsupported" {return false}
	if weakPlanOperation(suggested) {return true}
	switch fallback {
	case "compare_investment_locations":return suggested=="assess_project" || suggested=="legal"
	case "get_area_profile":return suggested!="get_area_profile"
	case "analyze_incentives":return suggested!="analyze_incentives" && suggested!="compare_incentives"
	}
	return false
}

func followInvestmentScope(q string) string{
	switch q {
	case "toan quoc","ca nuoc","34 tinh thanh":return "toàn quốc"
	case "mien bac","phia bac":return "miền Bắc"
	case "mien nam","phia nam":return "miền Nam"
	case "mien trung":return "miền Trung"
	case "tay nguyen":return "Tây Nguyên"
	}
	return ""
}

func weakPlanOperation(op string) bool {
	switch op {
	case "","legacy_specialized","indicator_lookup","indicator_comparison","locality_overview","clarify":
		return true
	default:
		return false
	}
}
