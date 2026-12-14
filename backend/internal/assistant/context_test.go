package assistant

import (
	"context"
	"testing"

	"app/internal/assistant/tools"
	dbgen "app/internal/platform/database/sqlc"
)

type fixtureDocuments struct { rows []dbgen.SearchAssistantLegalDocumentsRow }
func (f fixtureDocuments) SearchAssistantLegalDocuments(_ context.Context, _ dbgen.SearchAssistantLegalDocumentsParams) ([]dbgen.SearchAssistantLegalDocumentsRow,error) {
	return f.rows,nil
}

func TestBareArticleParksQuestion(t *testing.T) {
	s := &Service{}
	out,state,err := s.AnswerTurn(t.Context(),Request{Question:"Điều 5 nói gì?", AsOf:"2026-12-13"},ConversationState{})
	if err != nil || out.Status != "needs_clarification" || state.Pending == nil ||
		state.Pending.OriginalQuestion != "Điều 5 nói gì?" || state.Pending.Legal == nil || state.Pending.Legal.ArticleNumber != "5" {
		t.Fatalf("want pending document for article five; out=%+v state=%+v err=%v",out,state,err)
	}
}

func TestDocumentChoiceRetainsOriginalArticle(t *testing.T) {
	s := &Service{tools:Toolset{ResolveLegalDocument:&tools.ResolveLegalDocumentTool{Reader:fixtureDocuments{rows:[]dbgen.SearchAssistantLegalDocumentsRow{
		{ID:"a",DocumentNumber:"123/2025/QH15",Title:"Luật A",EffectiveOnDate:true,MatchRank:1},
		{ID:"b",DocumentNumber:"124/2025/QH15",Title:"Luật B",EffectiveOnDate:true,MatchRank:1},
	}}}}}
	_, state, err := s.AnswerTurn(t.Context(),Request{Question:"Điều 5 nói gì?"},ConversationState{})
	if err != nil { t.Fatal(err) }
	out,next,err := s.AnswerTurn(t.Context(),Request{Question:"Luật Quy hoạch"},state)
	if err != nil || out.Status != "needs_selection" || len(out.Choices)!=2 ||
		next.Pending == nil || next.Pending.Legal == nil || next.Pending.Legal.ArticleNumber != "5" {
		t.Fatalf("selection lost article five: out=%+v next=%+v err=%v",out,next,err)
	}
}

func TestNaturalProfileIsRoutedSeparately(t *testing.T) {
	route, msg := routeQuestion(Request{Question:"Điều kiện tự nhiên của tỉnh Bắc Ninh"})
	if msg != "" || route.Intent != IntentAreaProfile { t.Fatalf("route=%+v, msg=%s",route,msg) }
}
