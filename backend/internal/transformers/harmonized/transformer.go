package harmonized

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type BuildOptions struct {
	CrosswalkCode string
	FromYear      int16
	ToYear        int16
	Apply         bool
}

type BuildReport struct {
	Applied bool

	RulesSeeded      int
	SumRules         int
	RatioRules       int
	WeightedRules    int
	UnsupportedRules int

	ReplacedValues   int64
	TotalValues      int64
	CompleteValues   int64
	IncompleteValues int64
	BlockedValues    int64
	LineageInputs    int64
}

type indicatorCatalogEntry struct {
	ID          int64
	Code        string
	DefaultUnit string
}

type resolvedRule struct {
	ID                     int64
	IndicatorID            int64
	IndicatorCode          string
	OutputUnit             string
	Method                 string
	NumeratorIndicatorID   int64
	DenominatorIndicatorID int64
	WeightIndicatorID      int64
	Multiplier             string
	RuleVersion            int
}

type crosswalkScope struct {
	ID               int64
	SourceBoundaryID int64
	TargetBoundaryID int64
}

func Build(
	ctx context.Context,
	pool *pgxpool.Pool,
	config AggregationConfig,
	options BuildOptions,
) (BuildReport, error) {
	var report BuildReport

	if err := config.Validate(); err != nil {
		return report, err
	}
	if strings.TrimSpace(options.CrosswalkCode) == "" {
		return report, errors.New("crosswalk code is required")
	}
	if options.FromYear < 1800 || options.ToYear > 2200 {
		return report, errors.New("year range must be between 1800 and 2200")
	}
	if options.FromYear > options.ToYear {
		return report, errors.New("from year must not be greater than to year")
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return report, fmt.Errorf("begin harmonized Gold transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	scope, err := loadCrosswalkScope(ctx, tx, options.CrosswalkCode)
	if err != nil {
		return report, err
	}

	indicators, err := loadActiveIndicatorCatalog(ctx, tx)
	if err != nil {
		return report, err
	}
	if err := validateRuleCatalogCoverage(config, indicators); err != nil {
		return report, err
	}

	resolvedRules, err := seedAggregationRules(
		ctx,
		tx,
		config,
		indicators,
	)
	if err != nil {
		return report, err
	}
	report.RulesSeeded = len(resolvedRules)

	for _, rule := range resolvedRules {
		switch rule.Method {
		case "sum":
			report.SumRules++
		case "ratio":
			report.RatioRules++
		case "weighted_average":
			report.WeightedRules++
		case "unsupported":
			report.UnsupportedRules++
		}
	}

	report.ReplacedValues, err = deleteBuildScope(
		ctx,
		tx,
		scope.ID,
		options.FromYear,
		options.ToYear,
	)
	if err != nil {
		return report, err
	}

	if err := createLatestFactsTable(
		ctx,
		tx,
		scope.ID,
		options.FromYear,
		options.ToYear,
	); err != nil {
		return report, err
	}

	if err := validateLatestFactUnits(ctx, tx); err != nil {
		return report, err
	}

	for _, rule := range resolvedRules {
		if rule.Method != "sum" {
			continue
		}

		if err := buildSumRule(ctx, tx, scope, rule); err != nil {
			return report, fmt.Errorf(
				"build sum indicator %q: %w",
				rule.IndicatorCode,
				err,
			)
		}
	}

	for _, rule := range resolvedRules {
		if rule.Method != "weighted_average" {
			continue
		}

		if err := buildWeightedAverageRule(ctx, tx, scope, rule); err != nil {
			return report, fmt.Errorf(
				"build weighted-average indicator %q: %w",
				rule.IndicatorCode,
				err,
			)
		}
	}

	for _, rule := range resolvedRules {
		if rule.Method != "ratio" {
			continue
		}

		if err := buildRatioRule(
			ctx,
			tx,
			scope,
			rule,
			options.FromYear,
			options.ToYear,
		); err != nil {
			return report, fmt.Errorf(
				"build ratio indicator %q: %w",
				rule.IndicatorCode,
				err,
			)
		}
	}

	if err := loadBuildCounts(
		ctx,
		tx,
		scope.ID,
		options.FromYear,
		options.ToYear,
		&report,
	); err != nil {
		return report, err
	}

	if !options.Apply {
		if err := tx.Rollback(ctx); err != nil {
			return report, fmt.Errorf(
				"rollback harmonized Gold dry-run: %w",
				err,
			)
		}

		report.Applied = false
		return report, nil
	}

	if err := tx.Commit(ctx); err != nil {
		return report, fmt.Errorf("commit harmonized Gold: %w", err)
	}

	report.Applied = true
	return report, nil
}

func loadCrosswalkScope(
	ctx context.Context,
	tx pgx.Tx,
	crosswalkCode string,
) (crosswalkScope, error) {
	const query = `
		SELECT
			id,
			source_boundary_set_id,
			target_boundary_set_id
		FROM gis.admin_area_crosswalk_sets
		WHERE code = $1
	`

	var scope crosswalkScope
	err := tx.QueryRow(ctx, query, crosswalkCode).Scan(
		&scope.ID,
		&scope.SourceBoundaryID,
		&scope.TargetBoundaryID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return crosswalkScope{}, fmt.Errorf(
			"crosswalk %q does not exist",
			crosswalkCode,
		)
	}
	if err != nil {
		return crosswalkScope{}, fmt.Errorf("load crosswalk scope: %w", err)
	}

	return scope, nil
}

func loadActiveIndicatorCatalog(
	ctx context.Context,
	tx pgx.Tx,
) (map[string]indicatorCatalogEntry, error) {
	const query = `
		SELECT
			id,
			code,
			COALESCE(default_unit, '')::text
		FROM catalog.indicators
		WHERE is_active = true
		ORDER BY code
	`

	rows, err := tx.Query(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("query active indicators: %w", err)
	}
	defer rows.Close()

	indicators := make(map[string]indicatorCatalogEntry)
	for rows.Next() {
		var indicator indicatorCatalogEntry
		if err := rows.Scan(
			&indicator.ID,
			&indicator.Code,
			&indicator.DefaultUnit,
		); err != nil {
			return nil, fmt.Errorf("scan active indicator: %w", err)
		}

		indicators[indicator.Code] = indicator
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate active indicators: %w", err)
	}

	return indicators, nil
}

func validateRuleCatalogCoverage(
	config AggregationConfig,
	indicators map[string]indicatorCatalogEntry,
) error {
	configured := make(map[string]struct{}, len(config.Rules))

	for _, rule := range config.Rules {
		indicator, exists := indicators[rule.IndicatorCode]
		if !exists {
			return fmt.Errorf(
				"aggregation rule references missing or inactive indicator %q",
				rule.IndicatorCode,
			)
		}
		if rule.Method != "unsupported" &&
			strings.TrimSpace(indicator.DefaultUnit) == "" {
			return fmt.Errorf(
				"supported indicator %q has no default unit",
				rule.IndicatorCode,
			)
		}

		configured[rule.IndicatorCode] = struct{}{}
	}

	for code := range indicators {
		if _, exists := configured[code]; !exists {
			return fmt.Errorf(
				"active indicator %q has no aggregation rule",
				code,
			)
		}
	}

	return nil
}

func seedAggregationRules(
	ctx context.Context,
	tx pgx.Tx,
	config AggregationConfig,
	indicators map[string]indicatorCatalogEntry,
) ([]resolvedRule, error) {
	resolved := make([]resolvedRule, 0, len(config.Rules))

	for _, rule := range config.Rules {
		indicator := indicators[rule.IndicatorCode]

		var numeratorID any
		var denominatorID any
		var weightID any
		var resolvedNumeratorID int64
		var resolvedDenominatorID int64
		var resolvedWeightID int64

		if rule.NumeratorIndicatorCode != "" {
			numerator := indicators[rule.NumeratorIndicatorCode]
			resolvedNumeratorID = numerator.ID
			numeratorID = numerator.ID
		}
		if rule.DenominatorIndicatorCode != "" {
			denominator := indicators[rule.DenominatorIndicatorCode]
			resolvedDenominatorID = denominator.ID
			denominatorID = denominator.ID
		}
		if rule.WeightIndicatorCode != "" {
			weight := indicators[rule.WeightIndicatorCode]
			resolvedWeightID = weight.ID
			weightID = weight.ID
		}

		metadata, err := json.Marshal(rule.Metadata)
		if err != nil {
			return nil, fmt.Errorf(
				"encode metadata for indicator %q: %w",
				rule.IndicatorCode,
				err,
			)
		}

		ruleID, err := upsertAggregationRule(
			ctx,
			tx,
			indicator.ID,
			rule.Method,
			numeratorID,
			denominatorID,
			weightID,
			rule.Multiplier.String(),
			config.Version,
			rule.MethodologyURL,
			rule.UnsupportedReason,
			metadata,
		)
		if err != nil {
			return nil, fmt.Errorf(
				"seed aggregation rule for %q: %w",
				rule.IndicatorCode,
				err,
			)
		}

		resolved = append(resolved, resolvedRule{
			ID:                     ruleID,
			IndicatorID:            indicator.ID,
			IndicatorCode:          indicator.Code,
			OutputUnit:             indicator.DefaultUnit,
			Method:                 rule.Method,
			NumeratorIndicatorID:   resolvedNumeratorID,
			DenominatorIndicatorID: resolvedDenominatorID,
			WeightIndicatorID:      resolvedWeightID,
			Multiplier:             rule.Multiplier.String(),
			RuleVersion:            config.Version,
		})
	}

	return resolved, nil
}

func upsertAggregationRule(
	ctx context.Context,
	tx pgx.Tx,
	indicatorID int64,
	method string,
	numeratorID any,
	denominatorID any,
	weightID any,
	multiplier string,
	ruleVersion int,
	methodologyURL string,
	unsupportedReason string,
	metadata []byte,
) (int64, error) {
	const query = `
		INSERT INTO catalog.indicator_aggregation_rules AS existing (
			indicator_id,
			method,
			numerator_indicator_id,
			denominator_indicator_id,
			weight_indicator_id,
			multiplier,
			rule_version,
			methodology_url,
			unsupported_reason,
			metadata,
			is_active
		)
		VALUES (
			$1,
			$2,
			$3,
			$4,
			$5,
			$6::numeric,
			$7,
			NULLIF($8, ''),
			NULLIF($9, ''),
			$10::jsonb,
			true
		)
		ON CONFLICT (indicator_id)
		DO UPDATE SET
			method = EXCLUDED.method,
			numerator_indicator_id = EXCLUDED.numerator_indicator_id,
			denominator_indicator_id = EXCLUDED.denominator_indicator_id,
			weight_indicator_id = EXCLUDED.weight_indicator_id,
			multiplier = EXCLUDED.multiplier,
			rule_version = EXCLUDED.rule_version,
			methodology_url = EXCLUDED.methodology_url,
			unsupported_reason = EXCLUDED.unsupported_reason,
			metadata = EXCLUDED.metadata,
			is_active = true,
			updated_at = now()
		RETURNING id
	`

	var ruleID int64
	if err := tx.QueryRow(
		ctx,
		query,
		indicatorID,
		method,
		numeratorID,
		denominatorID,
		weightID,
		multiplier,
		ruleVersion,
		strings.TrimSpace(methodologyURL),
		strings.TrimSpace(unsupportedReason),
		string(metadata),
	).Scan(&ruleID); err != nil {
		return 0, fmt.Errorf("execute aggregation rule upsert: %w", err)
	}

	return ruleID, nil
}

func deleteBuildScope(
	ctx context.Context,
	tx pgx.Tx,
	crosswalkSetID int64,
	fromYear int16,
	toYear int16,
) (int64, error) {
	commandTag, err := tx.Exec(
		ctx,
		`
			DELETE FROM gold.harmonized_indicator_values
			WHERE crosswalk_set_id = $1
			  AND period_year BETWEEN $2 AND $3
		`,
		crosswalkSetID,
		fromYear,
		toYear,
	)
	if err != nil {
		return 0, fmt.Errorf("delete previous harmonized build scope: %w", err)
	}

	return commandTag.RowsAffected(), nil
}

func createLatestFactsTable(
	ctx context.Context,
	tx pgx.Tx,
	crosswalkSetID int64,
	fromYear int16,
	toYear int16,
) error {
	const query = `
		CREATE TEMP TABLE latest_harmonization_facts
		ON COMMIT DROP
		AS
		WITH ranked_facts AS (
			SELECT
				fact.id AS source_indicator_value_id,
				fact.admin_area_id AS source_admin_area_id,
				fact.indicator_id,
				fact.period_year,
				fact.value,
				fact.unit,
				fact.extra_dimensions,

				ROW_NUMBER() OVER (
					PARTITION BY
						fact.admin_area_id,
						fact.indicator_id,
						fact.period_year,
						fact.extra_dimensions
					ORDER BY
						import_run.completed_at DESC NULLS LAST,
						import_run.id DESC,
						fact.id DESC
				) AS snapshot_rank

			FROM gis.admin_area_crosswalk_entries AS crosswalk_entry

			JOIN gold.indicator_values AS fact
				ON fact.admin_area_id = crosswalk_entry.source_admin_area_id

			JOIN silver.observations AS observation
				ON observation.id = fact.source_observation_id

			JOIN silver.import_runs AS import_run
				ON import_run.id = observation.import_run_id
			   AND import_run.dataset_id = observation.dataset_id

			JOIN catalog.dataset_indicators AS dataset_indicator
				ON dataset_indicator.id = fact.dataset_indicator_id
			   AND dataset_indicator.indicator_id = fact.indicator_id
			   AND dataset_indicator.dataset_id = observation.dataset_id

			JOIN catalog.datasets AS dataset
				ON dataset.id = dataset_indicator.dataset_id

			JOIN catalog.indicators AS indicator
				ON indicator.id = fact.indicator_id

			WHERE crosswalk_entry.crosswalk_set_id = $1
			  AND fact.period_year BETWEEN $2 AND $3
			  AND fact.period_year IS NOT NULL
			  AND fact.value IS NOT NULL
			  AND fact.geography_status = 'resolved'
			  AND import_run.status = 'completed'
			  AND dataset.is_active = true
			  AND indicator.is_active = true
		)
		SELECT
			source_indicator_value_id,
			source_admin_area_id,
			indicator_id,
			period_year,
			value,
			unit,
			extra_dimensions
		FROM ranked_facts
		WHERE snapshot_rank = 1
	`

	if _, err := tx.Exec(
		ctx,
		query,
		crosswalkSetID,
		fromYear,
		toYear,
	); err != nil {
		return fmt.Errorf("create latest harmonization facts: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`
			CREATE INDEX latest_harmonization_facts_lookup_idx
			ON latest_harmonization_facts (
				indicator_id,
				source_admin_area_id,
				period_year
			)
		`,
	); err != nil {
		return fmt.Errorf("index latest harmonization facts: %w", err)
	}

	return nil
}

func validateLatestFactUnits(ctx context.Context, tx pgx.Tx) error {
	const query = `
		SELECT
			indicator.code,
			latest.unit,
			COALESCE(indicator.default_unit, '')::text
		FROM latest_harmonization_facts AS latest
		JOIN catalog.indicators AS indicator
			ON indicator.id = latest.indicator_id
		WHERE indicator.default_unit IS NULL
		   OR latest.unit <> indicator.default_unit
		ORDER BY indicator.code, latest.unit
		LIMIT 1
	`

	var indicatorCode string
	var actualUnit string
	var expectedUnit string
	err := tx.QueryRow(ctx, query).Scan(
		&indicatorCode,
		&actualUnit,
		&expectedUnit,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("validate latest fact units: %w", err)
	}

	return fmt.Errorf(
		"indicator %q has Gold unit %q but catalog default unit is %q",
		indicatorCode,
		actualUnit,
		expectedUnit,
	)
}

func buildSumRule(
	ctx context.Context,
	tx pgx.Tx,
	scope crosswalkScope,
	rule resolvedRule,
) error {
	const insertValues = `
		WITH expected_sources AS (
			SELECT
				target_admin_area_id,
				count(*)::integer AS expected_source_count
			FROM gis.admin_area_crosswalk_entries
			WHERE crosswalk_set_id = $1
			GROUP BY target_admin_area_id
		),
		aggregated AS (
			SELECT
				crosswalk_entry.target_admin_area_id,
				latest.period_year,
				latest.extra_dimensions,
				count(DISTINCT latest.source_admin_area_id)::integer
					AS source_area_count,
				sum(latest.value) AS aggregated_value
			FROM latest_harmonization_facts AS latest
			JOIN gis.admin_area_crosswalk_entries AS crosswalk_entry
				ON crosswalk_entry.crosswalk_set_id = $1
			   AND crosswalk_entry.source_admin_area_id =
					latest.source_admin_area_id
			WHERE latest.indicator_id = $2
			GROUP BY
				crosswalk_entry.target_admin_area_id,
				latest.period_year,
				latest.extra_dimensions
		)
		INSERT INTO gold.harmonized_indicator_values (
			crosswalk_set_id,
			source_boundary_set_id,
			target_boundary_set_id,
			target_admin_area_id,
			indicator_id,
			aggregation_rule_id,
			rule_version,
			period_year,
			value,
			unit,
			extra_dimensions,
			source_area_count,
			expected_source_area_count,
			computation_status,
			data_origin
		)
		SELECT
			$1,
			$3,
			$4,
			aggregated.target_admin_area_id,
			$2,
			$5,
			$6,
			aggregated.period_year,
			CASE
				WHEN aggregated.source_area_count =
					expected_sources.expected_source_count
					THEN aggregated.aggregated_value
				ELSE NULL
			END,
			$7,
			aggregated.extra_dimensions,
			aggregated.source_area_count,
			expected_sources.expected_source_count,
			CASE
				WHEN aggregated.source_area_count =
					expected_sources.expected_source_count
					THEN 'complete'
				ELSE 'incomplete'
			END,
			'harmonized'
		FROM aggregated
		JOIN expected_sources
			ON expected_sources.target_admin_area_id =
				aggregated.target_admin_area_id
	`

	if _, err := tx.Exec(
		ctx,
		insertValues,
		scope.ID,
		rule.IndicatorID,
		scope.SourceBoundaryID,
		scope.TargetBoundaryID,
		rule.ID,
		rule.RuleVersion,
		rule.OutputUnit,
	); err != nil {
		return fmt.Errorf("insert sum values: %w", err)
	}

	const insertLineage = `
		INSERT INTO gold.harmonized_indicator_value_inputs (
			harmonized_value_id,
			source_indicator_value_id,
			input_role
		)
		SELECT
			harmonized.id,
			latest.source_indicator_value_id,
			'value'
		FROM gold.harmonized_indicator_values AS harmonized
		JOIN gis.admin_area_crosswalk_entries AS crosswalk_entry
			ON crosswalk_entry.crosswalk_set_id = harmonized.crosswalk_set_id
		   AND crosswalk_entry.target_admin_area_id =
				harmonized.target_admin_area_id
		JOIN latest_harmonization_facts AS latest
			ON latest.source_admin_area_id =
				crosswalk_entry.source_admin_area_id
		   AND latest.indicator_id = harmonized.indicator_id
		   AND latest.period_year = harmonized.period_year
		   AND latest.extra_dimensions = harmonized.extra_dimensions
		WHERE harmonized.crosswalk_set_id = $1
		  AND harmonized.indicator_id = $2
		ON CONFLICT DO NOTHING
	`

	if _, err := tx.Exec(
		ctx,
		insertLineage,
		scope.ID,
		rule.IndicatorID,
	); err != nil {
		return fmt.Errorf("insert sum lineage: %w", err)
	}

	return nil
}

// buildWeightedAverageRule aggregates a per-capita/average indicator with an
// explicit additive weight. For GRDP per capita the weight is population:
// sum(value_i * population_i) / sum(population_i). It never falls back to an
// arithmetic average when a province or its weight is missing.
func buildWeightedAverageRule(
	ctx context.Context,
	tx pgx.Tx,
	scope crosswalkScope,
	rule resolvedRule,
) error {
	const insertValues = `
		WITH expected_sources AS (
			SELECT
				target_admin_area_id,
				count(*)::integer AS expected_source_count
			FROM gis.admin_area_crosswalk_entries
			WHERE crosswalk_set_id = $1
			GROUP BY target_admin_area_id
		),
		value_facts AS (
			SELECT *
			FROM latest_harmonization_facts
			WHERE indicator_id = $2
		),
		weight_facts AS (
			SELECT *
			FROM latest_harmonization_facts
			WHERE indicator_id = $3
		),
		paired AS (
			SELECT
				COALESCE(value.source_admin_area_id, weight.source_admin_area_id)
					AS source_admin_area_id,
				COALESCE(value.period_year, weight.period_year) AS period_year,
				COALESCE(value.extra_dimensions, weight.extra_dimensions)
					AS extra_dimensions,
				value.value AS source_value,
				weight.value AS source_weight
			FROM value_facts AS value
			FULL JOIN weight_facts AS weight
			  ON weight.source_admin_area_id = value.source_admin_area_id
			 AND weight.period_year = value.period_year
			 AND weight.extra_dimensions = value.extra_dimensions
		),
		aggregated AS (
			SELECT
				crosswalk_entry.target_admin_area_id,
				paired.period_year,
				paired.extra_dimensions,
				count(DISTINCT paired.source_admin_area_id) FILTER (
					WHERE paired.source_value IS NOT NULL
					  AND paired.source_weight IS NOT NULL
				)::integer AS source_area_count,
				sum(paired.source_value * paired.source_weight) FILTER (
					WHERE paired.source_value IS NOT NULL
					  AND paired.source_weight IS NOT NULL
				) AS weighted_sum,
				sum(paired.source_weight) FILTER (
					WHERE paired.source_value IS NOT NULL
					  AND paired.source_weight IS NOT NULL
				) AS total_weight
			FROM paired
			JOIN gis.admin_area_crosswalk_entries AS crosswalk_entry
			  ON crosswalk_entry.crosswalk_set_id = $1
			 AND crosswalk_entry.source_admin_area_id = paired.source_admin_area_id
			GROUP BY
				crosswalk_entry.target_admin_area_id,
				paired.period_year,
				paired.extra_dimensions
		)
		INSERT INTO gold.harmonized_indicator_values (
			crosswalk_set_id,
			source_boundary_set_id,
			target_boundary_set_id,
			target_admin_area_id,
			indicator_id,
			aggregation_rule_id,
			rule_version,
			period_year,
			value,
			unit,
			extra_dimensions,
			source_area_count,
			expected_source_area_count,
			computation_status,
			data_origin
		)
		SELECT
			$1,
			$4,
			$5,
			aggregated.target_admin_area_id,
			$2,
			$6,
			$7,
			aggregated.period_year,
			CASE
				WHEN aggregated.source_area_count = expected.expected_source_count
				 AND aggregated.total_weight > 0
					THEN (aggregated.weighted_sum / aggregated.total_weight)
						* $8::numeric
				ELSE NULL
			END,
			$9,
			aggregated.extra_dimensions,
			aggregated.source_area_count,
			expected.expected_source_count,
			CASE
				WHEN aggregated.source_area_count = expected.expected_source_count
				 AND aggregated.total_weight = 0 THEN 'blocked'
				WHEN aggregated.source_area_count = expected.expected_source_count
				 AND aggregated.total_weight > 0 THEN 'complete'
				ELSE 'incomplete'
			END,
			'harmonized'
		FROM aggregated
		JOIN expected_sources AS expected
		  ON expected.target_admin_area_id = aggregated.target_admin_area_id
	`

	if _, err := tx.Exec(
		ctx,
		insertValues,
		scope.ID,
		rule.IndicatorID,
		rule.WeightIndicatorID,
		scope.SourceBoundaryID,
		scope.TargetBoundaryID,
		rule.ID,
		rule.RuleVersion,
		rule.Multiplier,
		rule.OutputUnit,
	); err != nil {
		return fmt.Errorf("insert weighted-average values: %w", err)
	}

	const insertLineage = `
		WITH source_components AS (
			SELECT
				output.id AS output_value_id,
				value.source_indicator_value_id,
				'value'::text AS input_role
			FROM gold.harmonized_indicator_values AS output
			JOIN gis.admin_area_crosswalk_entries AS crosswalk_entry
			  ON crosswalk_entry.crosswalk_set_id = output.crosswalk_set_id
			 AND crosswalk_entry.target_admin_area_id = output.target_admin_area_id
			JOIN latest_harmonization_facts AS value
			  ON value.source_admin_area_id = crosswalk_entry.source_admin_area_id
			 AND value.indicator_id = $2
			 AND value.period_year = output.period_year
			 AND value.extra_dimensions = output.extra_dimensions
			WHERE output.crosswalk_set_id = $1
			  AND output.indicator_id = $2

			UNION ALL

			SELECT
				output.id AS output_value_id,
				weight.source_indicator_value_id,
				'weight'::text AS input_role
			FROM gold.harmonized_indicator_values AS output
			JOIN gis.admin_area_crosswalk_entries AS crosswalk_entry
			  ON crosswalk_entry.crosswalk_set_id = output.crosswalk_set_id
			 AND crosswalk_entry.target_admin_area_id = output.target_admin_area_id
			JOIN latest_harmonization_facts AS weight
			  ON weight.source_admin_area_id = crosswalk_entry.source_admin_area_id
			 AND weight.indicator_id = $3
			 AND weight.period_year = output.period_year
			 AND weight.extra_dimensions = output.extra_dimensions
			WHERE output.crosswalk_set_id = $1
			  AND output.indicator_id = $2
		)
		INSERT INTO gold.harmonized_indicator_value_inputs (
			harmonized_value_id,
			source_indicator_value_id,
			input_role
		)
		SELECT output_value_id, source_indicator_value_id, input_role
		FROM source_components
		ON CONFLICT DO NOTHING
	`

	if _, err := tx.Exec(
		ctx,
		insertLineage,
		scope.ID,
		rule.IndicatorID,
		rule.WeightIndicatorID,
	); err != nil {
		return fmt.Errorf("insert weighted-average lineage: %w", err)
	}

	return nil
}

func buildRatioRule(
	ctx context.Context,
	tx pgx.Tx,
	scope crosswalkScope,
	rule resolvedRule,
	fromYear int16,
	toYear int16,
) error {
	const insertValues = `
		WITH numerator_values AS (
			SELECT *
			FROM gold.harmonized_indicator_values
			WHERE crosswalk_set_id = $1
			  AND indicator_id = $2
			  AND period_year BETWEEN $11 AND $12
		),
		denominator_values AS (
			SELECT *
			FROM gold.harmonized_indicator_values
			WHERE crosswalk_set_id = $1
			  AND indicator_id = $3
			  AND period_year BETWEEN $11 AND $12
		),
		components AS (
			SELECT
				COALESCE(
					numerator.target_admin_area_id,
					denominator.target_admin_area_id
				) AS target_admin_area_id,
				COALESCE(
					numerator.period_year,
					denominator.period_year
				) AS period_year,
				COALESCE(
					numerator.extra_dimensions,
					denominator.extra_dimensions
				) AS extra_dimensions,
				numerator.value AS numerator_value,
				denominator.value AS denominator_value,
				numerator.computation_status AS numerator_status,
				denominator.computation_status AS denominator_status,
				LEAST(
					COALESCE(numerator.source_area_count, 0),
					COALESCE(denominator.source_area_count, 0)
				)::integer AS source_area_count,
				GREATEST(
					COALESCE(numerator.expected_source_area_count, 0),
					COALESCE(denominator.expected_source_area_count, 0)
				)::integer AS expected_source_area_count
			FROM numerator_values AS numerator
			FULL JOIN denominator_values AS denominator
				ON denominator.target_admin_area_id =
					numerator.target_admin_area_id
			   AND denominator.period_year = numerator.period_year
			   AND denominator.extra_dimensions =
					numerator.extra_dimensions
		)
		INSERT INTO gold.harmonized_indicator_values (
			crosswalk_set_id,
			source_boundary_set_id,
			target_boundary_set_id,
			target_admin_area_id,
			indicator_id,
			aggregation_rule_id,
			rule_version,
			period_year,
			value,
			unit,
			extra_dimensions,
			source_area_count,
			expected_source_area_count,
			computation_status,
			data_origin
		)
		SELECT
			$1,
			$4,
			$5,
			components.target_admin_area_id,
			$6,
			$7,
			$8,
			components.period_year,
			CASE
				WHEN components.numerator_status = 'complete'
				 AND components.denominator_status = 'complete'
				 AND components.denominator_value <> 0
					THEN (
						components.numerator_value
						/ components.denominator_value
					) * $9::numeric
				ELSE NULL
			END,
			$10,
			components.extra_dimensions,
			components.source_area_count,
			components.expected_source_area_count,
			CASE
				WHEN components.numerator_status = 'complete'
				 AND components.denominator_status = 'complete'
				 AND components.denominator_value = 0
					THEN 'blocked'
				WHEN components.numerator_status = 'complete'
				 AND components.denominator_status = 'complete'
					THEN 'complete'
				ELSE 'incomplete'
			END,
			'harmonized'
		FROM components
		WHERE components.expected_source_area_count > 0
	`

	if _, err := tx.Exec(
		ctx,
		insertValues,
		scope.ID,
		rule.NumeratorIndicatorID,
		rule.DenominatorIndicatorID,
		scope.SourceBoundaryID,
		scope.TargetBoundaryID,
		rule.IndicatorID,
		rule.ID,
		rule.RuleVersion,
		rule.Multiplier,
		rule.OutputUnit,
		fromYear,
		toYear,
	); err != nil {
		return fmt.Errorf("insert ratio values: %w", err)
	}

	const insertLineage = `
		WITH component_values AS (
			SELECT
				output.id AS output_value_id,
				input.id AS component_value_id,
				'numerator'::text AS input_role
			FROM gold.harmonized_indicator_values AS output
			JOIN gold.harmonized_indicator_values AS input
				ON input.crosswalk_set_id = output.crosswalk_set_id
			   AND input.target_admin_area_id = output.target_admin_area_id
			   AND input.period_year = output.period_year
			   AND input.extra_dimensions = output.extra_dimensions
			   AND input.indicator_id = $2
			WHERE output.crosswalk_set_id = $1
			  AND output.indicator_id = $4
			  AND output.period_year BETWEEN $5 AND $6

			UNION ALL

			SELECT
				output.id AS output_value_id,
				input.id AS component_value_id,
				'denominator'::text AS input_role
			FROM gold.harmonized_indicator_values AS output
			JOIN gold.harmonized_indicator_values AS input
				ON input.crosswalk_set_id = output.crosswalk_set_id
			   AND input.target_admin_area_id = output.target_admin_area_id
			   AND input.period_year = output.period_year
			   AND input.extra_dimensions = output.extra_dimensions
			   AND input.indicator_id = $3
			WHERE output.crosswalk_set_id = $1
			  AND output.indicator_id = $4
			  AND output.period_year BETWEEN $5 AND $6
		)
		INSERT INTO gold.harmonized_indicator_value_inputs (
			harmonized_value_id,
			source_indicator_value_id,
			input_role
		)
		SELECT
			component.output_value_id,
			source_input.source_indicator_value_id,
			component.input_role
		FROM component_values AS component
		JOIN gold.harmonized_indicator_value_inputs AS source_input
			ON source_input.harmonized_value_id =
				component.component_value_id
		ON CONFLICT DO NOTHING
	`

	if _, err := tx.Exec(
		ctx,
		insertLineage,
		scope.ID,
		rule.NumeratorIndicatorID,
		rule.DenominatorIndicatorID,
		rule.IndicatorID,
		fromYear,
		toYear,
	); err != nil {
		return fmt.Errorf("insert ratio lineage: %w", err)
	}

	return nil
}

func loadBuildCounts(
	ctx context.Context,
	tx pgx.Tx,
	crosswalkSetID int64,
	fromYear int16,
	toYear int16,
	report *BuildReport,
) error {
	const valueCountsQuery = `
		SELECT
			count(*)::bigint,
			count(*) FILTER (
				WHERE computation_status = 'complete'
			)::bigint,
			count(*) FILTER (
				WHERE computation_status = 'incomplete'
			)::bigint,
			count(*) FILTER (
				WHERE computation_status = 'blocked'
			)::bigint
		FROM gold.harmonized_indicator_values
		WHERE crosswalk_set_id = $1
		  AND period_year BETWEEN $2 AND $3
	`

	if err := tx.QueryRow(
		ctx,
		valueCountsQuery,
		crosswalkSetID,
		fromYear,
		toYear,
	).Scan(
		&report.TotalValues,
		&report.CompleteValues,
		&report.IncompleteValues,
		&report.BlockedValues,
	); err != nil {
		return fmt.Errorf("load harmonized value counts: %w", err)
	}

	const lineageCountQuery = `
		SELECT count(*)::bigint
		FROM gold.harmonized_indicator_value_inputs AS source_input
		JOIN gold.harmonized_indicator_values AS harmonized
			ON harmonized.id = source_input.harmonized_value_id
		WHERE harmonized.crosswalk_set_id = $1
		  AND harmonized.period_year BETWEEN $2 AND $3
	`

	if err := tx.QueryRow(
		ctx,
		lineageCountQuery,
		crosswalkSetID,
		fromYear,
		toYear,
	).Scan(&report.LineageInputs); err != nil {
		return fmt.Errorf("load harmonized lineage count: %w", err)
	}

	return nil
}
