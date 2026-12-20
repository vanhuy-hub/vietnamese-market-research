package assistant

import (
	"context"
	"fmt"
	"log/slog"
	"math"
	"time"

	"app/internal/assistant/advisory/composer"
)

type decisionBlock struct {
	id string
	text string
	refs []string
}

type decisionBrief struct {
	operation, goal, sector string
	lead, tradeoff, next []decisionBlock
}

func (b decisionBrief) input() composer.DecisionInput {
	blocks:=func(src []decisionBlock) []composer.Block {
		out:=make([]composer.Block,0,len(src))
		for _,v:=range src{out=append(out,composer.Block{ID:v.id,Text:v.text})}
		return out
	}
	return composer.DecisionInput{Operation:b.operation,Goal:b.goal,Sector:b.sector,Lead:blocks(b.lead),Tradeoff:blocks(b.tradeoff),Next:blocks(b.next)}
}

func advisoryGoal(q, sector string) string {
	switch {
	case hasPhrase(q,"trong trot","nong nghiep","trong cay","canh tac"):
		return "agriculture"
	case hasPhrase(q,"trung tam phan phoi","phan phoi hang","diem trung chuyen"):
		return "distribution"
	case hasPhrase(q,"nha may","san xuat","che bien"):
		return "manufacturing"
	case sector=="logistics":
		return "logistics"
	default:
		return "investment"
	}
}

type freightPair struct {
	first, second string
	firstValue,secondValue float64
	year int16
	firstID,secondID string
}

// Exact evidence for both selected places in the same year, unit and boundary.
// No OSM counts, provisional scores or incompatible periods enter the comparison.
func matchedDecisionFreight(areas []AreaContext,evidence []Evidence)(freightPair,bool){
	if len(areas)!=2 || areas[0].ID<=0 || areas[1].ID<=0 || areas[0].ID==areas[1].ID || areas[0].BoundaryCode=="" ||
		areas[0].BoundaryCode!=areas[1].BoundaryCode{return freightPair{},false}
	first,second:=map[int16]Evidence{},map[int16]Evidence{}
	for _,e:=range evidence{
		a,o:=e.Area,e.Observation
		if e.ID=="" || a==nil || o==nil || a.BoundaryCode!=areas[0].BoundaryCode ||
			o.IndicatorCode!="freight_volume" || o.Year<=0 || o.Unit=="" ||
			math.IsNaN(o.Value) || math.IsInf(o.Value,0) || o.Value<0 || !fullInvestmentCoverage(o.Source){continue}
		switch a.ID{case areas[0].ID:first[o.Year]=e;case areas[1].ID:second[o.Year]=e}
	}
	var year int16
	for y,v:=range first{
		if right,ok:=second[y];ok && y>year && v.Observation.Unit==right.Observation.Unit &&
			v.Observation.Source.Name==right.Observation.Source.Name && v.Observation.Source.Table==right.Observation.Source.Table {year=y}
	}
	if year==0{return freightPair{},false}
	l,r:=first[year],second[year]
	left,right:=areas[0].Name,areas[1].Name
	if left=="" || right=="" || left==right{return freightPair{},false}
	if l.Observation.Value<r.Observation.Value {l,r=r,l;left,right=right,left}
	return freightPair{left,right,l.Observation.Value,r.Observation.Value,year,l.ID,r.ID},true
}

