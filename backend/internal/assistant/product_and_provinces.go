package assistant

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"app/internal/domains"
	dbgen "app/internal/platform/database/sqlc"
)

const (
	intentProductHelp Intent = "product_help"
	intentProvinceDirectory Intent = "province_directory"
	intentProvinceMerger Intent = "province_mergers"
	mergerResolution = "https://vanban.chinhphu.vn/?classid=0&docid=213930&pageid=27160"
	newAdminCodes = "https://vanban.chinhphu.vn/?classid=1&docid=214409&pageid=27160&typegroupid=5"
)

type provinceCrosswalkReader interface {
	ListAssistantProvinceCrosswalk(context.Context) ([]dbgen.ListAssistantProvinceCrosswalkRow, error)
}

type helpSample struct{ category, question string }

var helpSamples = []helpSample{
	{"geography", "Liệt kê các tỉnh trước sáp nhập"},
	{"geography", "Bắc Ninh mới gồm những tỉnh cũ nào?"},
	{"geography", "Những tỉnh nào được gộp với nhau?"},
	{"market", "Dân số Hà Nội năm 2025 là bao nhiêu?"},
	{"map", "So sánh hạ tầng Bắc Ninh trước và sau sáp nhập"},
	{"law", "Trích nguyên văn Điều 5 của 112/2025/QH15"},
}

func productHelpTopic(q string) string {
	if hasPhrase(q,"cau hoi mau","hoi mau","goi y cau hoi","toi duoc hoi nhung cai gi","toi co the hoi gi","toi duoc hoi gi","hoi nhung gi"){
		return "samples"
	}
	for _, surface := range []string{"chatbot","tro ly thi truong","tro ly nay","web","website","trang web","market atlas","nen tang nay","trang nay"} {
		if !hasPhrase(q,surface) { continue }
		if hasPhrase(q,"nha dau tu","ho tro dau tu","nghien cuu dau tu") && hasPhrase(q,"ho tro","giup","lam duoc gi") { return "investor" }
		if hasPhrase(q,"la web gi","la trang gi","la trang web gi","la gi","gioi thieu","dung de lam gi") && !hasPhrase(q,"so sanh","dieu luat") { return "about" }
		if hasPhrase(q,"chuc nang","ho tro gi","ho tro duoc","lam duoc gi","hoi gi","ho tro nhung gi","co the","tinh nang") { return "features" }
	}
	return ""
}

func buildProductHelp(q, topic string) Result {
	out := Result{Intent:intentProductHelp,Status:"answered",Links:[]AnswerLink{{Label:"Mở bản đồ toàn quốc",URL:"/"},{Label:"Khám phá danh bạ địa phương",URL:"/dia-phuong"}}}
	if topic == "samples" {
		out.Message = "Chọn một câu mẫu để thử. Bạn cũng có thể thay địa phương, năm hoặc số hiệu văn bản."
		category := ""
		switch {
		case hasPhrase(q,"phap luat","luat","quy hoach"): category="law"
		case hasPhrase(q,"osm","ha tang","ban do"): category="map"
		case hasPhrase(q,"dia gioi","sap nhap","sat nhap","tinh thanh"): category="geography"
		case hasPhrase(q,"chi tieu","dan so","thi truong"): category="market"
		}
		for _, sample := range helpSamples { if category=="" || category==sample.category {out.PlanningOptions=append(out.PlanningOptions,sample.question)} }
		return out
	}
	if topic == "investor" {
		out.Message = "Market Atlas giúp nhà đầu tư sàng lọc địa bàn và kiểm tra căn cứ trước khi khảo sát. Dữ liệu là đầu vào nghiên cứu, không phải khuyến nghị đầu tư hay tư vấn pháp lý."
		out.Claims = []Claim{
			{Text:"Dùng bản đồ và hồ sơ địa phương để chọn khu vực cần nghiên cứu."},
			{Text:"Đối chiếu chỉ tiêu theo năm, xem xếp hạng và lọc địa phương theo dữ liệu hiện có."},
			{Text:"Tra hạ tầng từ OpenStreetMap và đọc văn bản luật, quy hoạch có dẫn nguồn. Dữ liệu OSM không phải danh mục chính thức."},
		}
	} else {
		out.Message = "Market Atlas là web nghiên cứu thị trường theo địa phương tại Việt Nam. Bạn có thể mở bản đồ hoặc hỏi Trợ lý thị trường bằng tiếng Việt."
		out.Claims = []Claim{
			{Text:"Địa giới: xem tỉnh/thành, xã/phường và đối chiếu trước–sau sáp nhập."},
			{Text:"Thị trường: tra chỉ tiêu, xu hướng và so sánh địa phương theo dữ liệu có trong hệ thống."},
			{Text:"Hạ tầng và pháp luật: tra đối tượng OSM, đọc Điều/Khoản hoặc tìm văn bản theo chủ đề và xem trích dẫn."},
		}
	}
	out.PlanningOptions=[]string{"Tôi có thể hỏi những gì?","Liệt kê các tỉnh sau sáp nhập","Những tỉnh nào được gộp với nhau?"}
	return out
}

