package gold

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// TransformDataset đưa một dataset Silver sang Gold.
//
// Hàm không tự suy luận indicator. Nó chỉ dùng các mapping đã được
// seed và kiểm tra trong catalog.dataset_indicators.
func TransformDataset(
	ctx context.Context,
	pool *pgxpool.Pool,
	options TransformDatasetOptions,
) (TransformReport, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return TransformReport{}, fmt.Errorf(
			"begin Gold transform transaction: %w",
			err,
		)
	}

	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	datasetID, err := findDatasetID(ctx, tx, options)
	if err != nil {
		return TransformReport{}, err
	}

	report := TransformReport{
		DatasetID:  datasetID,
		SourceCode: options.SourceCode,
		Database:   options.Database,
		Table:      options.Table,
	}

	if err := validateMappingMetadata(ctx, tx, datasetID); err != nil {
		return TransformReport{}, err
	}

	coverage, err := inspectCoverage(ctx, tx, datasetID)
	if err != nil {
		return TransformReport{}, err
	}

	report.TotalObservations = coverage.Total
	report.MatchedExactlyOne = coverage.MatchedExactlyOne
	report.Unmatched = coverage.Unmatched
	report.MatchedMultiple = coverage.MatchedMultiple

	if report.TotalObservations == 0 {
		return TransformReport{}, fmt.Errorf(
			"dataset %q/%q has no Silver observations",
			options.Database,
			options.Table,
		)
	}

	if report.Unmatched > 0 || report.MatchedMultiple > 0 {
		return TransformReport{}, fmt.Errorf(
			"mapping coverage failed: total=%d exact=%d unmatched=%d multiple=%d",
			report.TotalObservations,
			report.MatchedExactlyOne,
			report.Unmatched,
			report.MatchedMultiple,
		)
	}

	upsertResult, err := upsertGoldValues(
		ctx,
		tx,
		datasetID,
	)
	if err != nil {
		return TransformReport{}, err
	}

	report.UpsertedRows = upsertResult.Total
	report.ResolvedGeography = upsertResult.Resolved
	report.UnresolvedGeography = upsertResult.Unresolved
	report.NotApplicable = upsertResult.NotApplicable

	if report.UpsertedRows != report.TotalObservations {
		return TransformReport{}, fmt.Errorf(
			"Gold row count mismatch: Silver=%d Gold upserted=%d",
			report.TotalObservations,
			report.UpsertedRows,
		)
	}

	if err := tx.Commit(ctx); err != nil {
		return TransformReport{}, fmt.Errorf(
			"commit Gold transformation: %w",
			err,
		)
	}

	return report, nil
}

func findDatasetID(
	ctx context.Context,
	tx pgx.Tx,
	options TransformDatasetOptions,
) (int64, error) {
	const query = `
		SELECT dataset.id
		FROM catalog.datasets AS dataset
		JOIN catalog.sources AS source
			ON source.id = dataset.source_id
		WHERE source.code = $1
		  AND dataset.source_database = $2
		  AND dataset.source_table = $3
		  AND dataset.is_active = true
	`

	var datasetID int64

	err := tx.QueryRow(
		ctx,
		query,
		options.SourceCode,
		options.Database,
		options.Table,
	).Scan(&datasetID)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf(
			"catalog dataset not found: source=%q database=%q table=%q",
			options.SourceCode,
			options.Database,
			options.Table,
		)
	}
	if err != nil {
		return 0, fmt.Errorf("find catalog dataset: %w", err)
	}

	return datasetID, nil
}

func validateMappingMetadata(
	ctx context.Context,
	tx pgx.Tx,
	datasetID int64,
) error {
	const query = `
		SELECT count(*)
		FROM catalog.dataset_indicators AS mapping
		JOIN catalog.indicators AS indicator
			ON indicator.id = mapping.indicator_id
		WHERE mapping.dataset_id = $1
		  AND (
			  mapping.source_unit IS NULL
			  OR char_length(btrim(mapping.source_unit)) = 0
			  OR indicator.default_unit IS NULL
			  OR char_length(btrim(indicator.default_unit)) = 0
			  OR mapping.scale_factor = 0
		  )
	`

	var invalidMappings int64

	if err := tx.QueryRow(
		ctx,
		query,
		datasetID,
	).Scan(&invalidMappings); err != nil {
		return fmt.Errorf("validate mapping metadata: %w", err)
	}

	if invalidMappings > 0 {
		return fmt.Errorf(
			"dataset has %d mappings with invalid unit or scale_factor",
			invalidMappings,
		)
	}

	return nil
}

type coverageResult struct {
	Total             int64
	MatchedExactlyOne int64
	Unmatched         int64
	MatchedMultiple   int64
}

