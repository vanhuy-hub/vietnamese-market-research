package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"app/internal/assistant/registry"
)

func TestExecutorRejectsBeforeRunningAndKeepsPartial(t *testing.T) {
	var r registry.Registry
	var calls atomic.Int32
	if err:=r.Register(registry.Func{Definition:registry.Spec{Name:"metric",MaxTimeout:time.Second},Run:func(_ context.Context,in json.RawMessage)(registry.Result,error){
		calls.Add(1)
		if string(in)=="false" {return registry.Result{},errors.New("internal error")}
		return registry.Result{Status:registry.OK,Data:42},nil
	}});err!=nil{t.Fatal(err)}
	invalid:=Plan{Data:[]Call{{ID:"1",Tool:"metric"},{ID:"2",Tool:"not_registered"}}}
	if _,err:=Execute(context.Background(),&r,invalid);err==nil || calls.Load()!=0 {t.Fatalf("invalid plan executed, calls=%d",calls.Load())}
	valid:=Plan{Data:[]Call{{ID:"1",Tool:"metric",Input:json.RawMessage("false")},{ID:"2",Tool:"metric",Input:json.RawMessage("true")}}}
	out,err:=Execute(context.Background(),&r,valid)
	if err!=nil || len(out.Observations)!=2 || out.Observations[0].ID!="1" ||
		out.Observations[0].Result.Status!=registry.Unavailable || out.Observations[1].Result.Data!=42 ||
		len(out.Missing)!=1 || out.Missing[0]!="1" {
		t.Fatalf("bundle=%+v err=%v",out,err)
	}
}

func TestExecutorCapsTimeout(t *testing.T) {
	var r registry.Registry
	if err:=r.Register(registry.Func{Definition:registry.Spec{Name:"slow",MaxTimeout:5*time.Millisecond},Run:func(ctx context.Context,_ json.RawMessage)(registry.Result,error){
		<-ctx.Done()
		return registry.Result{},ctx.Err()
	}});err!=nil{t.Fatal(err)}
	out,err:=Execute(context.Background(),&r,Plan{Data:[]Call{{ID:"slow",Tool:"slow"}}})
	if err!=nil || len(out.Missing)!=1 {t.Fatalf("bundle=%+v err=%v",out,err)}
}
