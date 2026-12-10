package main

import "testing"

func TestParseAdminLevels(t *testing.T) {
	levels, err := parseAdminLevels("1,3,3")
	if err != nil {
		t.Fatal(err)
	}
	if len(levels) != 2 || levels[0] != 1 || levels[1] != 3 {
		t.Fatalf("levels = %v; want [1 3]", levels)
	}
}

func TestParseAdminLevelsRejectsLevelTwo(t *testing.T) {
	if _, err := parseAdminLevels("1,2"); err == nil {
		t.Fatal("expected unsupported level error")
	}
}
