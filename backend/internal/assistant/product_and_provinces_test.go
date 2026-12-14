package assistant

import (
 "context"
 "strings"
 "testing"

 "app/internal/domains"
 dbgen "app/internal/platform/database/sqlc"
)

type testProvinceCrosswalk []dbgen.ListAssistantProvinceCrosswalkRow

func (r testProvinceCrosswalk) ListAssistantProvinceCrosswalk(context.Context) ([]dbgen.ListAssistantProvinceCrosswalkRow,error) {
 return r,nil
}

func TestHelpAndProvinceToolsHandleOriginalQuestions(t *testing.T) {
 crosswalk:=testProvinceCrosswalk{
  {SourceCode:"24",SourceName:"Bắc Giang",TargetCode:"24",TargetName:"Bắc Ninh",ConversionDate:"2025-07-01"},
  {SourceCode:"27",SourceName:"Bắc Ninh",TargetCode:"24",TargetName:"Bắc Ninh",ConversionDate:"2025-07-01"},
  {SourceCode:"46",SourceName:"Huế",TargetCode:"46",TargetName:"Huế",ConversionDate:"2025-07-01"},
 }
 svc:=Service{tools:Toolset{ProvinceCrosswalk:crosswalk,ListProvinces:func(_ context.Context,code string)([]domains.ProvinceSummary,error){
  return []domains.ProvinceSummary{{Code:"01",Name:"Hà Nội",FullName:"Thành phố Hà Nội"}},nil
 }}}
 tests:=[]struct{question string; intent Intent; boundary string}{
  {"liệt kê các tỉnh trước sát nhập",intentProvinceDirectory,boundaryBefore2025},
  {"liệt kê các tỉnh sau sát nhập",intentProvinceDirectory,boundaryAfter2025},
  {"các tỉnh trước sát nhập",intentProvinceDirectory,boundaryBefore2025},
  {"các tỉnh sau sát nhập",intentProvinceDirectory,boundaryAfter2025},
  {"những tỉnh nào được gộp với nhau",intentProvinceMerger,""},
  {"đây là web gì",intentProductHelp,""},
  {"web này hỗ trợ nhà đầu tư như nào",intentProductHelp,""},
  {"web có những chức năng gì",intentProductHelp,""},
  {"chatbot hỗ trợ gì",intentProductHelp,""},
  {"tôi được hỏi những cái gì",intentProductHelp,""},
 }
 for _, test:=range tests {
  out,_,err:=svc.AnswerTurn(t.Context(),Request{Question:test.question,BoundaryCode:boundaryAfter2025},ConversationState{
   Pending:&PendingClarification{Kind:"area",OriginalQuestion:"Dân số của địa phương nào?"},
  })
  if err!=nil || out.Intent!=test.intent || out.Status!="answered" {t.Errorf("%q: %+v %v",test.question,out,err)}
  for _, claim:=range out.Claims {if claim.EvidenceIDs==nil {t.Errorf("%q emits null evidence_ids",test.question)}}
  if test.boundary!="" && (out.TemporalScope==nil || out.TemporalScope.BoundaryCode!=test.boundary){t.Errorf("%q picked the wrong boundary: %+v",test.question,out.TemporalScope)}
 }
 out,next,err:=svc.AnswerTurn(t.Context(),Request{Question:"Bắc Ninh mới gồm những tỉnh cũ nào?"},ConversationState{})
 if err!=nil || len(out.Claims)!=1 || !strings.Contains(out.Claims[0].Value,"Bắc Giang") {t.Fatalf("same-name remap: %+v %v",out,err)}
 out,_,err=svc.AnswerTurn(t.Context(),Request{Question:"Còn Huế?"},next)
 if err!=nil || len(out.Claims)!=1 || !strings.Contains(out.Claims[0].Value,"không gộp") {t.Fatalf("unchanged case: %+v %v",out,err)}
}

func TestProvinceTemporalToolsDoNotStealOtherQueries(t *testing.T) {
 for _, q:=range []string{"So sánh hạ tầng Bắc Ninh trước và sau sáp nhập","Độ phủ địa giới trước sáp nhập cấp xã","Dân số Bắc Ninh sau sáp nhập?"} {
  if mode:=transitionIntent(Request{Question:q},foldQuestion(q),ConversationState{});mode!="" {t.Errorf("%q unexpectedly routed to %s",q,mode)}
 }
 for _, q:=range []string{"Nghị quyết 202/2025/QH15 có hiệu lực ngày nào?","Mã hành chính mới từ ngày nào?"} {
  if mode:=transitionIntent(Request{Question:q},foldQuestion(q),ConversationState{});mode!="dates" {t.Errorf("%q missing independent date lookup: %s",q,mode)}
 }
}