func transitionIntent(req Request,q string, state ConversationState) string {
	if temporalVersionsQuestion(q) || temporalBoundaryCoverageQuestion(q) { return "" }
	// Don't reinterpret law, indicators, or historic OSM as province membership.
	if req.IndicatorCode!="" || hasPhrase(q,"dan so","dien tich","grdp","chi tieu","xep hang","mat do","so km","luong mua",
		"ha tang","quy hoach","khu cong nghiep","osm","openstreetmap","xa phuong","quan huyen") {return ""}
	reorg := hasPhrase(q,"sap nhap","sat nhap","sap xep","duoc gop","gop lai","gop voi nhau","hop nhat")
	dates := hasPhrase(q,"ngay nao","khi nao","tu ngay nao","ngay hieu luc","moc nao")
	if dates && (hasPhrase(q,"202 2025 qh15","19 2025 qd ttg","ma tinh moi","ma hanh chinh moi","ma so hanh chinh moi","ma don vi hanh chinh moi") || reorg &&
		(hasPhrase(q,"cap tinh","chinh quyen","tinh thanh","sap nhap tinh","sat nhap tinh"))) {return "dates"}
	if reorg && hasPhrase(q,"nghi quyet","dieu khoan","luat","nghi dinh","dieu","khoan","hieu luc") {return ""}
	if reorg && (hasPhrase(q,"truoc va sau","truoc sau","truoc khi va sau khi") || hasPhrase(q,"so sanh","doi chieu","khac nhau") &&
		hasPhrase(q,"truoc") && hasPhrase(q,"sau")) {return "compare"}
	if reorg && hasPhrase(q,"duoc gop","gop voi nhau","gop lai","gop voi","thuoc tinh nao","bao gom","gom",
		"khong sap nhap","khong sat nhap","co sap nhap khong","co sat nhap khong","khong doi","giu nguyen","hop nhat voi","sap nhap vao","sat nhap vao","tinh nao duoc") {return "mergers"}
	if hasPhrase(q,"tinh moi gom","tinh cu thuoc") ||
		hasPhrase(q,"moi gom","moi bao gom") && hasPhrase(q,"tinh cu","dia phuong cu") {
		return "mergers"
	}
	if reorg && hasPhrase(q,"truoc","sau") && (hasPhrase(q,"cac tinh","cac tinh thanh","danh sach tinh","danh ba tinh","bao nhieu tinh","tat ca cac tinh","tinh nao") ||
		strings.HasPrefix(q,"liet ke tinh ") || strings.HasPrefix(q,"liet ke cac tinh ") || strings.HasPrefix(q,"tinh truoc ") || strings.HasPrefix(q,"tinh sau ")) {
		return "directory"
	}
	if state.LastIntent==intentProvinceDirectory && (state.ProvinceView=="before" || state.ProvinceView=="after") && reorg &&
		(hasPhrase(q,"con truoc","con sau","the truoc","the sau") || q=="truoc sap nhap" || q=="sau sap nhap") {return "directory"}
	if state.LastIntent==intentProvinceMerger && (state.ProvinceView=="mergers" || state.ProvinceView=="compare") &&
		(strings.HasPrefix(q,"con ") || strings.HasPrefix(q,"the ")) && len(strings.Fields(q))<=7 {return "follow"}
	return ""
}

