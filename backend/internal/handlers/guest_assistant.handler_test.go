package handlers

import (
    "testing"

    "app/internal/assistant"
)

func TestGuestStateSignature(t *testing.T) {
    handler := NewGuestAssistantHandler(nil, nil, "test-secret")
    state := assistant.ConversationState{MCP: &assistant.MCPContext{
        PriorQuestions: []string{"Dân số Đà Nẵng?"},
    }}
    if handler.trustedState(state).MCP != nil {
        t.Fatal("unsigned state must not be trusted")
    }
    state.GuestSignature = handler.signature(state)
    trusted := handler.trustedState(state)
    if trusted.MCP == nil || trusted.GuestSignature != "" {
        t.Fatal("valid state should be accepted with signature stripped before execution")
    }
    state.MCP.PriorQuestions[0] = "other question"
    if handler.trustedState(state).MCP != nil {
        t.Fatal("tampered state must be rejected")
    }
}
