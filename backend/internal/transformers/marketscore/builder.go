package marketscore

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type BuildOptions struct {
	BoundarySetCode string
	FromYear        int16
	ToYear          int16
	Apply           bool
}

type BuildReport struct {
	Applied            bool
	DefinitionsSeeded  int
	CompleteValues     int64
	InsufficientValues int64
	LineageInputs      int64
}

func Build(ctx context.Context, pool *pgxpool.Pool, config Config, options BuildOptions) (BuildReport, error) {
	if options.FromYear < 1800 || options.ToYear > 2200 || options.FromYear > options.ToYear {
		return BuildReport{}, fmt.Errorf("invalid year range %d-%d", options.FromYear, options.ToYear)
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return BuildReport{}, fmt.Errorf("begin market score transaction: %w", err)
	}
	defer func() { _ = tx.Rollback(context.Background()) }()

	var boundarySetID int64
	err = tx.QueryRow(ctx, `SELECT id FROM gis.boundary_sets WHERE code = $1`, options.BoundarySetCode).Scan(&boundarySetID)
	if err != nil {
		return BuildReport{}, fmt.Errorf("find boundary set %q: %w", options.BoundarySetCode, err)
	}

	indicatorIDs, err := loadIndicatorIDs(ctx, tx, config)
	if err != nil {
		return BuildReport{}, err
	}

	report := BuildReport{Applied: options.Apply}
	for _, score := range config.Scores {
		definitionID, seedErr := seedDefinition(ctx, tx, score, indicatorIDs[score.IndicatorCode])
		if seedErr != nil {
			return BuildReport{}, seedErr
		}
		report.DefinitionsSeeded++

		if _, err := tx.Exec(ctx, `
			DELETE FROM gold.derived_indicator_values
			WHERE score_definition_id = $1
			  AND boundary_set_id = $2
			  AND period_year BETWEEN $3 AND $4
		`, definitionID, boundarySetID, options.FromYear, options.ToYear); err != nil {
			return BuildReport{}, fmt.Errorf("replace score %q: %w", score.IndicatorCode, err)
		}

		switch score.IndicatorCode {
		case "economic_growth_score":
			if err := buildEconomicGrowth(ctx, tx, score, definitionID, boundarySetID, indicatorIDs, options); err != nil {
				return BuildReport{}, err
			}
		case "market_purchasing_power_score":
			if err := buildPurchasingPower(ctx, tx, score, definitionID, boundarySetID, indicatorIDs, options); err != nil {
				return BuildReport{}, err
			}
		case "tourism_revenue_growth":
			if err := buildTourismRevenueGrowth(ctx, tx, score, definitionID, boundarySetID, indicatorIDs, options); err != nil {
				return BuildReport{}, err
			}
		case "tourism_revenue_per_capita":
			if err := buildTourismRevenuePerCapita(ctx, tx, score, definitionID, boundarySetID, indicatorIDs, options); err != nil {
				return BuildReport{}, err
			}
		case "tourism_market_score":
			if err := buildTourismMarketScore(ctx, tx, score, definitionID, boundarySetID, indicatorIDs, options); err != nil {
				return BuildReport{}, err
			}
		case "freight_volume_per_capita":
			if err := buildFreightVolumePerCapita(ctx, tx, score, definitionID, boundarySetID, indicatorIDs, options); err != nil {
				return BuildReport{}, err
			}
		case "logistics_activity_score":
			if err := buildLogisticsActivityScore(ctx, tx, score, definitionID, boundarySetID, indicatorIDs, options); err != nil {
				return BuildReport{}, err
			}
		default:
			return BuildReport{}, fmt.Errorf("score builder is not implemented for %q", score.IndicatorCode)
		}

		if _, err := tx.Exec(ctx, lineageSQL, definitionID, boundarySetID, options.FromYear, options.ToYear); err != nil {
			return BuildReport{}, fmt.Errorf("write score lineage for %q: %w", score.IndicatorCode, err)
		}
	}

	err = tx.QueryRow(ctx, `
		SELECT
			count(*) FILTER (WHERE computation_status = 'complete'),
			count(*) FILTER (WHERE computation_status = 'insufficient_data')
		FROM gold.derived_indicator_values
		WHERE boundary_set_id = $1
		  AND period_year BETWEEN $2 AND $3
	`, boundarySetID, options.FromYear, options.ToYear).Scan(&report.CompleteValues, &report.InsufficientValues)
	if err != nil {
		return BuildReport{}, fmt.Errorf("count score outputs: %w", err)
	}
	err = tx.QueryRow(ctx, `
		SELECT count(*)
		FROM gold.derived_indicator_value_inputs AS input
		JOIN gold.derived_indicator_values AS value ON value.id = input.derived_value_id
		WHERE value.boundary_set_id = $1
		  AND value.period_year BETWEEN $2 AND $3
	`, boundarySetID, options.FromYear, options.ToYear).Scan(&report.LineageInputs)
	if err != nil {
		return BuildReport{}, fmt.Errorf("count score lineage: %w", err)
	}

	if !options.Apply {
		if err := tx.Rollback(ctx); err != nil {
			return BuildReport{}, fmt.Errorf("rollback market score dry-run: %w", err)
		}
		return report, nil
	}
	if err := tx.Commit(ctx); err != nil {
		return BuildReport{}, fmt.Errorf("commit market scores: %w", err)
	}
	return report, nil
}