func boundaryGuideLinks() []AnswerLink {
	return []AnswerLink{
		{Label:"Nghị quyết 202/2025/QH15",URL:mergerResolution},
		{Label:"Danh mục và mã số từ 01/07/2025",URL:newAdminCodes},
	}
}

func (t Toolset) answerGuideOrTransition(ctx context.Context, req Request,state ConversationState) (out Result, view string, handled bool, err error) {
	defer func() {
		for i := range out.Claims {
			if out.Claims[i].EvidenceIDs == nil { out.Claims[i].EvidenceIDs = []string{} }
		}
	}()
	q := foldQuestion(req.Question)
	if q=="" || len([]rune(req.Question))>2000 {return Result{},"",false,nil}
	if topic:=productHelpTopic(q); topic!="" && normalizedLegalNumber(req.Question)=="" && !articleSlot.MatchString(q) {return buildProductHelp(q,topic),"",true,nil}
	switch mode:=transitionIntent(req,q,state);mode {
	case "dates":
		out:=Result{Intent:intentProvinceMerger,Status:"answered",Message:"Có hai mốc khác nhau trong đợt sắp xếp cấp tỉnh năm 2025.",Links:boundaryGuideLinks(),
		Claims:[]Claim{
			{Label:"Nghị quyết 202/2025/QH15 có hiệu lực",Value:"12/06/2025",Text:"Nghị quyết có hiệu lực từ 12/06/2025."},
			{Label:"Chính quyền mới hoạt động và dùng danh mục mã mới",Value:"01/07/2025",Text:"Chính quyền mới hoạt động và dùng danh mục mã mới từ 01/07/2025."},
		}}
		return out,"",true,nil
	case "directory":
		code, label, view := boundaryAfter2025, "Sau sáp nhập", "after"
		if hasPhrase(q,"truoc") {code,label,view=boundaryBefore2025,"Trước sáp nhập","before"}
		out,err:=t.provinceDirectory(ctx,code,label)
		return out,view,true,err
	case "mergers","compare","follow":
		if t.ProvinceCrosswalk==nil {
			return Result{Intent:intentProvinceMerger,Status:"insufficient_evidence",Message:"Chưa kết nối được danh mục đối chiếu tỉnh/thành."},"",mode!="follow",nil
		}
		rows,err:=t.ProvinceCrosswalk.ListAssistantProvinceCrosswalk(ctx)
		if err!=nil {return Result{},"",true,err}
		view:=mode
		if mode=="follow" {view=state.ProvinceView}
		out,hasName:=provinceMergerAnswer(q,view,rows)
		if mode=="follow" && !hasName {return Result{},"",false,nil}
		return out,view,true,nil
	}
	return Result{},"",false,nil
}

func (t Toolset) provinceDirectory(ctx context.Context, code, label string) (Result,error) {
	out:=Result{Intent:intentProvinceDirectory,Status:"insufficient_evidence",Message:"Chưa tìm thấy danh mục tỉnh/thành của bộ địa giới này."}
	if t.ListProvinces==nil {return out,nil}
	areas,err:=t.ListProvinces(ctx,code)
	if err!=nil || len(areas)==0 {return out,err}
	slices.SortFunc(areas,func(a,b domains.ProvinceSummary)int{return strings.Compare(foldQuestion(a.Name),foldQuestion(b.Name))})
	out.Status="answered"
	out.Message=fmt.Sprintf("%s: %d tỉnh, thành phố trực thuộc trung ương.",label,len(areas))
	out.TemporalScope=&TemporalScope{BoundaryCode:code}
	out.Links=[]AnswerLink{{Label:"Mở danh bạ "+strings.ToLower(label),URL:"/dia-phuong?boundary="+code}}
	out.PlanningOptions=[]string{"Liệt kê các tỉnh trước sáp nhập","Liệt kê các tỉnh sau sáp nhập","Những tỉnh nào được gộp với nhau?"}
	for _, a:=range areas {
		name:=firstNonemptyProvince(a.FullName,a.Name)
		out.Claims=append(out.Claims,Claim{Text:name+" · mã "+a.Code})
	}
	return out,nil
}

