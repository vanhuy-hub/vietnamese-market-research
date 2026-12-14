package assistant

import (
	"strings"
	"testing"

	"app/internal/assistant/tools"
)

func TestLegalRoutingSeparatesSourceReadingFromApplicability(t *testing.T){
	cases:=[]struct{q,want string}{
		{"Nội dung Luật Đất đai",legalModeOverview},
		{"Cho tôi đọc toàn văn Luật 31/2024/QH15",legalModeExtract},
		{"Luật Đất đai 31/2024/QH15",legalModeOverview},
		{"18/VBHN-BXD",legalModeOverview},
		{"Trích Điều 1 của 41 / VBHN-BNNMT",legalModeExtract},
		{"Điều 1",legalModeExtract},
		{"Trích Điều 1 Luật Đất đai",legalModeExtract},
		{"Giải thích Điều 1 Luật Đất đai",legalModeContent},
		{"Luật Đất đai 31/2024/QH15 có hiệu lực từ ngày nào?",""},
		{"Điều 1 Luật Đất đai có áp dụng cho hồ sơ của tôi không?",""},
		{"Tóm tắt Luật Đất đai và cho biết trường hợp nào được điều chỉnh?",""},
		{"Luật Đất đai quy định gì về điều kiện thu hồi đất?",""},
		{"Khi nào được điều chỉnh cục bộ quy hoạch tỉnh?",""},
	}
	for _,tc:=range cases{
		route,msg:=routeQuestion(Request{Question:tc.q})
		if msg!="" || route.Intent!=IntentLegalLookup || route.LegalReadMode!=tc.want{
			t.Fatalf("%q: expected %q legal mode, route=%+v msg=%s",tc.q,tc.want,route,msg)
		}
	}
}

func TestNationwideLawIgnoresMapButKeepsExplicitHistoricalOrLocal(t *testing.T){
	mapScope:=&TemporalScope{BoundaryCode:boundaryBefore2025,BoundaryAsOf:"2024-12-31",DataAsOf:"2024-11-01",SnapshotID:99}
	req:=Request{Question:"Khi nào được điều chỉnh cục bộ quy hoạch tỉnh?",BoundaryCode:boundaryBefore2025,TemporalScope:mapScope}
	route,msg:=routeQuestion(req)
	if msg!="" || route.Intent!=IntentLegalLookup || route.BoundaryCode!="" || route.TemporalScope!=nil{
		t.Fatalf("UI map scope leaked into nationwide law: %+v %s",route,msg)
	}
	req.Question="Luật Quy hoạch áp dụng tại Hà Nội trước sáp nhập?"
	route,msg=routeQuestion(req)
	if msg!="" || route.BoundaryCode!=boundaryBefore2025 || route.TemporalScope==nil ||
		route.TemporalScope.BoundaryAsOf!="" || route.TemporalScope.DataAsOf!="" || route.TemporalScope.SnapshotID!=0{
		t.Fatalf("historic legal selector must survive without map date or snapshot: %+v %s",route,msg)
	}
	req.Question="Luật Quy hoạch đang áp dụng như thế nào?"
	req.AreaName="Hà Nội"
	route,msg=routeQuestion(req)
	if msg!="" || route.AreaName!="Hà Nội" || route.BoundaryCode!=boundaryBefore2025{
		t.Fatalf("explicit locality no longer scoped: %+v %s",route,msg)
	}
	req.AreaName=""
	req.Question="Luật Quy hoạch đang áp dụng như thế nào tại Hà Nội theo địa giới ngày 31/12/2023?"
	route,msg=routeQuestion(req)
	if msg!="" || route.TemporalScope==nil || route.TemporalScope.BoundaryAsOf!="2023-12-31" || route.AsOf!=""{
		t.Fatalf("explicit geography day must replace map without becoming legal date: %+v %s",route,msg)
	}
}

func TestExactLegalDocumentSelectionDoesNotUseValidity(t *testing.T){
	candidates:=[]tools.DocumentCandidate{
		{ID:"unknown",Number:"31/2024/QH15",Title:"Luật Đất đai",MatchRank:0,ValidityStatus:"unknown"},
		{ID:"other",Number:"99/2025/QH15",Title:"Luật sửa đổi Luật Đất đai",MatchRank:3,EffectiveOnDate:true},
	}
	for _,lookup:=range []string{"31 / 2024 / QH15","Luật Đất đai"}{
		doc:=pickExactLegalDocument(candidates,lookup,"")
		if doc==nil || doc.ID!="unknown"{t.Fatalf("unverified exact identity %q was not picked: %+v",lookup,doc)}
	}
	if doc:=pickExactLegalDocument(candidates[1:],"Đất đai","");doc!=nil{t.Fatalf("fuzzy match auto-selected: %+v",doc)}
	aliases:=[]tools.DocumentCandidate{
		{ID:"a",Number:"123/2025/QH15",Title:"Luật A",MatchRank:1},
		{ID:"b",Number:"124/2025/QH15",Title:"Luật B",MatchRank:1,EffectiveOnDate:true},
	}
	if doc:=pickExactLegalDocument(aliases,"Luật quy hoạch","");doc!=nil{t.Fatalf("validity broke ambiguous identification: %+v",doc)}
	titleAndAlias:=[]tools.DocumentCandidate{
		{ID:"title",Title:"Luật Quy hoạch",MatchRank:2},
		{ID:"alias",Title:"Luật Quy hoạch 2025",MatchRank:1},
	}
	if doc:=pickExactLegalDocument(titleAndAlias,"Luật quy hoạch","");doc!=nil{t.Fatalf("exact title/alias collision guessed a document: %+v",doc)}
	if doc:=pickExactLegalDocument(aliases,"Luật quy hoạch","a");doc==nil || doc.ID!="a"{t.Fatalf("explicit selection lost: %+v",doc)}
	if doc:=pickExactLegalDocument(aliases,"Luật quy hoạch","removed");doc!=nil{t.Fatalf("stale choice silently replaced: %+v",doc)}
	consolidated:=[]tools.DocumentCandidate{{ID:"later",Number:"18/2026/VBHN-BXD",MatchRank:0},{ID:"exact",Number:"18/VBHN-BXD",MatchRank:0}}
	if doc:=pickExactLegalDocument(consolidated,"18/VBHN-BXD","");doc==nil || doc.ID!="exact"{t.Fatalf("consolidated number substituted a year: %+v",doc)}
	if doc:=pickExactLegalDocument(consolidated[:1],"18/VBHN-BXD","");doc!=nil{t.Fatalf("year was inferred for consolidated number: %+v",doc)}
	q:="Tóm tắt Luật sửa đổi Luật Đất đai"
	if title,_:=documentEntity(q,foldQuestion(q));!strings.Contains(title,"sua doi"){
		t.Fatalf("amending law was silently collapsed to original title: %q",title)
	}
}
