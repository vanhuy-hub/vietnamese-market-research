package assistant

import (
	"context"
	"testing"

	"app/internal/assistant/tools"
	"app/internal/legalreader"
	"app/internal/rag/search"
)

type readerPinnedFixture struct{}
func (readerPinnedFixture) Resolve(_ context.Context,key string)(string,legalreader.Document,error){
	if key!="valid-key"{return "",legalreader.Document{},legalreader.ErrInvalid}
	return "verified-id",legalreader.Document{Number:"51/2025/QĐ-UBND"},nil
}

type readerEvidenceFixture struct {calls []tools.SearchLegalEvidenceInput}
func (r *readerEvidenceFixture) Execute(_ context.Context,in tools.SearchLegalEvidenceInput)(tools.SearchLegalEvidenceOutput,error){
	r.calls=append(r.calls,in)
	return tools.SearchLegalEvidenceOutput{Status:"ok",Route:string(search.RouteDocumentSourceRead),AnswerMode:string(search.AnswerExtract),
		Evidence:[]tools.LegalEvidenceOutput{
			{DocumentID:"verified-id",DocumentNumber:"51/2025/QĐ-UBND",Article:"2",Content:"Nguồn đã chọn.",DateRank:-1,AreaRank:-1},
			{DocumentID:"different-id",DocumentNumber:"19/2025/QĐ-TTg",Content:"Nguồn khác.",DateRank:-1,AreaRank:-1},
		}},nil
}

func TestPinnedReaderBindsExactDocumentAndFiltersWrongCitation(t *testing.T){
	f:=&readerEvidenceFixture{}
	s:=Service{legalReader:readerPinnedFixture{},tools:Toolset{SearchLegalEvidence:f}}
	req:=Request{Question:"Điều 2 nói gì?",DocumentKey:"valid-key",DocumentMode:"ask_document",KeywordOnly:true}
	out,_,err:=s.AnswerTurn(t.Context(),req,ConversationState{})
	if err!=nil || out.Status!="answered" || len(out.Evidence)!=1 || out.Evidence[0].Legal.DocumentID!="verified-id" {
		t.Fatalf("pinned source aggregation failed: %+v %v",out,err)
	}
	if len(f.calls)!=1 || f.calls[0].DocumentID!="verified-id" || f.calls[0].ArticleNumber!="2"{
		t.Fatalf("did not bind the selected document and article: %+v",f.calls)
	}
}

func TestPinnedReaderDoesNotAnswerApplicabilityOrInvalidKey(t *testing.T){
	f:=&readerEvidenceFixture{}
	s:=Service{legalReader:readerPinnedFixture{},tools:Toolset{SearchLegalEvidence:f}}
	for _,req:=range []Request{
		{Question:"Văn bản này còn hiệu lực không?",DocumentKey:"valid-key",DocumentMode:"ask_document"},
		{Question:"Tóm tắt văn bản",DocumentKey:"malformed",DocumentMode:"summarize"},
		{Question:"Đọc điều 2 của 19/2025/QĐ-TTg",DocumentKey:"valid-key",DocumentMode:"ask_document"},
	}{
		out,_,err:=s.AnswerTurn(t.Context(),req,ConversationState{})
		if err!=nil || out.Status=="answered" || len(f.calls)!=0 {t.Fatalf("must not widen scope: %+v / %v",out,err)}
	}
}

