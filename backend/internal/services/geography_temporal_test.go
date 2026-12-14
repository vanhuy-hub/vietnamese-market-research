package services

import (
	"app/internal/domains"
	"testing"
)

func TestMatchDatedBoundarySet(t *testing.T) {
	sets := []domains.BoundarySet{
		{ID: 1, Code: "old", EffectiveFrom: "2008-08-01", EffectiveTo: "2025-06-30"},
		{ID: 2, Code: "new", EffectiveFrom: "2025-07-01", IsActive: true},
		{ID: 3, Code: "undated"},
	}
	for _, tc := range []struct{ date, code string }{
		{"2024-12-31", "old"}, {"2025-06-30", "old"}, {"2025-07-01", "new"}, {"2026-01-01", "new"}, {"1990-01-01", ""},
	} {
		t.Run(tc.date, func(t *testing.T) {
			got, err := matchDatedBoundarySet(sets, tc.date)
			if tc.code == "" {
				if err == nil {
					t.Fatalf("unexpected fallback: %v", got)
				}
				return
			}
			if err != nil || got.Code != tc.code {
				t.Fatalf("code %q, error %v; want %q", got.Code, err, tc.code)
			}
		})
	}
}

func TestMatchDatedBoundarySetDoesNotChooseArbitrarily(t *testing.T) {
	_, err := matchDatedBoundarySet([]domains.BoundarySet{
		{ID: 1, EffectiveFrom: "2024-01-01"},
		{ID: 2, EffectiveFrom: "2025-01-01", IsActive: true},
	}, "2025-02-01")
	if err == nil {
		t.Fatal("overlapping dated sets require an explicit choice")
	}
}
