package harmonized

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
)

type AggregationConfig struct {
	Version int               `json:"version"`
	Rules   []AggregationRule `json:"rules"`
}

type AggregationRule struct {
	IndicatorCode            string         `json:"indicator_code"`
	Method                   string         `json:"method"`
	NumeratorIndicatorCode   string         `json:"numerator_indicator_code,omitempty"`
	DenominatorIndicatorCode string         `json:"denominator_indicator_code,omitempty"`
	WeightIndicatorCode      string         `json:"weight_indicator_code,omitempty"`
	Multiplier               json.Number    `json:"multiplier"`
	MethodologyURL           string         `json:"methodology_url,omitempty"`
	UnsupportedReason        string         `json:"unsupported_reason,omitempty"`
	Metadata                 map[string]any `json:"metadata"`
}

func LoadAggregationConfig(path string) (AggregationConfig, error) {
	file, err := os.Open(path)
	if err != nil {
		return AggregationConfig{}, fmt.Errorf(
			"open indicator aggregation config: %w",
			err,
		)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	decoder.UseNumber()

	var config AggregationConfig
	if err := decoder.Decode(&config); err != nil {
		return AggregationConfig{}, fmt.Errorf(
			"decode indicator aggregation config: %w",
			err,
		)
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return AggregationConfig{}, errors.New(
				"indicator aggregation config contains multiple JSON values",
			)
		}

		return AggregationConfig{}, fmt.Errorf(
			"read indicator aggregation config tail: %w",
			err,
		)
	}

	if err := config.Validate(); err != nil {
		return AggregationConfig{}, err
	}

	return config, nil
}

func (config AggregationConfig) Validate() error {
	if config.Version != 1 && config.Version != 2 {
		return fmt.Errorf(
			"unsupported indicator aggregation config version %d",
			config.Version,
		)
	}

	if len(config.Rules) == 0 {
		return errors.New("aggregation rules must not be empty")
	}

	rulesByCode := make(map[string]AggregationRule, len(config.Rules))

	for index, rule := range config.Rules {
		indicatorCode := strings.TrimSpace(rule.IndicatorCode)
		if indicatorCode == "" {
			return fmt.Errorf("rules[%d].indicator_code is required", index)
		}
		if indicatorCode != rule.IndicatorCode {
			return fmt.Errorf(
				"rules[%d].indicator_code must not contain surrounding whitespace",
				index,
			)
		}
		if _, exists := rulesByCode[indicatorCode]; exists {
			return fmt.Errorf(
				"indicator %q has more than one aggregation rule",
				indicatorCode,
			)
		}

		multiplier, err := rule.Multiplier.Float64()
		if err != nil || multiplier <= 0 {
			return fmt.Errorf(
				"indicator %q multiplier must be a positive number",
				indicatorCode,
			)
		}

		if rule.Metadata == nil {
			return fmt.Errorf(
				"indicator %q metadata must be a JSON object",
				indicatorCode,
			)
		}

		if rule.MethodologyURL != "" {
			parsedURL, parseErr := url.ParseRequestURI(
				strings.TrimSpace(rule.MethodologyURL),
			)
			if parseErr != nil ||
				parsedURL.Scheme != "https" ||
				parsedURL.Host == "" {
				return fmt.Errorf(
					"indicator %q methodology_url must be an absolute HTTPS URL",
					indicatorCode,
				)
			}
		}

		switch rule.Method {
		case "sum":
			if rule.NumeratorIndicatorCode != "" ||
				rule.DenominatorIndicatorCode != "" ||
				rule.WeightIndicatorCode != "" ||
				rule.UnsupportedReason != "" {
				return fmt.Errorf(
					"sum indicator %q must not declare dependencies or unsupported_reason",
					indicatorCode,
				)
			}

		case "ratio":
			if strings.TrimSpace(rule.NumeratorIndicatorCode) == "" ||
				strings.TrimSpace(rule.DenominatorIndicatorCode) == "" {
				return fmt.Errorf(
					"ratio indicator %q requires numerator and denominator indicators",
					indicatorCode,
				)
			}
			if rule.NumeratorIndicatorCode == rule.DenominatorIndicatorCode {
				return fmt.Errorf(
					"ratio indicator %q cannot use the same numerator and denominator",
					indicatorCode,
				)
			}
			if rule.UnsupportedReason != "" {
				return fmt.Errorf(
					"ratio indicator %q must not declare unsupported_reason",
					indicatorCode,
				)
			}
			if rule.WeightIndicatorCode != "" {
				return fmt.Errorf(
					"ratio indicator %q must not declare weight_indicator_code",
					indicatorCode,
				)
			}

		case "weighted_average":
			if rule.NumeratorIndicatorCode != "" ||
				rule.DenominatorIndicatorCode != "" {
				return fmt.Errorf(
					"weighted_average indicator %q must not declare numerator or denominator",
					indicatorCode,
				)
			}
			if strings.TrimSpace(rule.WeightIndicatorCode) == "" {
				return fmt.Errorf(
					"weighted_average indicator %q requires weight_indicator_code",
					indicatorCode,
				)
			}
			if rule.WeightIndicatorCode == indicatorCode {
				return fmt.Errorf(
					"weighted_average indicator %q cannot weight itself",
					indicatorCode,
				)
			}
			if rule.UnsupportedReason != "" {
				return fmt.Errorf(
					"weighted_average indicator %q must not declare unsupported_reason",
					indicatorCode,
				)
			}

		case "unsupported":
			if rule.NumeratorIndicatorCode != "" ||
				rule.DenominatorIndicatorCode != "" ||
				rule.WeightIndicatorCode != "" {
				return fmt.Errorf(
					"unsupported indicator %q must not declare dependencies",
					indicatorCode,
				)
			}
			if strings.TrimSpace(rule.UnsupportedReason) == "" {
				return fmt.Errorf(
					"unsupported indicator %q requires unsupported_reason",
					indicatorCode,
				)
			}

		default:
			return fmt.Errorf(
				"indicator %q has unsupported aggregation method %q",
				indicatorCode,
				rule.Method,
			)
		}

		rulesByCode[indicatorCode] = rule
	}

	for _, rule := range config.Rules {
		dependencies := map[string]string{}
		switch rule.Method {
		case "ratio":
			dependencies["numerator"] = rule.NumeratorIndicatorCode
			dependencies["denominator"] = rule.DenominatorIndicatorCode
		case "weighted_average":
			dependencies["weight"] = rule.WeightIndicatorCode
		default:
			continue
		}

		for role, dependencyCode := range dependencies {
			dependency, exists := rulesByCode[dependencyCode]
			if !exists {
				return fmt.Errorf(
					"%s indicator %q %s dependency %q has no aggregation rule",
					rule.Method,
					rule.IndicatorCode,
					role,
					dependencyCode,
				)
			}
			if dependency.Method != "sum" {
				return fmt.Errorf(
					"%s indicator %q %s dependency %q must use method sum",
					rule.Method,
					rule.IndicatorCode,
					role,
					dependencyCode,
				)
			}
		}
	}

	return nil
}
