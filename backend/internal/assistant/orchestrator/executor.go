// Package orchestrator executes finite plans compiled by the server, not by Gemini.
package orchestrator

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"app/internal/assistant/registry"
)

const (
	MaxResolvers = 2
	MaxDataCalls = 8
	maxParallel = 4
)

type Call struct {
	ID, Tool string
	Input json.RawMessage
}

type Plan struct {
	Resolvers []Call // Ordered, required; stop when a resolver fails.
	Data []Call      // Independent; keep partial results if one tool fails.
}

type Observation struct {
	ID string
	Result registry.Result
}

type EvidenceBundle struct {
	Observations []Observation
	Missing []string
}

func Validate(p Plan, r *registry.Registry) error {
	if r == nil || len(p.Resolvers) > MaxResolvers || len(p.Data) > MaxDataCalls { return fmt.Errorf("invalid execution budget") }
	seen := make(map[string]bool)
	for _, group := range [][]Call{p.Resolvers, p.Data} {
		for _, call := range group {
			if call.ID == "" || seen[call.ID] || len(call.Input) > 4096 || len(call.Input) > 0 && !json.Valid(call.Input) {
				return fmt.Errorf("invalid execution call")
			}
			if _, ok := r.Get(call.Tool); !ok { return fmt.Errorf("unregistered tool") }
			seen[call.ID] = true
		}
	}
	return nil
}

func Execute(ctx context.Context, r *registry.Registry, p Plan) (EvidenceBundle, error) {
	var out EvidenceBundle
	if err := Validate(p, r); err != nil { return out, err }
	run := func(c Call) Observation {
		obs := Observation{ID:c.ID, Result:registry.Result{Status:registry.Unavailable}}
		if ctx.Err() != nil { return obs }
		t, _ := r.Get(c.Tool)
		timeout := min(t.Spec().MaxTimeout, 10*time.Second)
		call, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		result, err := t.Execute(call, c.Input)
		if err == nil && call.Err() == nil {
			switch result.Status {
			case registry.OK, registry.Partial, registry.NotFound, registry.Unavailable:
				obs.Result = result
			}
		}
		return obs
	}
	for _, c := range p.Resolvers {
		obs := run(c)
		out.Observations = append(out.Observations, obs)
		if obs.Result.Status != registry.OK {
			out.Missing = append(out.Missing, c.ID)
			return out, ctx.Err()
		}
	}
	if ctx.Err() != nil { return out, ctx.Err() }
	data := make([]Observation, len(p.Data))
	sem := make(chan struct{}, maxParallel)
	var wg sync.WaitGroup
	for i, c := range p.Data {
		wg.Add(1)
		go func() {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
				defer func(){ <-sem }()
				data[i] = run(c)
			case <-ctx.Done():
				data[i] = Observation{ID:c.ID, Result:registry.Result{Status:registry.Unavailable}}
			}
		}()
	}
	wg.Wait()
	out.Observations = append(out.Observations, data...)
	for _, item := range data {
		if item.Result.Status != registry.OK { out.Missing = append(out.Missing, item.ID) }
	}
	return out, ctx.Err()
}
