package assistant

import (
	"context"
	"testing"

	"app/internal/assistant/tools"
	dbgen "app/internal/platform/database/sqlc"
	"app/internal/rag/search"
)

type legalTurnTestDocuments struct{}

func (legalTurnTestDocuments) SearchAssistantLegalDocuments(context.Context,dbgen.SearchAssistantLegalDocumentsParams)([]dbgen.SearchAssistantLegalDocumentsRow,error){
	return []dbgen.SearchAssistantLegalDocumentsRow{{
		ID:"environment-law",DocumentNumber:"72/2020/QH14",Title:"Luật Bảo vệ môi trường",MatchRank:0,
	}},nil
}

type legalTurnTestEvidence struct { calls []tools.SearchLegalEvidenceInput }

func (f *legalTurnTestEvidence) Execute(_ context.Context,input tools.SearchLegalEvidenceInput)(tools.SearchLegalEvidenceOutput,error){
	f.calls=append(f.calls,input)
	article,mode:=input.ArticleNumber,search.AnswerExtract
	if input.ReadMode==legalModeTopic {article,mode="53",search.AnswerSourceTopic}
	if input.ReadMode==""{return tools.SearchLegalEvidenceOutput{Status:"insufficient_evidence",AsOf:input.AsOf},nil}
	return tools.SearchLegalEvidenceOutput{
		Status:"ok",Route:string(search.RouteDocumentSourceRead),AnswerMode:string(mode),AsOf:input.AsOf,
		Evidence:[]tools.LegalEvidenceOutput{{
			ChunkID:"fixture-article-"+article,DocumentID:input.DocumentID,DocumentNumber:input.DocumentNumber,
			DocumentTitle:"Luật Bảo vệ môi trường",Article:article,Content:"Đoạn trích từ văn bản thử nghiệm.",
			SourceURL:"https://example.com/legal-fixture",DateRank:-1,AreaRank:-1,
		}},
	},nil
}

func TestLegalThreeTurnsKeepDocumentAndClearPreviousArticle(t *testing.T){
	for _,selection:=range []string{"72/2020/QH14","Luật Bảo vệ môi trường","1"}{
		t.Run(selection,func(t *testing.T){
			evidence:=&legalTurnTestEvidence{}
			s:=Service{tools:Toolset{
				ResolveLegalDocument:&tools.ResolveLegalDocumentTool{Reader:legalTurnTestDocuments{}},
				SearchLegalEvidence:evidence,
			}}
			first,state,err:=s.AnswerTurn(t.Context(),Request{Question:"Trích Điều 1 khoản 2",AsOf:"2024-03-01"},ConversationState{})
			if err!=nil || first.Status!="needs_clarification" || state.Pending==nil || len(evidence.calls)!=0{
				t.Fatalf("first turn did not park Article and clause: %+v %+v %v",first,state,err)
			}
			if selection=="1"{
				state.Pending.Choices=[]tools.DocumentCandidate{{ID:"environment-law",Number:"72/2020/QH14",Title:"Luật Bảo vệ môi trường"}}
			}
			second,state,err:=s.AnswerTurn(t.Context(),Request{Question:selection},state)
			if err!=nil || second.Status!="answered" || len(evidence.calls)!=1 || state.Legal==nil ||
				!state.Legal.AsOfExplicit || state.Legal.AsOf!="2024-03-01" {
				t.Fatalf("choice lost pending question/date: %+v %+v %v",second,state,err)
			}
			got:=evidence.calls[0]
			if got.Question!="Trích Điều 1 khoản 2" || got.ArticleNumber!="1" || got.ClauseNumber!="2" || got.ReadMode!=legalModeExtract {
				t.Fatalf("choice executed instead of original question: %+v",got)
			}
			third,state,err:=s.AnswerTurn(t.Context(),Request{Question:"Điều nào quy định trách nhiệm của doanh nghiệp?"},state)
			if err!=nil || third.Status!="answered" || len(evidence.calls)!=2 || state.Legal==nil {
				t.Fatalf("topic left selected document flow: %+v %+v %v",third,state,err)
			}
			got=evidence.calls[1]
			if got.DocumentID!="environment-law" || got.DocumentNumber!="72/2020/QH14" ||
				got.ArticleNumber!="" || got.ClauseNumber!="" || got.AsOf!="2024-03-01" ||
				got.ReadMode!=legalModeTopic || state.Legal.DocumentTitle!="Luật Bảo vệ môi trường"{
				t.Fatalf("topic lookup used stale Article or lost context: %+v %+v",got,state.Legal)
			}
			fourth,_,err:=s.AnswerTurn(t.Context(),Request{Question:"Theo luật này, doanh nghiệp tôi phải làm gì?"},state)
			if err!=nil || fourth.Status!="insufficient_evidence" || len(evidence.calls)!=3 || evidence.calls[2].ReadMode!="" ||
				evidence.calls[2].DocumentID!="environment-law" || evidence.calls[2].AsOf!="2024-03-01" {
				t.Fatalf("applicability leaked into read-only mode: %+v calls=%+v %v",fourth,evidence.calls,err)
			}
		})
	}
}

func TestLegacyLegalClockDoesNotBecomeExplicit(t *testing.T){
	evidence:=&legalTurnTestEvidence{}
	s:=Service{tools:Toolset{
		ResolveLegalDocument:&tools.ResolveLegalDocumentTool{Reader:legalTurnTestDocuments{}},
		SearchLegalEvidence:evidence,
	}}
	prior:=ConversationState{LastIntent:IntentLegalLookup,Legal:&LegalContext{
		DocumentID:"environment-law",DocumentNumber:"72/2020/QH14",ArticleNumber:"1",AsOf:"2022-01-01",
	}}
	_,state,err:=s.AnswerTurn(t.Context(),Request{Question:"Khoản nào nói về trách nhiệm của doanh nghiệp?"},prior)
	if err!=nil || len(evidence.calls)!=1 || evidence.calls[0].AsOf=="2022-01-01" || state.Legal==nil || state.Legal.AsOfExplicit{
		t.Fatalf("legacy default date was carried as user intent: %+v calls=%+v %v",state,evidence.calls,err)
	}
}

func TestPlanningNameDoesNotTurnOSMInventoryIntoLaw(t *testing.T){
	for _,q:=range []string{
		"Quy hoạch Bắc Ninh có những khu công nghiệp nào?",
		"Quy hoạch Bắc Ninh có những KCN nào?",
	}{
		route,msg:=routeQuestion(Request{Question:q,BoundaryCode:boundaryAfter2025})
		if msg!="" || route.Intent!=IntentOSMFeatureList || route.BoundaryCode!=boundaryAfter2025 ||
			len(route.OSMFeatureTypes)!=1 || route.OSMFeatureTypes[0]!="industrial_area" || route.AreaName!="" || route.Question!=q{
			t.Fatalf("OSM planning inventory lost scope: %+v %s",route,msg)
		}
	}
	for _,q:=range []string{
		"Luật Quy hoạch quy định điều kiện gì để thành lập khu công nghiệp ở Bắc Ninh?",
		"Theo quy hoạch Bắc Ninh, có những khu công nghiệp nào dự kiến hình thành?",
		"Quy hoạch Bắc Ninh quy định thủ tục nào để điều chỉnh khu công nghiệp?",
		"Điều 1 Luật Quy hoạch nói gì về khu công nghiệp?",
	}{
		route,msg:=routeQuestion(Request{Question:q})
		if msg!="" || route.Intent!=IntentLegalLookup{
			t.Fatalf("planning regulation incorrectly used OSM: %+v %s",route,msg)
		}
	}
}