func loadIndicatorIDs(ctx context.Context, tx pgx.Tx, config Config) (map[string]int64, error) {
	codesSet := map[string]struct{}{}
	for _, score := range config.Scores {
		codesSet[score.IndicatorCode] = struct{}{}
		for _, component := range score.Components {
			codesSet[component.IndicatorCode] = struct{}{}
			if component.DenominatorIndicatorCode != "" {
				codesSet[component.DenominatorIndicatorCode] = struct{}{}
			}
		}
	}
	codes := make([]string, 0, len(codesSet))
	for code := range codesSet {
		codes = append(codes, code)
	}
	sort.Strings(codes)

	rows, err := tx.Query(ctx, `SELECT code, id FROM catalog.indicators WHERE code = ANY($1) AND is_active`, codes)
	if err != nil {
		return nil, fmt.Errorf("load score indicators: %w", err)
	}
	defer rows.Close()
	ids := make(map[string]int64, len(codes))
	for rows.Next() {
		var code string
		var id int64
		if err := rows.Scan(&code, &id); err != nil {
			return nil, fmt.Errorf("scan score indicator: %w", err)
		}
		ids[code] = id
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate score indicators: %w", err)
	}
	for _, code := range codes {
		if ids[code] == 0 {
			return nil, fmt.Errorf("active catalog indicator %q was not found; run seed-indicators first", code)
		}
	}
	return ids, nil
}

func seedDefinition(ctx context.Context, tx pgx.Tx, score ScoreConfig, indicatorID int64) (int64, error) {
	definitionJSON, err := json.Marshal(score)
	if err != nil {
		return 0, fmt.Errorf("encode score definition %q: %w", score.IndicatorCode, err)
	}
	if _, err := tx.Exec(ctx, `UPDATE catalog.market_score_definitions SET is_active = false, updated_at = now() WHERE indicator_id = $1 AND definition_version <> $2 AND is_active`, indicatorID, score.DefinitionVersion); err != nil {
		return 0, fmt.Errorf("deactivate old score definition %q: %w", score.IndicatorCode, err)
	}
	var definitionID int64
	err = tx.QueryRow(ctx, `
		INSERT INTO catalog.market_score_definitions (indicator_id, definition_version, method, definition, is_active)
		VALUES ($1, $2, $3, $4::jsonb, true)
		ON CONFLICT (indicator_id, definition_version) DO UPDATE SET
			method = EXCLUDED.method,
			definition = EXCLUDED.definition,
			is_active = true,
			updated_at = now()
		RETURNING id
	`, indicatorID, score.DefinitionVersion, score.Method, string(definitionJSON)).Scan(&definitionID)
	if err != nil {
		return 0, fmt.Errorf("seed score definition %q: %w", score.IndicatorCode, err)
	}
	return definitionID, nil
}

