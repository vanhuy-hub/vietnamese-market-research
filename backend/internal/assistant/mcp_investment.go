package assistant

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"app/internal/assistant/advisory"
	advisoryplanner "app/internal/assistant/advisory/planner"
	"app/internal/assistant/planner"
	"app/internal/assistant/tools"
)

type MCPInvestmentInput struct {
	CandidateNames []string `json:"candidate_names"`
	Sector string `json:"sector"`
	ProjectType string `json:"project_type,omitempty"`
	ProfileCode string `json:"profile_code,omitempty"`
	BoundaryCode string `json:"boundary_code,omitempty"`
	Year int16 `json:"year,omitempty"`
	AsOf string `json:"as_of,omitempty"`
	RequiredCriteria []string `json:"required_criteria,omitempty"`
	PreferredCriteria []string `json:"preferred_criteria,omitempty"`
}

func (s *Service) EvaluateMCPInvestment(ctx context.Context, in MCPInvestmentInput) (Result,error) {
	return s.runMCPInvestment(ctx,in,"")
}
func (s *Service) MCPInvestmentProfile(ctx context.Context, in MCPInvestmentInput) (Result,error) {
	return s.runMCPInvestment(ctx,in,"profile")
}
func (s *Service) MCPInvestmentInfrastructure(ctx context.Context, in MCPInvestmentInput) (Result,error) {
	return s.runMCPInvestment(ctx,in,"infrastructure")
}
func (s *Service) MCPInvestmentIncentives(ctx context.Context, in MCPInvestmentInput) (Result,error) {
	return s.runMCPInvestment(ctx,in,"incentives")
}

func (s *Service) runMCPInvestment(ctx context.Context, in MCPInvestmentInput, view string) (Result,error) {
	refuse := func(msg string)(Result,error) {
		return Result{Intent:IntentInvestmentAdvisory, Status:"needs_clarification",Message:msg},nil
	}
	if len(in.CandidateNames)<1 || len(in.CandidateNames)>4 || len(in.RequiredCriteria)+len(in.PreferredCriteria)>12 ||
		utf8.RuneCountInString(in.Sector)>100 || utf8.RuneCountInString(in.ProjectType)>120 {
		return refuse("Chọn 1–4 tỉnh/thành và tối đa 12 tiêu chí cụ thể để sàng lọc.")
	}
	if b:=strings.TrimSpace(in.BoundaryCode); b!="" && b!=boundaryAfter2025 {
		return refuse("Hồ sơ đầu tư hiện chỉ đối chiếu ở bộ địa giới 34 tỉnh/thành.")
	}
	sector:=strings.TrimSpace(in.Sector)
	if advisoryplanner.MentionsLogistics(sector+" "+in.ProjectType) { sector="logistics" }
	code:=strings.ToLower(strings.TrimSpace(in.ProfileCode))
	if code=="logistics-v1" && sector=="" { sector="logistics" }
	if code!="" && (code!="logistics-v1" || sector!="logistics") {
		return Result{Intent:IntentInvestmentAdvisory,Status:"insufficient_evidence",Message:"Chưa có bộ trọng số đã kiểm chứng cho cấu hình này. Hồ sơ hiện chỉ chấm theo logistics-v1."},nil
	}
	d:=investmentDirective{schemaVersion:2, mode:"assess_project", sector:sector, legalAsOf:in.AsOf}
	if len(in.CandidateNames)>1 { d.mode="compare_investment_locations" }
	if view=="infrastructure" { d.dataNeeds=[]string{"infrastructure"} }
	valid := map[string]bool{"port_access":true,"expressway_access":true,"land_cost":true,"site_area":true,
		"labor":true,"trained_labor":true,"market_access":true,"freight_volume":true,
		"industrial_land":true,"power":true,"water":true,"wastewater":true,"planning":true,"environment":true}
	seenCriteria:=map[string]bool{}
	for _, group:=range []struct{ keys []string; priority string }{{in.RequiredCriteria,"required"},{in.PreferredCriteria,"preferred"}} {
		for _, raw:=range group.keys {
			key:=strings.ToLower(strings.TrimSpace(raw))
			if !valid[key] { return refuse("Có tiêu chí ngoài danh mục sàng lọc; không tự thay đổi trọng số.") }
			if !seenCriteria[key] { d.criteria=append(d.criteria,planner.Criterion{Key:key,Priority:group.priority});seenCriteria[key]=true }
		}
	}

	seen:=map[int64]bool{}
	for _, raw:=range in.CandidateNames {
		name:=strings.TrimSpace(raw)
		if name=="" || utf8.RuneCountInString(name)>100 || strings.ContainsRune(name,0) {
			return refuse("Tên tỉnh/thành không hợp lệ.")
		}
		found,err:=s.tools.ResolveAdminArea.Execute(ctx,tools.ResolveAdminAreaInput{Query:name,BoundaryCode:boundaryAfter2025,Limit:12})
		if err!=nil { return Result{},err }
		matchName:=advisoryAreaQuestion(foldQuestion(name))
		var choices []tools.AdminAreaCandidate
		for _, candidate:=range found.Candidates {
			if candidate.ID>0 && candidate.AdminLevel==1 &&
				(foldQuestion(candidate.Name)==matchName || foldQuestion(candidate.FullName)==matchName) {
				choices=append(choices,candidate)
			}
		}
		if len(choices)!=1 { return refuse("Không xác minh duy nhất tên tỉnh/thành: " + name + ".") }
		candidate:=choices[0]
		if seen[candidate.ID] { return refuse("Danh sách đang lặp lại một địa phương.") }
		seen[candidate.ID]=true
		d.resolved=append(d.resolved,AreaContext{ID:candidate.ID, Code:candidate.Code, Name:candidate.Name,
			FullName:candidate.FullName, AdminLevel:candidate.AdminLevel, AdminType:candidate.AdminType,
			BoundaryCode:boundaryAfter2025})
		d.areas=append(d.areas,areaQuery(d.resolved[len(d.resolved)-1]))
	}
	// Reuse the server scorer without invoking the legacy planner or LLM composer.
	det := *s
	det.advisoryService = advisory.Service{}
	req:=Request{Intent:IntentInvestmentAdvisory,Question:"Sàng lọc dự án "+sector+" "+strings.TrimSpace(in.ProjectType),
		Year:in.Year,AsOf:in.AsOf,BoundaryCode:boundaryAfter2025,investmentPlan:&d}
	var out Result
	var err error
	if view=="profile" && sector=="logistics" {
		profile,_,err:=det.answerLogisticsProfile(ctx,req,ConversationState{},d.resolved)
		return profile,err
	}
	if view=="incentives" {
		d.mode="compare_incentives"
		out,_,err=det.answerInvestmentIncentives(ctx,req,ConversationState{},d,d.resolved)
	} else {
		out,_,err=det.answerInvestmentAdvisory(ctx,req,ConversationState{})
	}
	if _,validDate:=time.Parse(time.DateOnly,in.AsOf);validDate==nil { out.AsOf=in.AsOf }
	return out,err
}


// RecognizeMCPProjectSlots extracts literal user-stated brief fields only.
func RecognizeMCPProjectSlots(question string) (area,budget,workers string) {
	return investmentProjectSlots(question)
}
