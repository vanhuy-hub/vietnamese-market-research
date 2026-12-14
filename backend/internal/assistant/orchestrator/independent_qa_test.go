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

func TestIndependentQAExecutionBounds(t *testing.T) {
	var r registry.Registry
	var calls atomic.Int32
	if err := r.Register(registry.Func{
		Definition: registry.Spec{Name: "fixture", MaxTimeout: 50 * time.Millisecond},
		Run: func(ctx context.Context, in json.RawMessage) (registry.Result, error) {
			calls.Add(1)
			switch string(in) {
			case "false":
				return registry.Result{}, errors.New("private fixture error")
			case "null":
				<-ctx.Done()
				return registry.Result{Status: registry.OK}, nil
			default:
				return registry.Result{Status: registry.OK, Data: "fixture evidence"}, nil
			}
		},
	}); err != nil {
		t.Fatal(err)
	}

	tooMany := make([]Call, MaxDataCalls+1)
	tooMany[0] = Call{ID: "would_run", Tool: "fixture"}
	for _, plan := range []Plan{
		{Data: tooMany},
		{Data: []Call{{ID: "a", Tool: "fixture"}, {ID: "a", Tool: "fixture"}}},
		{Data: []Call{{ID: "a", Tool: "fixture"}, {ID: "b", Tool: "outside_registry"}}},
	} {
		if _, err := Execute(context.Background(), &r, plan); err == nil || calls.Load() != 0 {
			t.Fatalf("invalid plan must fail before any tool call, calls=%d err=%v", calls.Load(), err)
		}
	}

	out, err := Execute(context.Background(), &r, Plan{Data: []Call{
		{ID: "slow", Tool: "fixture", Input: json.RawMessage("null")},
		{ID: "keep", Tool: "fixture", Input: json.RawMessage("true")},
		{ID: "missing", Tool: "fixture", Input: json.RawMessage("false")},
	}})
	if err != nil || len(out.Observations) != 3 || len(out.Missing) != 2 {
		t.Fatalf("unexpected partial bundle: %+v, err=%v", out, err)
	}
	if out.Observations[0].ID != "slow" || out.Observations[0].Result.Status != registry.Unavailable ||
		out.Observations[1].ID != "keep" || out.Observations[1].Result.Data != "fixture evidence" ||
		out.Observations[2].ID != "missing" || out.Missing[0] != "slow" || out.Missing[1] != "missing" {
		t.Fatalf("partial evidence or plan order lost: %+v", out)
	}

	before := calls.Load()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Execute(ctx, &r, Plan{Data: []Call{{ID: "cancelled", Tool: "fixture"}}}); !errors.Is(err, context.Canceled) || calls.Load() != before {
		t.Fatalf("cancelled plan called tools or lost cancellation: calls=%d err=%v", calls.Load(), err)
	}
}
