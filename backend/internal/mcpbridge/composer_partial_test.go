package mcpbridge

import (
	"encoding/json"
	"errors"
	"testing"

	"app/internal/assistant"
	"app/internal/mcpagent"
)

func TestProjectedAnswerRetainsValidClaims(t *testing.T) {
	var raw mcpagent.Answer
	if err:=json.Unmarshal([]byte(`{"claims":[{"text":"Một phần có căn cứ.","sources":["E1"]},{"text":"Số liệu 99999.","sources":["E2"]}],"missing":"Chưa có dữ liệu năm khác."}`), &raw);err!=nil {t.Fatal(err)}
	evidence:=[]assistant.Evidence{{ID:"E1",Kind:"catalog",CatalogText:"Một phần có căn cứ."},{ID:"E2",Kind:"catalog",CatalogText:"Một nguồn khác."}}
	result:=assistant.Result{Status:"insufficient_evidence",Evidence:evidence}
	applyProjectedAnswer("Câu hỏi tổng hợp","general",raw,nil,&result,map[string]assistant.Evidence{"E1":evidence[0],"E2":evidence[1]},nil,false)
	if result.Status!="partial_answer" || len(result.Claims)!=1 || len(result.Evidence)!=1 || result.Evidence[0].ID!="E1" {t.Fatalf("result=%+v",result)}
	if result.Message=="" {t.Fatal("missing limitation")}
}

func TestProjectedAnswerClarificationDoesNotInventFallback(t *testing.T) {
	var raw mcpagent.Answer
	if err:=json.Unmarshal([]byte(`{"claims":[],"missing":"","clarification":"Bạn đang hỏi tỉnh nào?"}`), &raw);err!=nil {t.Fatal(err)}
	row:=assistant.Evidence{ID:"E1",Kind:"catalog",CatalogText:"metadata"}
	result:=assistant.Result{Status:"insufficient_evidence",Evidence:[]assistant.Evidence{row}}
	applyProjectedAnswer("Tỉnh đó","general",raw,nil,&result,map[string]assistant.Evidence{"E1":row},map[string]string{"E1":"resolve_admin_area"},false)
	if result.Status!="needs_clarification" || len(result.Claims)!=0 || len(result.Evidence)!=0 {t.Fatalf("result=%+v",result)}
}

func TestProjectedAnswerParserFailureRetainsExistingValidClaim(t *testing.T) {
	var raw mcpagent.Answer
	if err:=json.Unmarshal([]byte(`{"claims":[{"text":"Nguồn có căn cứ.","sources":["E1"]}],"missing":""}`), &raw);err!=nil {t.Fatal(err)}
	row:=assistant.Evidence{ID:"E1",Kind:"catalog",CatalogText:"Nguồn có căn cứ."}
	result:=assistant.Result{Status:"insufficient_evidence",Evidence:[]assistant.Evidence{row}}
	applyProjectedAnswer("Câu hỏi","general",raw,errors.New("invalid claim was removed"),&result,map[string]assistant.Evidence{"E1":row},nil,false)
	if result.Status!="partial_answer" || len(result.Claims)!=1 {t.Fatalf("result=%+v",result)}
}

func TestUncitedFallbackSupplementDeduplicatesAndBounds(t *testing.T) {
	result:=assistant.Result{Claims:[]assistant.Claim{{Text:"Có căn cứ",EvidenceIDs:[]string{"E1"}}}}
	available:=map[string]assistant.Evidence{"E1":{ID:"E1"},"E2":{ID:"E2"},"E3":{ID:"E3"}}
	used:=map[string]bool{"E1":true}
	fallback:=[]assistant.Claim{
		{Text:"Đã dùng",EvidenceIDs:[]string{"E1"}},
		{Text:"Dữ liệu bổ sung",EvidenceIDs:[]string{"E2"}},
		{Text:"Trùng",EvidenceIDs:[]string{"E2"}},
		{Text:"Thiếu nguồn",EvidenceIDs:[]string{"E9"}},
		{Text:"Dữ liệu bổ sung khác",EvidenceIDs:[]string{"E3"}},
	}
	if count:=appendUncitedFallbackClaims(&result,fallback,used,available);count!=2 || len(result.Claims)!=3 || !used["E2"] || !used["E3"] {
		t.Fatalf("result=%+v count=%d",result,count)
	}
}
