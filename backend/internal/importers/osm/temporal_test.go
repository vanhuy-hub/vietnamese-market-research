package osm

import "testing"

func TestSnapshotDateRequiresAnExplicitValidDayWhenPresent(t *testing.T) {
	cases := []struct {
		input string
		empty bool
		invalid bool
	}{
		{"", true, false},
		{" 2025-03-01 ", false, false},
		{"2024-02-29", false, false},
		{"2025-02-29", false, true},
		{"vietnam-250301", false, true},
		{"2025", false, true},
		{"2003-12-31", false, true},
	}
	for _, tt := range cases {
		got, err := parseSnapshotDate(tt.input)
		if (err != nil) != tt.invalid || err == nil && got.IsZero() != tt.empty {
			t.Errorf("parseSnapshotDate(%q) = %v, %v", tt.input, got, err)
		}
	}
}
