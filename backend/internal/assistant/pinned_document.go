package assistant

import (
	"context"
	"errors"
	"strings"

	"app/internal/assistant/tools"
	"app/internal/legalreader"
	"app/internal/rag/search"
)

type pinnedLegalReader interface {
	Resolve(context.Context,string)(string,legalreader.Document,error)
}

func (s *Service) SetLegalReader(reader pinnedLegalReader) {s.legalReader=reader}

func pinnedNeedsApplicability(q string) bool {
	return hasPhrase(q,"hieu luc","dang ap dung","hien hanh","co con ap dung","hien nay","hien tai",
		"doanh nghiep toi","doanh nghiep cua toi","du an cua toi","truong hop cua toi","ho so cua toi","toi co phai","toi co duoc","minh co phai")
}

func (s *Service) answerPinnedDocument(ctx context.Context,req Request)(Result,error) {
	stop:=func(status,msg string)(Result,error){return Result{Intent:IntentLegalLookup,Status:status,Message:msg},nil}
	if req.DocumentKey=="" || (req.DocumentMode!="ask_document" && req.DocumentMode!="summarize"){
		return stop("needs_clarification","Hãy chọn một văn bản và thao tác đọc phù hợp.")
	}
	if s.legalReader==nil || s.tools.SearchLegalEvidence==nil{
		return stop("insufficient_evidence","Chưa kết nối được nguồn đọc văn bản.")
	}
	dbCtx,cancel:=context.WithTimeout(ctx,legalDBTimeout)
	id,d,err:=s.legalReader.Resolve(dbCtx,req.DocumentKey)
	cancel()
	if errors.Is(err,legalreader.ErrInvalid) || errors.Is(err,legalreader.ErrNotFound){
		return stop("insufficient_evidence","Văn bản đã chọn chưa có nội dung sẵn sàng để đọc.")
	}
	if err!=nil{return Result{},err}
	q:=foldQuestion(req.Question)
	if req.AsOf!="" || pinnedNeedsApplicability(q) || legalComparisonCue(q){
		return stop("needs_clarification","Khung này chỉ đọc nội dung của văn bản đang mở. Để xét hiệu lực, phạm vi áp dụng hoặc so sánh, hãy mở Trợ lý thị trường và ghi rõ ngày cùng địa bàn hoặc văn bản cần đối chiếu.")
	}
	for _, number:=range actualLegalNumbers(req.Question) {
		if normalizedLegalNumber(d.Number)!=number {
			return stop("needs_clarification","Câu hỏi có nhắc văn bản khác. Hãy mở đúng văn bản đó hoặc dùng Trợ lý thị trường để tra nhiều nguồn.")
		}
	}
	mode,article,clause:=legalModeTopic,permittedSlot(q,articleSlot),permittedSlot(q,clauseSlot)
	if req.DocumentMode=="summarize" {
		mode,article,clause=legalModeOverview,"",""
	}else if article!="" {
		mode=legalModeExtract
		if hasPhrase(q,"noi gi","quy dinh gi","tom tat","giai thich"){mode=legalModeContent}
	}else if clause!="" {
		return stop("needs_clarification","Bạn muốn đọc Khoản đó của Điều nào trong văn bản này?")
	}else if legalOverviewPrompt(q) {
		mode=legalModeOverview
	}
	out,err:=s.tools.SearchLegalEvidence.Execute(ctx,tools.SearchLegalEvidenceInput{
		Question:strings.TrimSpace(req.Question),DocumentID:id,DocumentNumber:d.Number,ArticleNumber:article,
		ClauseNumber:clause,ReadMode:mode,KeywordOnly:req.KeywordOnly,Limit:8,
	})
	if err!=nil{return Result{},err}
	if out.Route!=string(search.RouteDocumentSourceRead) {
		return stop("insufficient_evidence","Chưa tìm được nội dung phù hợp trong đúng văn bản này.")
	}
	verified:=out.Evidence[:0]
	for _,item:=range out.Evidence {
		if item.DocumentID==id {verified=append(verified,item)}
	}
	out.Evidence=verified
	if len(out.Evidence)==0 {return stop("insufficient_evidence","Không tìm thấy đoạn phù hợp trong văn bản đang mở. Bạn có thể xem mục lục hoặc dùng Trợ lý thị trường để tìm thêm nguồn.")}
	if req.DocumentMode=="summarize" {
		// Digest only verified source excerpts. This mode doesn't conclude that a
		// provision is in force, and doesn't claim full coverage of a long source.
		out.AnswerMode=string(search.AnswerSourceDigest)
		if len(out.Evidence)>5 {out.Evidence=out.Evidence[:5]}
		for i:=range out.Evidence {
			text:=[]rune(strings.TrimSpace(out.Evidence[i].Content))
			if len(text)>300 {out.Evidence[i].Content=string(text[:300])+"…"}
		}
	}
	res,err:=sourceReadAnswer(req.Question,out)
	res.Intent=IntentLegalLookup
	return res,err
}

