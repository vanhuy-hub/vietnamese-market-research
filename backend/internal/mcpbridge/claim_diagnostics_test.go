package mcpbridge

import (
	"encoding/json"
	"errors"
	"reflect"
	"testing"

	"app/internal/assistant"
	"app/internal/assistant/tools"
	"app/internal/mcpagent"
)

func TestClaimDiagnosticEvidenceIDs(t *testing.T) {
	got := diagnosticEvidenceIDs([]string{"E1", "E2", "E1", "E3\nforged", "token=SECRET", "E0", "E1234567", "E42"})
	if !reflect.DeepEqual(got, []string{"E1", "E2", "E42"}) { t.Fatalf("IDs=%v", got) }
	if diagnosticClaimKind("secret")!="unknown" { t.Fatal("unexpected model-supplied kind exposed") }
}

func TestClaimRejectionReasonCodes(t *testing.T) {
	p:=assistant.Evidence{ID:"E1",Kind:"planning",CatalogText:"Dữ liệu phủ quy hoạch 3,18 km²"}
	rows:=map[string]assistant.Evidence{"E1":p}
	cases:=[]struct{text string; ids []string; want string}{
		{"Có dữ liệu.",nil,"missing_citation"},
		{"Có dữ liệu.",[]string{"E2"},"unknown_citation"},
		{"Dữ liệu 99999.",[]string{"E1"},"numeric_literal_not_in_citation"},
		{"Dự án được cấp phép.",[]string{"E1"},"planning_claim_exceeds_snapshot"},
		{"Dữ liệu phủ quy hoạch 3,18 km².",[]string{"E1"},""},
	}
	for _, c := range cases {
		if got:=claimRejectionReason(c.text,c.ids,rows); got!=c.want { t.Errorf("reason=%q want %q",got,c.want) }
		if got:=validateClaim(c.text,c.ids,rows); got!=(c.want=="") { t.Fatal("validator differs from reason outcome") }
	}
}

func TestRecommendationOutcomeDistinguishesMissingRejectedAndRendered(t *testing.T) {
	for _,c:=range []struct{expected bool; generated,rejected,rendered int; want string}{
		{true,0,0,0,"missing"},
		{true,1,1,0,"rejected"},
		{true,2,1,1,"rendered"},
		{true,1,0,0,"not_rendered"},
		{false,0,0,0,"not_requested"},
	}{
		if got:=recommendationOutcome(c.expected,c.generated,c.rejected,c.rendered);got!=c.want {t.Errorf("outcome=%s want %s",got,c.want)}
	}
}

// Frozen supermarket evidence: a valid conditional recommendation survives
// other bad claims and a partial Composer error. No live LLM/database call.
func TestProjectedRecommendationPreservedWithFrozenWardPair(t *testing.T) {
	q:="Tôi muốn mở siêu thị ở Đà Nẵng, nên chọn Hải Châu hay Cẩm Lệ? Xét dân số, thu nhập, cạnh tranh và quy hoạch thương mại."
	a:=assistant.Evidence{ID:"E1",Kind:"catalog",Area:&tools.MarketAreaReference{ID:1,FullName:"Phường Hải Châu",AdminLevel:3,BoundaryCode:"vn_admin_2025_34"},CatalogText:"Phường Hải Châu: Dân số: 131.427 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)"}
	b:=assistant.Evidence{ID:"E2",Kind:"catalog",Area:&tools.MarketAreaReference{ID:2,FullName:"Phường Cẩm Lệ",AdminLevel:3,BoundaryCode:"vn_admin_2025_34"},CatalogText:"Phường Cẩm Lệ: Dân số: 78.837 người (Bản chụp 2026, chưa rõ kỳ thống kê; nguồn Bản đồ Đà Nẵng)"}
	rows:=map[string]assistant.Evidence{"E1":a,"E2":b}
	provenance:=map[string]string{"E1":"query_indicators","E2":"query_indicators"}
	var raw mcpagent.Answer
	if err:=json.Unmarshal([]byte(`{"claims":[{"kind":"fact","text":"Dân số là 99999 người.","sources":["E1"]},{"kind":"recommendation","text":"Nếu ưu tiên nhu cầu dân cư, Hải Châu đáng khảo sát trước do dân số cao hơn; chưa đủ để kết luận cạnh tranh hoặc quy hoạch thương mại.","sources":["E1","E2"]}],"missing":"Chưa xác minh đối thủ trực tiếp."}`),&raw);err!=nil {t.Fatal(err)}
	result:=assistant.Result{Status:"insufficient_evidence",Evidence:[]assistant.Evidence{a,b}}
	applyProjectedAnswer(q,"advisory",raw,errors.New("partial"),&result,rows,provenance,false)
	if result.Status!="partial_answer" {t.Fatalf("status=%s",result.Status)}
	found:=false
	for _,c:=range result.Claims {
		if c.Section=="Khuyến nghị có điều kiện" && reflect.DeepEqual(c.EvidenceIDs,[]string{"E1","E2"}) {found=true}
	}
	if !found { t.Fatal("valid conditional recommendation not retained") }
	if got:=conditionalClaimRejectionReason(q,"recommendation",raw.Claims[1].Text,[]string{"E1"},rows,provenance);got!="comparable_area_pair_required" {t.Fatalf("reason=%s",got)}
}