func inspectCoverage(
	ctx context.Context,
	tx pgx.Tx,
	datasetID int64,
) (coverageResult, error) {
	const query = `
		WITH observation_matches AS (
			SELECT
				observation.id,
				count(mapping.id) AS mapping_count
			FROM silver.observations AS observation
			LEFT JOIN catalog.dataset_indicators AS mapping
				ON mapping.dataset_id = observation.dataset_id
			   AND observation.dimensions @> mapping.selector
			WHERE observation.dataset_id = $1
			GROUP BY observation.id
		)
		SELECT
			count(*) AS total,
			count(*) FILTER (
				WHERE mapping_count = 1
			) AS matched_exactly_one,
			count(*) FILTER (
				WHERE mapping_count = 0
			) AS unmatched,
			count(*) FILTER (
				WHERE mapping_count > 1
			) AS matched_multiple
		FROM observation_matches
	`

	var result coverageResult

	err := tx.QueryRow(
		ctx,
		query,
		datasetID,
	).Scan(
		&result.Total,
		&result.MatchedExactlyOne,
		&result.Unmatched,
		&result.MatchedMultiple,
	)
	if err != nil {
		return coverageResult{}, fmt.Errorf(
			"inspect Silver mapping coverage: %w",
			err,
		)
	}

	return result, nil
}

type upsertResult struct {
	Total         int64
	Resolved      int64
	Unresolved    int64
	NotApplicable int64
}

func upsertGoldValues(
	ctx context.Context,
	tx pgx.Tx,
	datasetID int64,
) (upsertResult, error) {
	const query = `
		WITH upserted AS (
			INSERT INTO gold.indicator_values (
				source_observation_id,
				dataset_indicator_id,
				indicator_id,
				admin_area_id,
				period_code,
				period_label,
				period_year,
				source_geo_code,
				source_geo_name,
				geography_status,
				source_value,
				source_unit,
				scale_factor,
				value,
				unit,
				extra_dimensions
			)

		SELECT
			observation.id,
			mapping.id,
			mapping.indicator_id,
			observation.admin_area_id,
			observation.period_code,
			observation.period_label,
			observation.period_year,
			observation.geo_code,
			observation.geo_name,

			CASE
				WHEN observation.admin_area_id IS NOT NULL
					THEN 'resolved'

				WHEN observation.geo_name IS NULL
					THEN 'not_applicable'

				WHEN geography_mapping.resolution_status =
					'not_applicable'
					THEN 'not_applicable'

				ELSE 'unresolved'
			END,

			observation.value,
			mapping.source_unit,
			mapping.scale_factor,
			observation.value * mapping.scale_factor,
			indicator.default_unit,

			observation.dimensions - (
				ARRAY[
					'Năm',
					'Địa phương',
					'Tỉnh, thành phố',
					'Tỉnh/thành phố',
					'Tỉnh/Thành phố',
					'Hạng và địa phương'
				]::text[]
				||
				ARRAY(
					SELECT selector_key
					FROM jsonb_object_keys(
						mapping.selector
					) AS selector_keys(selector_key)
				)
			)

		FROM silver.observations AS observation

		JOIN catalog.datasets AS dataset
		ON dataset.id = observation.dataset_id

		JOIN catalog.dataset_indicators AS mapping
		ON mapping.dataset_id = observation.dataset_id
		AND observation.dimensions @> mapping.selector

		JOIN catalog.indicators AS indicator
		ON indicator.id = mapping.indicator_id

		LEFT JOIN LATERAL (
			SELECT
				candidate.id,
				candidate.admin_area_id,
				candidate.resolution_status,
				candidate.match_method
			FROM catalog.geography_mappings AS candidate
			WHERE candidate.source_id = dataset.source_id
			AND candidate.boundary_set_id =
				dataset.geography_boundary_set_id
			AND (
				candidate.dataset_id = dataset.id
				OR candidate.dataset_id IS NULL
			)
			AND candidate.normalized_geo_name =
				catalog.normalize_geo_name(
					observation.geo_name
				)
			ORDER BY
				(candidate.dataset_id IS NOT NULL) DESC,
				candidate.id
			LIMIT 1
		) AS geography_mapping
		ON observation.geo_name IS NOT NULL

		WHERE observation.dataset_id = $1

			ON CONFLICT (source_observation_id)
			DO UPDATE SET
				dataset_indicator_id =
					EXCLUDED.dataset_indicator_id,
				indicator_id =
					EXCLUDED.indicator_id,
				admin_area_id =
					EXCLUDED.admin_area_id,
				period_code =
					EXCLUDED.period_code,
				period_label =
					EXCLUDED.period_label,
				period_year =
					EXCLUDED.period_year,
				source_geo_code =
					EXCLUDED.source_geo_code,
				source_geo_name =
					EXCLUDED.source_geo_name,
				geography_status =
					EXCLUDED.geography_status,
				source_value =
					EXCLUDED.source_value,
				source_unit =
					EXCLUDED.source_unit,
				scale_factor =
					EXCLUDED.scale_factor,
				value =
					EXCLUDED.value,
				unit =
					EXCLUDED.unit,
				extra_dimensions =
					EXCLUDED.extra_dimensions,
				updated_at = now()

			RETURNING geography_status
		)
		SELECT
			count(*) AS total,
			count(*) FILTER (
				WHERE geography_status = 'resolved'
			) AS resolved,
			count(*) FILTER (
				WHERE geography_status = 'unresolved'
			) AS unresolved,
			count(*) FILTER (
				WHERE geography_status = 'not_applicable'
			) AS not_applicable
		FROM upserted
	`

	var result upsertResult

	err := tx.QueryRow(
		ctx,
		query,
		datasetID,
	).Scan(
		&result.Total,
		&result.Resolved,
		&result.Unresolved,
		&result.NotApplicable,
	)
	if err != nil {
		return upsertResult{}, fmt.Errorf(
			"upsert Gold indicator values: %w",
			err,
		)
	}

	return result, nil
}