func componentWeight(component ComponentConfig) float64 {
	value, _ := component.Weight.Float64()
	return value
}

func buildEconomicGrowth(ctx context.Context, tx pgx.Tx, score ScoreConfig, definitionID, boundarySetID int64, ids map[string]int64, options BuildOptions) error {
	current, err := score.component("current_growth")
	if err != nil {
		return err
	}
	history, err := score.component("three_year_geometric_growth")
	if err != nil {
		return err
	}
	if score.MinimumHistoryYears != 3 || history.WindowYears != 3 {
		return fmt.Errorf("economic_growth_score currently requires a contiguous three-year window")
	}
	_, err = tx.Exec(ctx, economicGrowthSQL,
		definitionID, ids[score.IndicatorCode], boundarySetID,
		ids[current.IndicatorCode], options.FromYear, options.ToYear, score.Unit,
		componentWeight(current), componentWeight(history), score.MinimumHistoryYears,
	)
	if err != nil {
		return fmt.Errorf("build economic growth score: %w", err)
	}
	return nil
}

func buildPurchasingPower(ctx context.Context, tx pgx.Tx, score ScoreConfig, definitionID, boundarySetID int64, ids map[string]int64, options BuildOptions) error {
	grdp, err := score.component("grdp_per_capita")
	if err != nil {
		return err
	}
	retail, err := score.component("retail_per_capita")
	if err != nil {
		return err
	}
	population, err := score.component("population_scale")
	if err != nil {
		return err
	}
	multiplier, err := retail.Multiplier.Float64()
	if err != nil || multiplier <= 0 {
		return fmt.Errorf("retail_per_capita multiplier must be positive")
	}
	_, err = tx.Exec(ctx, purchasingPowerSQL,
		definitionID, ids[score.IndicatorCode], boundarySetID,
		ids[grdp.IndicatorCode], ids[retail.IndicatorCode], ids[retail.DenominatorIndicatorCode],
		options.FromYear, options.ToYear, score.Unit, multiplier,
		componentWeight(grdp), componentWeight(retail), componentWeight(population),
	)
	if err != nil {
		return fmt.Errorf("build market purchasing power score: %w", err)
	}
	return nil
}

func buildTourismRevenueGrowth(ctx context.Context, tx pgx.Tx, score ScoreConfig, definitionID, boundarySetID int64, ids map[string]int64, options BuildOptions) error {
	current, err := score.component("current_revenue")
	if err != nil {
		return err
	}
	previous, err := score.component("previous_revenue")
	if err != nil {
		return err
	}
	if current.IndicatorCode != previous.IndicatorCode {
		return fmt.Errorf("tourism revenue growth requires the same indicator for current and previous revenue")
	}
	_, err = tx.Exec(ctx, tourismRevenueGrowthSQL,
		definitionID, ids[score.IndicatorCode], boundarySetID,
		ids[current.IndicatorCode], options.FromYear, options.ToYear, score.Unit,
	)
	if err != nil {
		return fmt.Errorf("build tourism revenue growth: %w", err)
	}
	return nil
}

func buildTourismRevenuePerCapita(ctx context.Context, tx pgx.Tx, score ScoreConfig, definitionID, boundarySetID int64, ids map[string]int64, options BuildOptions) error {
	revenue, err := score.component("tourism_revenue")
	if err != nil {
		return err
	}
	population, err := score.component("population")
	if err != nil {
		return err
	}
	multiplier, err := revenue.Multiplier.Float64()
	if err != nil || multiplier <= 0 {
		return fmt.Errorf("tourism revenue per capita multiplier must be positive")
	}
	_, err = tx.Exec(ctx, tourismRevenuePerCapitaSQL,
		definitionID, ids[score.IndicatorCode], boundarySetID,
		ids[revenue.IndicatorCode], ids[population.IndicatorCode],
		options.FromYear, options.ToYear, score.Unit, multiplier,
	)
	if err != nil {
		return fmt.Errorf("build tourism revenue per capita: %w", err)
	}
	return nil
}

