package assistant

import (
	"regexp"
	"strconv"
	"strings"

	"app/internal/assistant/tools"
)

const (
	legalModeExtract  = "extract"
	legalModeOverview = "overview"
	legalModeContent  = "content"
	legalModeTopic    = "topic"
)

var legalTitleStart = regexp.MustCompile(`\b(?:bo luat|luat|nghi dinh|thong tu|nghi quyet|phap lenh|quyet dinh)\b`)
var legalRelativeYear = regexp.MustCompile("\\b(?:ap dung|(?:con |co |dang )?hieu luc|vao|trong|tai thoi diem) (?:tu |den )?nam "+foldedYearToken+"\\b")

func questionIsLegal(question,text string)bool{
	if planningOSMBrowse(question,text){return false}
	return normalizedLegalNumber(question)!="" || hasLegalQuestion(text) ||
		hasPhrase(text,"bo luat","phap lenh","dieu khoan","thu hoi dat","boi thuong dat","giay phep",
			"tham quyen","hieu luc","quy dinh phap luat","chuyen muc dich su dung dat",
			"dieu nao quy dinh","khoan nao quy dinh","dieu nao noi ve","khoan nao noi ve")
}

func planningOSMBrowse(question,text string)bool{
	if !hasPhrase(text,"quy hoach") || len(osmTypes(text))==0 || normalizedLegalNumber(question)!="" ||
		articleSlot.MatchString(text) || clauseSlot.MatchString(text) || strictLegalApplicability(text){
		return false
	}
	if hasPhrase(text,"luat","nghi dinh","thong tu","nghi quyet","quyet dinh","quy dinh","van ban",
		"can cu phap ly","dieu kien","tham quyen","thu tuc","dieu chinh","phe duyet","theo quy hoach",
		"trong quy hoach","du kien","se hinh thanh","duoc quy hoach","quy hoach den"){
		return false
	}
	return osmListQuestion(text) || hasPhrase(text,"bao nhieu","co may","so luong","o dau","gan nhat","ban kinh")
}

func legalSubjectFollowUp(text string)bool{
	if hasPhrase(text,"dieu nao","khoan nao","diem nao","trong van ban nay","trong luat nay","trong nghi dinh nay",
		"trong thong tu nay","van ban vua doc","van ban vua tra","quy dinh ve"){
		return true
	}
	if hasPhrase(text,"dan so","luong mua","doanh thu","so luong","danh sach","xep hang","nhiet do") ||
		len(osmTypes(text))>0{
		return false
	}
	return hasPhrase(text,"trach nhiem cua","trach nhiem nha dau tu","trach nghiem cua nha dau tu","trach nghiem nha dau tu","nghia vu cua","quyen cua","truong hop nao","noi dung nao")
}

func legalConversationFollowUp(text string)bool{
	if articleSlot.MatchString(text) || clauseSlot.MatchString(text) || legalRequestsPresentDay(text) &&
		(requestIsCurrentAgain(text)||hasPhrase(text,"con bay gio","con hien tai","con hien nay")){
		return true
	}
	if legalSubjectFollowUp(text){return true}
	if strictLegalApplicability(text) && hasPhrase(text,"doanh nghiep toi","doanh nghiep cua toi","don vi cua toi","du an cua toi",
		"truong hop nay","theo luat nay","theo nghi dinh nay","con ap dung khong","con hieu luc khong","da het hieu luc"){
		return true
	}
	return legalOverviewPrompt(text) && (len(strings.Fields(text))<=5 || hasPhrase(text,"van ban nay","luat nay","nghi dinh nay"))
}

func legalRequestsPresentDay(text string)bool{
	return hasPhrase(text,"hien nay","hien tai","bay gio","dang ap dung","dang co hieu luc","hien hanh")
}

// Restore a pending question before classifying a reply by its apparent new
// intent. Exactness is established here against the displayed choices, then
// rechecked against a fresh document search before the ID can be used.
func pendingLegalDocumentReply(question string,p *PendingClarification)(string,string,bool){
	if p==nil || p.Kind!="document"{return "","",false}
	raw:=strings.TrimSpace(question)
	if index,err:=strconv.Atoi(raw);err==nil && index>0 && index<=len(p.Choices){
		item:=p.Choices[index-1]
		lookup:=item.Number
		if lookup==""{lookup=item.Title}
		return lookup,item.ID,lookup!=""
	}
	text:=foldQuestion(raw)
	if text==""{return "","",false}
	if doc:=uniqueDocument(p.Choices,func(c tools.DocumentCandidate)bool{return foldQuestion(c.Title)==text});doc!=nil{
		lookup:=doc.Number
		if lookup==""{lookup=doc.Title}
		return lookup,doc.ID,lookup!=""
	}
	number:=normalizedLegalNumber(raw)
	if number!="" && plainDocumentReference(raw){
		if doc:=uniqueDocument(p.Choices,func(c tools.DocumentCandidate)bool{return normalizedLegalNumber(c.Number)==number});doc!=nil{
			return number,doc.ID,true
		}
		return number,"",true
	}
	if namedLegalTitle(text)==text && !legalOverviewPrompt(text) && !strictLegalApplicability(text) &&
		!articleSlot.MatchString(text) && !clauseSlot.MatchString(text) {
		return text,"",true
	}
	return "","",false
}

