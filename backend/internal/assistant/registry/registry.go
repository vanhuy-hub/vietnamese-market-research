// Package registry describes the server-owned, read-only assistant tools.
package registry

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"sync"
	"time"
)

type Spec struct {
	Name string
	Description string
	Capabilities []string
	MaxTimeout time.Duration
}

type Status string

const (
	OK Status = "ok"
	Partial Status = "partial"
	NotFound Status = "not_found"
	Unavailable Status = "unavailable"
)

// Result carries typed data; the domain adapter attaches typed claims/evidence.
type Result struct {
	Status Status
	Data any
	Warnings []string
}

type Tool interface {
	Spec() Spec
	Execute(context.Context, json.RawMessage) (Result, error)
}

type Func struct {
	Definition Spec
	Run func(context.Context, json.RawMessage) (Result, error)
}

func (f Func) Spec() Spec { return f.Definition }
func (f Func) Execute(ctx context.Context, input json.RawMessage) (Result, error) {
	if f.Run == nil { return Result{}, fmt.Errorf("tool not configured") }
	return f.Run(ctx, input)
}

var toolName = regexp.MustCompile("^[a-z][a-z0-9_]{0,63}$")

type Registry struct {
	mu sync.RWMutex
	tools map[string]Tool
}

func (r *Registry) Register(tool Tool) error {
	if tool == nil { return fmt.Errorf("nil tool") }
	s := tool.Spec()
	if !toolName.MatchString(s.Name) || s.MaxTimeout <= 0 { return fmt.Errorf("invalid tool spec") }
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, exists := r.tools[s.Name]; exists { return fmt.Errorf("duplicate tool %q", s.Name) }
	if r.tools == nil { r.tools = make(map[string]Tool) }
	r.tools[s.Name] = tool
	return nil
}

func (r *Registry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

func (r *Registry) Describe(names []string) []Spec {
	out := make([]Spec, 0, min(len(names), 10))
	seen := make(map[string]bool)
	for _, name := range names {
		if len(out) == 10 { break }
		t, ok := r.Get(name)
		if !ok || seen[name] { continue }
		seen[name] = true
		s := t.Spec()
		s.Capabilities = append([]string(nil), s.Capabilities...)
		out = append(out, s)
	}
	return out
}