func buildTourismMarketScore(ctx context.Context, tx pgx.Tx, score ScoreConfig, definitionID, boundarySetID int64, ids map[string]int64, options BuildOptions) error {
	revenue, err := score.component("revenue_scale")
	if err != nil {
		return err
	}
	growth, err := score.component("revenue_growth")
	if err != nil {
		return err
	}
	perCapita, err := score.component("revenue_per_capita")
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, tourismMarketScoreSQL,
		definitionID, ids[score.IndicatorCode], boundarySetID,
		ids[revenue.IndicatorCode], ids[growth.IndicatorCode], ids[perCapita.IndicatorCode],
		options.FromYear, options.ToYear, score.Unit,
		componentWeight(revenue), componentWeight(growth), componentWeight(perCapita),
	)
	if err != nil {
		return fmt.Errorf("build tourism market score: %w", err)
	}
	return nil
}

func buildFreightVolumePerCapita(ctx context.Context, tx pgx.Tx, score ScoreConfig, definitionID, boundarySetID int64, ids map[string]int64, options BuildOptions) error {
	freight, err := score.component("freight_volume")
	if err != nil {
		return err
	}
	population, err := score.component("population")
	if err != nil {
		return err
	}
	multiplier, err := freight.Multiplier.Float64()
	if err != nil || multiplier <= 0 {
		return fmt.Errorf("freight volume per capita multiplier must be positive")
	}
	_, err = tx.Exec(ctx, freightVolumePerCapitaSQL,
		definitionID, ids[score.IndicatorCode], boundarySetID,
		ids[freight.IndicatorCode], ids[population.IndicatorCode],
		options.FromYear, options.ToYear, score.Unit, multiplier,
	)
	if err != nil {
		return fmt.Errorf("build freight volume per capita: %w", err)
	}
	return nil
}

func buildLogisticsActivityScore(ctx context.Context, tx pgx.Tx, score ScoreConfig, definitionID, boundarySetID int64, ids map[string]int64, options BuildOptions) error {
	freight, err := score.component("freight_scale")
	if err != nil {
		return err
	}
	perCapita, err := score.component("freight_per_capita")
	if err != nil {
		return err
	}
	_, err = tx.Exec(ctx, logisticsActivityScoreSQL,
		definitionID, ids[score.IndicatorCode], boundarySetID,
		ids[freight.IndicatorCode], ids[perCapita.IndicatorCode],
		options.FromYear, options.ToYear, score.Unit,
		componentWeight(freight), componentWeight(perCapita),
	)
	if err != nil {
		return fmt.Errorf("build logistics activity score: %w", err)
	}
	return nil
}

const lineageSQL = `
INSERT INTO gold.derived_indicator_value_inputs (
    derived_value_id, input_indicator_id, input_role, source_facts,
    raw_value, normalized_score, weight
)
SELECT
    value.id,
    (component.value ->> 'input_indicator_id')::bigint,
    component.key,
    COALESCE(component.value -> 'source_facts', '[]'::jsonb),
    NULLIF(component.value ->> 'raw_value', '')::numeric,
    NULLIF(component.value ->> 'normalized_score', '')::numeric,
    (component.value ->> 'weight')::numeric
FROM gold.derived_indicator_values AS value
CROSS JOIN LATERAL jsonb_each(value.components) AS component(key, value)
WHERE value.score_definition_id = $1
  AND value.boundary_set_id = $2
  AND value.period_year BETWEEN $3 AND $4
ON CONFLICT (derived_value_id, input_role) DO UPDATE SET
    input_indicator_id = EXCLUDED.input_indicator_id,
    source_facts = EXCLUDED.source_facts,
    raw_value = EXCLUDED.raw_value,
    normalized_score = EXCLUDED.normalized_score,
    weight = EXCLUDED.weight;
`
