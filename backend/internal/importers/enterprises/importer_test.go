package enterprises

import "testing"

func ptr(n float64) *float64 { return &n }

func TestChooseCandidate(t *testing.T) {
	a := candidate{Latitude: ptr(16), Longitude: ptr(108), Rank: 2, Accuracy: "street_approximate"}
	b := candidate{Latitude: ptr(16.1), Longitude: ptr(108), Rank: 2, Accuracy: "street_approximate"}
	t.Run("single approximate", func(t *testing.T) {
		got, err := chooseCandidate(record{
			Candidates: []candidate{a}, SuggestedLat: ptr(16), SuggestedLon: ptr(108), Accuracy: a.Accuracy,
		})
		if err != nil || got == nil || got.Accuracy != a.Accuracy {
			t.Fatalf("candidate=%+v err=%v", got, err)
		}
	})
	t.Run("ambiguous leaves location empty", func(t *testing.T) {
		got, err := chooseCandidate(record{Candidates: []candidate{a, b}})
		if err != nil || got != nil {
			t.Fatalf("candidate=%+v err=%v", got, err)
		}
	})
	t.Run("rejects fabricated suggestion", func(t *testing.T) {
		_, err := chooseCandidate(record{
			Candidates: []candidate{a}, SuggestedLat: ptr(15), SuggestedLon: ptr(108), Accuracy: a.Accuracy,
		})
		if err == nil {
			t.Fatal("expected error")
		}
	})
	t.Run("rejects invalid rank", func(t *testing.T) {
		invalid := a
		invalid.Rank = 3
		_, err := chooseCandidate(record{Candidates: []candidate{invalid}})
		if err == nil {
			t.Fatal("expected error")
		}
	})
}

func TestSourceKey(t *testing.T) {
	if got := keyFor(record{TaxCode: "0400100489"}); got != "tax:0400100489" {
		t.Fatalf("unexpected tax key %q", got)
	}
	if keyFor(record{Name: "ABC", Address: "A", Row: 2}) !=
		keyFor(record{Name: "abc", Address: "A", Row: 99}) {
		t.Fatal("identity should not depend on source row")
	}
	if keyFor(record{Name: "ABC", Address: "A"}) ==
		keyFor(record{Name: "ABC", Address: "B"}) {
		t.Fatal("distinct addresses should not share a no-tax identity")
	}
}