func plainDocumentReference(question string)bool{
	text:=foldQuestion(legalNumber.ReplaceAllString(question,""))
	switch text{
	case "","so","luat","luat so","bo luat","bo luat so","nghi dinh","nghi dinh so","thong tu","thong tu so",
		"nghi quyet","nghi quyet so","van ban","van ban so","quyet dinh","quyet dinh so":
		return true
	}
	text=strings.TrimSpace(strings.TrimSuffix(text," so"))
	return namedLegalTitle(text)==text && !strictLegalApplicability(text) && !legalOverviewPrompt(text) &&
		!articleSlot.MatchString(text) && !clauseSlot.MatchString(text) &&
		!hasPhrase(text,"noi gi","la gi","quy dinh gi","giai thich","trich","doc","co gi","nhu the nao")
}

func normalizedLegalNumber(text string)string{
	return strings.ToUpper(strings.Join(strings.Fields(legalNumber.FindString(text)),""))
}

func uniqueDocument(candidates []tools.DocumentCandidate,predicate func(tools.DocumentCandidate)bool)*tools.DocumentCandidate{
	var result *tools.DocumentCandidate
	for i:=range candidates{
		if !predicate(candidates[i]){continue}
		if result!=nil && result.ID!=candidates[i].ID{return nil}
		result=&candidates[i]
	}
	return result
}

func pickExactLegalDocument(candidates []tools.DocumentCandidate,lookup,explicitID string)*tools.DocumentCandidate{
	if explicitID!=""{
		// The ID from conversation state must still be present in this fresh result.
		return uniqueDocument(candidates,func(c tools.DocumentCandidate)bool{return c.ID==explicitID})
	}
	if number:=normalizedLegalNumber(lookup);number!=""{
		return uniqueDocument(candidates,func(c tools.DocumentCandidate)bool{
			return c.MatchRank==0 && normalizedLegalNumber(c.Number)==number
		})
	}
	title:=foldQuestion(lookup)
	if title==""{return nil}
	// An exact title and a curated alias can identify different documents.
	// Keep the ambiguity; do not fall through to fuzzy titles or validity.
	return uniqueDocument(candidates,func(c tools.DocumentCandidate)bool{
		return c.MatchRank==1 || foldQuestion(c.Title)==title
	})
}

func namedLegalTitle(text string)string{
	start:=legalTitleStart.FindStringIndex(text)
	if start==nil{return ""}
	title:=text[start[0]:]
	for _,generic:=range []string{"luat nay","luat do","bo luat nay","nghi dinh nay","nghi dinh do","thong tu nay","thong tu do","nghi quyet nay","nghi quyet do"}{
		if strings.HasPrefix(title+" ",generic+" "){return ""}
	}
	// A title starting with Luật can be followed by the user's question;
	// do not truncate official decree titles such as "Nghị định quy định ...".
	if strings.HasPrefix(title,"luat ") || strings.HasPrefix(title,"bo luat ") {
		for _, cue:= range []string{" quy dinh trach nhiem "," quy dinh trach nghiem "," quy dinh gi ve "," quy dinh ve trach nhiem "," quy dinh ve trach nghiem "," quy dinh nghia vu "} {
			if i:=strings.Index(title+" ",cue); i>0 {title=title[:i]}
		}
	}
	for _,suffix:=range []string{" nhu the nao"," nhu nao"," co noi dung gi"," noi dung gi"," noi gi"," quy dinh gi"," quy dinh ve dieu gi",
		" la gi"," ap dung"," co hieu luc"," con hieu luc"," hieu luc"," theo dieu "," dieu "," khoan "," truoc sap nhap"," sau sap nhap",
		" giup toi"," giup minh"," noi dung chinh"," gom nhung"," gom may"," co bao nhieu chuong"," co may chuong"," quy dinh the nao"," noi ve dieu gi"}{
		if i:=strings.Index(" "+title+" ",suffix);i>0{
			title=strings.TrimSpace((" "+title+" ")[:i])
		}
	}
	if len(strings.Fields(title))<2 || hasPhrase(title,"luat hien hanh","luat nao","luat nhu the nao","luat tai","theo quy dinh phap luat",
		"phap luat nao","nghi dinh nao","thong tu nao","nghi quyet nao","quyet dinh nao"){return ""}
	return title
}

