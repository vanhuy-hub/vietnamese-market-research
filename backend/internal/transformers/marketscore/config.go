// Package marketscore builds versioned decision-support scores from reviewed
// Gold indicators. Scores are deliberately separate from official source facts.
package marketscore

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"strings"
)

type Config struct {
	Version int           `json:"version"`
	Scores  []ScoreConfig `json:"scores"`
}

type ScoreConfig struct {
	IndicatorCode       string            `json:"indicator_code"`
	DefinitionVersion   int               `json:"definition_version"`
	Method              string            `json:"method"`
	Unit                string            `json:"unit"`
	MinimumHistoryYears int               `json:"minimum_history_years,omitempty"`
	Components          []ComponentConfig `json:"components"`
}

type ComponentConfig struct {
	Role                     string      `json:"role"`
	IndicatorCode            string      `json:"indicator_code"`
	DenominatorIndicatorCode string      `json:"denominator_indicator_code,omitempty"`
	Transform                string      `json:"transform"`
	WindowYears              int         `json:"window_years,omitempty"`
	Multiplier               json.Number `json:"multiplier,omitempty"`
	Weight                   json.Number `json:"weight"`
}

func LoadConfig(path string) (Config, error) {
	file, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open market score config: %w", err)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	decoder.UseNumber()

	var config Config
	if err := decoder.Decode(&config); err != nil {
		return Config{}, fmt.Errorf("decode market score config: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); !errors.Is(err, io.EOF) {
		if err == nil {
			return Config{}, errors.New("market score config contains multiple JSON values")
		}
		return Config{}, fmt.Errorf("read market score config tail: %w", err)
	}

	if err := config.Validate(); err != nil {
		return Config{}, err
	}
	return config, nil
}

func (config Config) Validate() error {
	if config.Version != 1 {
		return fmt.Errorf("unsupported market score config version %d", config.Version)
	}
	if len(config.Scores) == 0 {
		return errors.New("market score config must define at least one derived indicator")
	}

	seen := map[string]struct{}{}
	for scoreIndex, score := range config.Scores {
		if strings.TrimSpace(score.IndicatorCode) == "" || score.IndicatorCode != strings.TrimSpace(score.IndicatorCode) {
			return fmt.Errorf("scores[%d].indicator_code is invalid", scoreIndex)
		}
		if _, exists := seen[score.IndicatorCode]; exists {
			return fmt.Errorf("duplicate score %q", score.IndicatorCode)
		}
		seen[score.IndicatorCode] = struct{}{}
		if score.DefinitionVersion <= 0 {
			return fmt.Errorf("score %q definition_version must be positive", score.IndicatorCode)
		}
		switch score.Method {
		case "weighted_percentile", "year_over_year_growth", "ratio":
		default:
			return fmt.Errorf("score %q has unsupported method %q", score.IndicatorCode, score.Method)
		}
		if strings.TrimSpace(score.Unit) == "" {
			return fmt.Errorf("score %q unit is required", score.IndicatorCode)
		}

		roles := map[string]struct{}{}
		weightTotal := 0.0
		for componentIndex, component := range score.Components {
			if strings.TrimSpace(component.Role) == "" || strings.TrimSpace(component.IndicatorCode) == "" {
				return fmt.Errorf("score %q component %d requires role and indicator_code", score.IndicatorCode, componentIndex)
			}
			if _, exists := roles[component.Role]; exists {
				return fmt.Errorf("score %q has duplicate component role %q", score.IndicatorCode, component.Role)
			}
			roles[component.Role] = struct{}{}
			weight, err := component.Weight.Float64()
			if err != nil || weight <= 0 || weight > 1 {
				return fmt.Errorf("score %q component %q has invalid weight", score.IndicatorCode, component.Role)
			}
			weightTotal += weight
		}
		if score.Method == "weighted_percentile" && math.Abs(weightTotal-1) > 0.000001 {
			return fmt.Errorf("score %q component weights must total 1", score.IndicatorCode)
		}
	}

	required := []string{
		"economic_growth_score",
		"market_purchasing_power_score",
		"tourism_revenue_growth",
		"tourism_revenue_per_capita",
		"tourism_market_score",
		"freight_volume_per_capita",
		"logistics_activity_score",
	}
	for _, code := range required {
		if _, ok := seen[code]; !ok {
			return fmt.Errorf("%s is required", code)
		}
	}
	return nil
}

func (score ScoreConfig) component(role string) (ComponentConfig, error) {
	for _, component := range score.Components {
		if component.Role == role {
			return component, nil
		}
	}
	return ComponentConfig{}, fmt.Errorf("score %q is missing component %q", score.IndicatorCode, role)
}