func makeDecisionBrief(req Request, mode,sector string, areas []AreaContext, evidence []Evidence) decisionBrief {
	q:=foldQuestion(req.Question)
	goal:=advisoryGoal(q,sector)
	if sector=="" {sector="unknown"}
	mode=decisionOperation(mode,len(areas))
	b:=decisionBrief{operation:mode,goal:goal,sector:sector}
	b.lead=[]decisionBlock{{id:"lead_limits",text:"Chưa đủ dữ liệu để chọn địa điểm; kết quả này chỉ giúp xác định những gì cần khảo sát tiếp."}}
	b.tradeoff=[]decisionBlock{{id:"tradeoff_site",text:"Số liệu cấp tỉnh dùng để sàng lọc; không thay cho điều kiện của vị trí dự kiến."}}
	b.next=[]decisionBlock{{id:"next_site",text:"Chọn vị trí cụ thể rồi đối chiếu quy hoạch, chi phí thuê, điện nước và đường vào trước khi quyết định."}}
	switch goal{
	case "distribution","logistics":
		b.tradeoff=[]decisionBlock{
			{id:"tradeoff_freight",text:"Quy mô luồng hàng lớn là tín hiệu để khảo sát, không chứng minh kho rẻ hơn hoặc giao hàng nhanh hơn."},
			{id:"tradeoff_network",text:"Một vị trí ở địa bàn có ít hàng vận chuyển hơn vẫn có thể phù hợp nếu gần cụm khách hàng hoặc giảm quãng đường giao thực tế."},
		}
		b.next=[]decisionBlock{
			{id:"next_routes",text:"Lấy báo giá kho và thời gian đi thực tế từ từng vị trí tới các điểm giao chính, rồi so tổng chi phí thuê và vận chuyển."},
			{id:"next_access",text:"Với mỗi kho ứng viên, kiểm tra lối vào cho xe tải, khung giờ lưu thông và kết nối với tuyến hoặc cảng bắt buộc."},
		}
	case "manufacturing":
		b.lead[0].text="Có thể dùng kết quả để khảo sát sơ bộ, nhưng chưa đủ dữ liệu chuyên ngành để kết luận nơi nào phù hợp hơn cho nhà máy."
		b.tradeoff[0].text="Dân số và số doanh nghiệp mô tả quy mô địa bàn, không chứng minh có đủ lao động theo kỹ năng, công suất điện nước hay quỹ đất công nghiệp."
		b.next[0].text="Xác minh quỹ đất, năng lực cấp điện nước và xử lý nước thải, nguồn lao động theo kỹ năng và các yêu cầu pháp lý của vị trí."
	case "agriculture":
		b.lead[0].text="Chưa đủ căn cứ đánh giá đầu tư trồng trọt; cần biết loại cây và vùng đất dự kiến."
		b.tradeoff[0].text="Dân số và số doanh nghiệp không cho biết đất có thích hợp cho cây trồng hay có đủ nước theo mùa."
		b.next[0].text="Xác định cây trồng và khu đất; kiểm tra mục đích sử dụng đất, thổ nhưỡng, nguồn tưới và đầu ra trước khi đánh giá."
	}
	if mode=="compare_incentives" || mode=="analyze_incentives" {
		b.lead[0].text="Chỉ đối chiếu căn cứ đã xác minh theo từng địa bàn. Chưa thể kết luận dự án được hưởng ưu đãi nếu chưa kiểm tra điều kiện cụ thể."
		b.tradeoff[0].text="Văn bản áp dụng tại một địa bàn không có nghĩa mọi dự án ở đó đều đủ điều kiện, và số lượng văn bản không cho biết ưu đãi lớn hơn."
		b.next[0].text="Xác định ngành, địa điểm cụ thể và thời điểm thực hiện rồi đối chiếu với điều kiện trong các văn bản được trích dẫn."
		return b
	}
	if mode=="screen_locations" {
		b.lead[0].text="Dùng danh sách này để chọn nơi khảo sát, không dùng làm xếp hạng phù hợp đầu tư."
		return b
	}
	if mode=="assess_risks" || mode=="due_diligence" {
		b.lead[0].text="Chưa thể xác nhận các điều kiện bắt buộc ở cấp dự án. Các mục chưa có nguồn cần được xem là chưa kiểm tra, không phải đã đạt."
		return b
	}
	if mode=="scenario_analysis"{
		b.lead[0].text="Chưa thể kết luận đổi ưu tiên sẽ đảo thứ tự địa bàn; cần bộ dữ liệu và trọng số có thể áp dụng cho cả hai phương án."
		return b
	}
	if mode!="compare_investment_locations" || (goal!="distribution" && goal!="logistics"){return b}
	// Do not substitute volume for a hard or explicit priority. With these
	// requests, show the evidence as context, not as the basis for a choice.
	specific:=hasPhrase(q,"bat buoc","uu tien","gia dat","chi phi thue","gia thue","gan cang","gan cao toc","gan san bay") ||
		req.investmentPlan!=nil && len(req.investmentPlan.criteria)>0
	if specific{
		b.lead[0].text="Chưa thể ưu tiên một địa bàn theo tiêu chí bạn nêu. Số liệu luồng hàng chỉ là dữ liệu nền, không thay cho việc kiểm tra tiêu chí đó tại vị trí cụ thể."
		switch {
		case hasPhrase(q,"gia dat","chi phi thue","gia thue"):
			b.tradeoff=[]decisionBlock{{id:"tradeoff_cost",text:"Luồng hàng lớn hơn không chứng minh tổng chi phí thấp hơn. Chi phí cần so gồm báo giá thuê và chi phí thực hiện cùng một mạng giao hàng."}}
			b.next=[]decisionBlock{{id:"next_quote",text:"Lấy báo giá cho các kho tương đương về diện tích và yêu cầu vận hành, rồi so giá thuê cộng chi phí giao hàng trên cùng một kịch bản."}}
		case hasPhrase(q,"cang","cao toc","san bay"):
			b.tradeoff=[]decisionBlock{{id:"tradeoff_access",text:"Số lượng cảng hoặc chiều dài đường trên bản đồ không chứng minh kho có đường vào phù hợp hay đáp ứng thời gian vận chuyển."}}
			b.next=[]decisionBlock{{id:"next_check_access",text:"Chọn các kho ứng viên rồi kiểm tra tuyến xe tải, thời gian đi thực tế và khả năng tiếp cận hạ tầng bắt buộc trước khi so chi phí."}}
		}
		return b
	}
	pair,ok:=matchedDecisionFreight(areas,evidence)
	if !ok || pair.firstValue<=pair.secondValue {return b}
	refs:=[]string{pair.firstID,pair.secondID}
	b.lead=[]decisionBlock{{id:"lead_scale",text:fmt.Sprintf("Nếu sàng lọc trước theo quy mô luồng hàng, ưu tiên khảo sát %s; giữ %s làm phương án đối chiếu.",pair.first,pair.second),refs:refs}}
	if ratio:=pair.firstValue/pair.secondValue;pair.secondValue>0 && ratio>=1.01 && !math.IsInf(ratio,0){
		b.tradeoff=append([]decisionBlock{{id:"tradeoff_scale",text:fmt.Sprintf("Năm %d, %s có khối lượng hàng vận chuyển khoảng %s %s. Chênh lệch này không cho biết bên nào có giá kho hay thời gian giao tốt hơn.",pair.year,pair.first,quantity(ratio,"lần"),pair.second),refs:refs}},b.tradeoff...)
	}
	return b
}

