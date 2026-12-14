package assistant

import (
 "context"
 "errors"
 "testing"

 "app/internal/assistant/tools"
 "app/internal/rag/search"
)

type plannerReviewComposer struct {
 answer search.Answer
 err error
}

func (f plannerReviewComposer) Compose(context.Context,string,string,search.Result)(search.Answer,error) {
 return f.answer,f.err
}

func reviewGroundedEvidence() tools.SearchLegalEvidenceOutput {
 return tools.SearchLegalEvidenceOutput{Status:"ok",Route:string(search.RouteScopedSearch),
  AnswerMode:string(search.AnswerGenerate),Evidence:[]tools.LegalEvidenceOutput{{
   DocumentID:"review-test-doc",DocumentNumber:"review-test-doc",Content:"Văn bản kiểm thử.",
   DateRank:0,AreaRank:2,
  }},
 }
}

func TestPlannerReviewComposerFailuresPreserveOnlyVerifiedEvidence(t *testing.T) {
 for _,c:=range []plannerReviewComposer{
  {err:errors.New("HTTP 429")},
  {err:errors.New("provider response truncated")},
  {err:context.DeadlineExceeded},
  {answer:search.Answer{Status:"unknown"}},
  {answer:search.Answer{Status:"answered",Claims:[]search.Claim{{Text:"fake",CitationIDs:[]string{"invalid"}}}}},
 } {
  s:=Service{composer:c}
  got,err:=s.answerLegal(t.Context(),"Quy định nào áp dụng?",reviewGroundedEvidence())
  if err!=nil||got.Status!="lookup_only"||len(got.Claims)!=0||len(got.Evidence)!=1{
   t.Fatalf("failed to preserve grounded evidence: %+v %v",got,err)
  }
 }
}

func TestPlannerReviewComposerDoesNotAnswerCancelledRequest(t *testing.T) {
 ctx,cancel:=context.WithCancel(t.Context())
 cancel()
 s:=Service{composer:plannerReviewComposer{err:context.Canceled}}
 _,err:=s.answerLegal(ctx,"Quy định nào áp dụng?",reviewGroundedEvidence())
 if !errors.Is(err, context.Canceled) {t.Fatalf("want client cancellation, got %v",err)}
}

