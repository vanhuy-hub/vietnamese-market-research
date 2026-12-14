package assistant

import (
	"context"
	"strings"
	"testing"

	"app/internal/assistant/planner"
)

func TestV2ScopeClarificationContinuesWithoutPlanner(t *testing.T) {
	calls:=0
	s:=Service{tools:plannerFirstFixtures(),turnPlanner:turnPlannerFixture(func(context.Context,planner.TurnInput)(planner.TurnPlan,error){
		calls++
		return planner.TurnPlan{},planner.ErrProviderRateLimited
	})}
	out,next,err:=s.AnswerTurn(t.Context(),Request{Question:"Gợi ý đầu tư logistics"},ConversationState{})
	if err!=nil || out.Status!="needs_clarification" || next.Pending==nil || next.Pending.Kind!="investment_scope" || calls!=1 {
		t.Fatalf("out=%+v next=%+v calls=%d err=%v",out,next,calls,err)
	}
	out,next,err=s.AnswerTurn(t.Context(),Request{Question:"Toàn quốc"},next)
	if err!=nil || out.Status!="insufficient_evidence" || next.Pending!=nil || !strings.Contains(out.Message,"dữ liệu vận tải") || calls!=1 {
		t.Fatalf("out=%+v next=%+v calls=%d err=%v",out,next,calls,err)
	}
}