func decisionOperation(mode string,n int) string {
	switch mode{
	case "compare_investment_locations","assess_project","assess_risks","due_diligence","scenario_analysis","screen_locations","compare_incentives","analyze_incentives":
		return mode
	default:
		if n>1{return "compare_investment_locations"}
		return "assess_project"
	}
}

func (s *Service) composeInvestmentDecision(ctx context.Context, req Request, mode,sector string, areas []AreaContext, out *Result) {
	ctx,cancel:=context.WithTimeout(ctx,3*time.Second)
	defer cancel()
	b:=makeDecisionBrief(req,mode,sector,areas,out.Evidence)
	if out.Status=="insufficient_evidence" {b.lead=[]decisionBlock{{id:"lead_no_evidence",text:"Chưa đủ dữ liệu để đưa ra ưu tiên đầu tư. Dưới đây là các bước cần xác minh trước khi so sánh."}}}
	in:=b.input()
	pick:=composer.Decision{Lead:b.lead[0].id,Tradeoff:b.tradeoff[0].id,Next:b.next[0].id}
	path:="fallback"
	if client,ok:=s.advisoryService.Composer.(composer.DecisionClient);ok && len(out.Evidence)>0 && ctx.Err()==nil {
		proposed,err:=client.ComposeDecision(ctx,in)
		if err==nil && composer.ValidateDecision(in,proposed)==nil {pick=proposed;path="composed"}
	}
	refs:=map[string]bool{}
	for _,e:=range out.Evidence{if e.ID!="" {refs[e.ID]=true}}
	appendRole:=func(dst []Claim,role,id string,options []decisionBlock) []Claim {
		for _,v:=range options {
			if v.id!=id {continue}
			for _,ref:=range v.refs{if !refs[ref]{return dst}}
			return append(dst,Claim{Section:"Tóm tắt phân tích",Label:role,Text:role+": "+v.text,EvidenceIDs:append([]string{},v.refs...)})
		}
		return dst
	}
	summary:=appendRole(nil,"Nhận định",pick.Lead,b.lead)
	summary=appendRole(summary,"Đánh đổi",pick.Tradeoff,b.tradeoff)
	summary=appendRole(summary,"Bước tiếp theo",pick.Next,b.next)
	if len(summary)>0{out.Claims=append(summary,out.Claims...)}
	slog.Info("assistant investment decision","operation",b.operation,"goal",b.goal,"composer_status",path,"evidence_count",len(out.Evidence))
}

