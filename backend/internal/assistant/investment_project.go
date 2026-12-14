package assistant

import (
	"regexp"
	"strings"

	"app/internal/assistant/advisory"
)

var projectAreaPattern=regexp.MustCompile(`(?i)\b[0-9]{1,7}(?:[.,][0-9]{1,3})?\s*ha\b`)
var projectBudgetPattern=regexp.MustCompile(`(?i)\b[0-9]{1,9}(?:[.,][0-9]{1,3})?\s*(?:tỷ|ty|triệu|trieu)(?:\s+(?:đồng|dong|VND))?`)
var projectWorkersPattern=regexp.MustCompile(`(?i)\b[0-9]{1,7}(?:[.,][0-9]{3})?\s+(?:lao\s+động|lao\s+dong|công\s+nhân|cong\s+nhan)`)

func investmentProjectSlots(q string)(area,budget,workers string){
	return projectAreaPattern.FindString(q),projectBudgetPattern.FindString(q),projectWorkersPattern.FindString(q)
}

func validatedStoredSlot(s string,p *regexp.Regexp)string{
	if len(s)>64 || s=="" || p.FindString(s)!=s{return ""}
	return s
}

func investmentState(p investmentDirective,year int16)ConversationState{
	return ConversationState{SchemaVersion:conversationSchemaVersion,LastIntent:IntentInvestmentAdvisory,
		LastOperation:IntentInvestmentAdvisory,Investment:&advisory.Context{Mode:p.mode,Sector:p.sector,
			AreaNames:append([]string(nil),p.areas...),BoundaryCode:boundaryAfter2025,Year:year,LegalAsOf:p.legalAsOf,
			Criteria:mergeInvestmentCriteria(nil,p.criteria),ProjectArea:p.projectArea,Budget:p.budget,Workers:p.workers}}
}

func investmentLegalQuery(logistics bool,area string)(string,string){
	if logistics{return "Điều kiện đầu tư, đất đai và môi trường cho dịch vụ logistics và kho bãi tại "+area,`"dịch vụ logistics" OR "kho bãi"`}
	return "Điều kiện đất đai, quy hoạch và môi trường cho dự án sản xuất tại "+area,`"khu công nghiệp" OR "giấy phép môi trường" OR "đánh giá tác động môi trường"`
}

func investmentCriteriaClaims(p investmentDirective)[]Claim{
	out:=make([]Claim,0,len(p.criteria)+3)
	for _,item:=range []struct{label,value string}{{"Diện tích dự án",p.projectArea},{"Vốn dự kiến",p.budget},{"Nhu cầu nhân lực",p.workers}}{
		if strings.TrimSpace(item.value)!=""{out=append(out,investmentDerivedClaim("Yêu cầu bạn nêu",item.label,item.value+" (chưa xác minh tại địa điểm cụ thể)",nil))}
	}
	labels:=map[string]string{
		"port_access":"Tiếp cận cảng","expressway_access":"Tiếp cận cao tốc","land_cost":"Chi phí đất",
		"site_area":"Diện tích/quỹ đất","labor":"Nguồn lao động","trained_labor":"Lao động qua đào tạo",
		"market_access":"Tiếp cận thị trường","freight_volume":"Khối lượng vận chuyển","industrial_land":"Đất công nghiệp",
		"power":"Nguồn điện","water":"Nguồn nước","wastewater":"Xử lý nước thải",
		"planning":"Quy hoạch","environment":"Môi trường",
	}
	for _,c:=range p.criteria{
		priority:="Ưu tiên"
		if c.Priority=="required"{priority="Bắt buộc"}
		detail:="chưa đủ dữ liệu để đánh giá theo dự án"
		switch c.Key{
		case "port_access","expressway_access":detail="dữ liệu bản đồ cấp tỉnh không xác minh kết nối thực tế của điểm dự án"
		case "freight_volume","trained_labor","market_access":detail="đối chiếu theo dữ liệu thống kê nếu có; không tự đổi trọng số hay xác nhận đạt yêu cầu"
		}
		out=append(out,investmentDerivedClaim("Tiêu chí bạn chọn",labels[c.Key],priority+" · "+detail,nil))
	}
	return out
}