func legalOverviewPrompt(text string)bool{
	return hasPhrase(text,"tom tat","tong quan","noi dung chinh","noi dung van ban","noi dung luat","noi dung bo luat","noi dung nghi dinh",
		"noi dung thong tu","noi dung nghi quyet","bo cuc","cau truc van ban","chuong muc","gom nhung chuong","gom may chuong")
}

func strictLegalApplicability(text string)bool{
	// Describing the "phạm vi áp dụng" section is not the same as
	// determining whether a rule applies to a person or a case.
	text=strings.TrimSpace(strings.ReplaceAll(" "+text+" "," pham vi ap dung "," "))
	if boundary,mixed:=questionBoundary(text);boundary!="" || mixed{return true}
	if legalRelativeYear.MatchString(text) || hasPhrase(text,"hieu luc","ap dung","dang ap dung","hien hanh","hien nay","hien tai","bay gio","quy dinh nao",
		"co duoc","duoc khong","duoc phep","co phai","bat buoc","phai lam","phai nop","phai xin","can chuan bi","xu ly the nao",
		"truong hop cua","truong hop nay","doi voi toi","toi co","minh co","ho so cua toi","du an cua","tinh huong nay","doi voi du an",
		"toi muon chuyen","toi muon xay","cho toi biet toi",
		"khi nao","can lam gi","thu tuc nao","tham quyen nao","ai co tham quyen","bao nhieu tien phat","muc phat","xu phat",
		"dieu kien de","dieu kien gi","truong hop nao","can cu de","nghia vu cua toi","quyen loi cua toi"){
		return true
	}
	return strings.HasPrefix(text,"theo quy dinh") && !legalOverviewPrompt(text) && !hasPhrase(text,"trich","nguyen van")
}

func legalReadingMode(question,document,article string)string{
	text:=foldQuestion(question)
	if strictLegalApplicability(text){return ""}
	if hasPhrase(text,"trich","trich dan","nguyen van","toan van","chep lai"){return legalModeExtract}
	if article!="" || articleSlot.MatchString(text) || clauseSlot.MatchString(text){
		if hasPhrase(text,"giai thich","dien giai","tom tat"){return legalModeContent}
		return legalModeExtract
	}
	if document!="" && legalSubjectFollowUp(text){return legalModeTopic}
	if hasPhrase(text,"dieu kien","thu tuc","muc phat","ho so","tham quyen","chuyen muc dich","boi thuong","thu hoi dat",
		"mien giam","nghia vu","quyen loi"){return ""}
	if legalOverviewPrompt(text){return legalModeOverview}
	if document==""{return ""}
	if hasPhrase(text,"noi ve","noi gi","noi dung gi","quy dinh gi","giai thich","dien giai"){return legalModeContent}
	if normalizedLegalNumber(question)!="" {
		remainder:=foldQuestion(legalNumber.ReplaceAllString(question,""))
		switch remainder{
		case "","so","luat","luat so","bo luat","bo luat so","nghi dinh","nghi dinh so","thong tu","thong tu so",
			"nghi quyet","nghi quyet so","van ban","van ban so","quyet dinh","quyet dinh so":
			return legalModeOverview
		}
		if title:=namedLegalTitle(remainder);title==remainder{return legalModeOverview}
	}
	if foldQuestion(document)==text || text=="luat moi truong" && foldQuestion(document)=="luat bao ve moi truong"{return legalModeOverview}
	return ""
}

func detachMapFromLegalRequest(req Request,text string)Request{
	boundary,mixed:=questionBoundary(text)
	explicitBoundaryDate:=boundaryDatePattern.MatchString(text)
	if req.AreaName=="" && boundary=="" && !mixed && !explicitBoundaryDate{
		req.BoundaryCode,req.TemporalScope="",nil
		return req
	}
	if explicitBoundaryDate && boundary==""{req.BoundaryCode=""}
	if req.TemporalScope!=nil{
		clean:=*req.TemporalScope
		if explicitBoundaryDate && boundary==""{clean.BoundaryCode=""}
		clean.DataAsOf,clean.SnapshotID="",0
		if boundary!="" || explicitBoundaryDate{
			// A textual legal selector is independent of the UI map date.
			clean.BoundaryAsOf=""
		}
		req.TemporalScope=nonemptyTemporalScope(clean)
	}
	return req
}
