package harmonized

import (
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadAggregationConfigProductionRules(t *testing.T) {
	t.Parallel()

	path := filepath.Join(
		"..",
		"..",
		"..",
		"config",
		"indicator_aggregation_rules.json",
	)

	config, err := LoadAggregationConfig(path)
	if err != nil {
		t.Fatalf("LoadAggregationConfig() error = %v", err)
	}

	methodCounts := map[string]int{}
	for _, rule := range config.Rules {
		methodCounts[rule.Method]++
	}

	if got, want := len(config.Rules), 50; got != want {
		t.Fatalf("rule count = %d, want %d", got, want)
	}
	if got, want := methodCounts["sum"], 28; got != want {
		t.Fatalf("sum rule count = %d, want %d", got, want)
	}
	if got, want := methodCounts["ratio"], 2; got != want {
		t.Fatalf("ratio rule count = %d, want %d", got, want)
	}
	if got, want := methodCounts["weighted_average"], 1; got != want {
		t.Fatalf("weighted_average rule count = %d, want %d", got, want)
	}
	if got, want := methodCounts["unsupported"], 19; got != want {
		t.Fatalf("unsupported rule count = %d, want %d", got, want)
	}
}

func TestAggregationConfigValidateRejectsWeightedAverageWithoutWeight(t *testing.T) {
	t.Parallel()

	config := validAggregationTestConfig()
	config.Rules[1] = AggregationRule{
		IndicatorCode:  "weighted",
		Method:         "weighted_average",
		Multiplier:     json.Number("1"),
		MethodologyURL: "https://example.com/weighted",
		Metadata:       map[string]any{},
	}

	err := config.Validate()
	if err == nil || !strings.Contains(err.Error(), "requires weight_indicator_code") {
		t.Fatalf("Validate() error = %v, want missing weight error", err)
	}
}

func TestAggregationConfigValidateRejectsRatioWithoutRule(t *testing.T) {
	t.Parallel()

	config := validAggregationTestConfig()
	config.Rules[1].DenominatorIndicatorCode = "missing_denominator"

	err := config.Validate()
	if err == nil || !strings.Contains(err.Error(), "has no aggregation rule") {
		t.Fatalf("Validate() error = %v, want missing dependency error", err)
	}
}

func TestAggregationConfigValidateRejectsRatioDependingOnUnsupported(t *testing.T) {
	t.Parallel()

	config := validAggregationTestConfig()
	config.Rules[0].Method = "unsupported"
	config.Rules[0].UnsupportedReason = "missing component"

	err := config.Validate()
	if err == nil || !strings.Contains(err.Error(), "must use method sum") {
		t.Fatalf("Validate() error = %v, want unsupported dependency error", err)
	}
}

func validAggregationTestConfig() AggregationConfig {
	return AggregationConfig{
		Version: 1,
		Rules: []AggregationRule{
			{
				IndicatorCode:  "numerator",
				Method:         "sum",
				Multiplier:     json.Number("1"),
				MethodologyURL: "https://example.com/numerator",
				Metadata:       map[string]any{},
			},
			{
				IndicatorCode:            "ratio",
				Method:                   "ratio",
				NumeratorIndicatorCode:   "numerator",
				DenominatorIndicatorCode: "denominator",
				Multiplier:               json.Number("100"),
				MethodologyURL:           "https://example.com/ratio",
				Metadata:                 map[string]any{},
			},
			{
				IndicatorCode:  "denominator",
				Method:         "sum",
				Multiplier:     json.Number("1"),
				MethodologyURL: "https://example.com/denominator",
				Metadata:       map[string]any{},
			},
		},
	}
}