func firstNonemptyProvince(values ...string) string {
	for _, v:=range values {if strings.TrimSpace(v)!="" {return v}}
	return ""
}

func provinceMergerAnswer(q,mode string, rows []dbgen.ListAssistantProvinceCrosswalkRow) (Result,bool) {
	out:=Result{Intent:intentProvinceMerger,Status:"insufficient_evidence",Message:"Chưa tìm thấy dữ liệu đối chiếu tỉnh/thành trước và sau sáp nhập.",Links:boundaryGuideLinks()}
	if len(rows)==0 {return out,false}
	groups:=map[string][]dbgen.ListAssistantProvinceCrosswalkRow{}
	old:=map[string]bool{}
	match:=map[string]bool{}
	for _,r:=range rows {
		groups[r.TargetCode]=append(groups[r.TargetCode],r)
		old[r.SourceCode]=true
		if hasPhrase(q,foldQuestion(r.SourceName),foldQuestion(r.SourceFullName),foldQuestion(r.TargetName),foldQuestion(r.TargetFullName)){
			match[r.TargetCode]=true
		}
	}
	if len(match)==0 && hasPhrase(q,"thuoc tinh nao","moi gom","moi bao gom","co sap nhap khong","co sat nhap khong") {
		out.Status="needs_clarification"
		out.Message="Chưa nhận diện được tỉnh/thành bạn hỏi trong danh mục đối chiếu. Bạn nhập lại tên đầy đủ của tỉnh cũ hoặc tỉnh mới nhé."
		return out,false
	}
	unchangedOnly:=hasPhrase(q,"khong sap nhap","khong sat nhap","khong doi","giu nguyen","khong gop")
	isCompare:=mode=="compare"
	keys:=make([]string,0,len(groups))
	merged,preserved:=0,0
	for key,g:=range groups {
		if len(g)>1 {merged++} else {preserved++}
		if len(match)>0 {if match[key] {keys=append(keys,key)};continue}
		if isCompare || unchangedOnly && len(g)==1 || !unchangedOnly && len(g)>1 {keys=append(keys,key)}
	}
	slices.SortFunc(keys,func(a,b string)int{return strings.Compare(foldQuestion(groups[a][0].TargetName),foldQuestion(groups[b][0].TargetName))})
	out.Status="answered"
	switch {
	case len(match)>0: out.Message="Địa bàn cũ và địa bàn tương ứng sau đợt sắp xếp cấp tỉnh năm 2025."
	case isCompare: out.Message=fmt.Sprintf("Trước: %d tỉnh/thành. Sau: %d tỉnh/thành. Có %d nhóm gộp và %d đơn vị không gộp trong đợt này.",len(old),len(groups),merged,preserved)
	case unchangedOnly: out.Message=fmt.Sprintf("%d tỉnh/thành không gộp trong đợt sắp xếp cấp tỉnh năm 2025.",preserved)
	default: out.Message=fmt.Sprintf("%d nhóm tỉnh/thành được gộp. Mỗi dòng ghi tên địa phương sau sáp nhập và các tỉnh/thành cũ cấu thành.",merged)
	}
	if d:=rows[0].ConversionDate;len(d)==10 && d[4]=='-' && d[7]=='-' {
		out.Message+=" Mốc danh mục mới: "+d[8:10]+"/"+d[5:7]+"/"+d[:4]+"."
	}
	for _, key:=range keys {
		g:=groups[key]
		title:=firstNonemptyProvince(g[0].TargetFullName,g[0].TargetName)
		parts:=make([]string,0,len(g))
		for _, r:=range g {parts=append(parts,firstNonemptyProvince(r.SourceFullName,r.SourceName))}
		text:=strings.Join(parts," + ")
		if len(g)==1 {text+=" (không gộp với đơn vị khác trong đợt này)"}
		out.Claims=append(out.Claims,Claim{Label:title,Value:text,Text:title+": "+text})
	}
	out.PlanningOptions=[]string{"Bắc Ninh mới gồm những tỉnh cũ nào?","Bắc Giang cũ thuộc tỉnh nào sau sáp nhập?","Tỉnh nào không sáp nhập?"}
	return out,len(match)>0
}

