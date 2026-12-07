package pxweb

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type ResolveSilverGeographiesOptions struct {
	Apply bool
}

type GeographyResolutionReport struct {
	Applied  bool
	CanApply bool

	UnclassifiedDatasets int64

	TargetObservations     int64
	ResolvedObservations   int64
	NotApplicable          int64
	UnresolvedObservations int64
	UnmappedObservations   int64
	AmbiguousObservations  int64

	GoldEligibleObservations  int64
	GoldEligibleResolved      int64
	GoldEligibleNotApplicable int64
	GoldEligibleUnresolved    int64
	GoldEligibleUnmapped      int64
	GoldEligibleAmbiguous     int64

	RowsNeedingUpdate int64
	RowsUpdated       int64
}

func ResolveSilverGeographies(
	ctx context.Context,
	pool *pgxpool.Pool,
	sourceCode string,
	boundaryCode string,
	options ResolveSilverGeographiesOptions,
) (GeographyResolutionReport, error) {
	var report GeographyResolutionReport

	sourceCode = strings.TrimSpace(sourceCode)
	boundaryCode = strings.TrimSpace(boundaryCode)

	if sourceCode == "" {
		return report, errors.New("source code is required")
	}

	if boundaryCode == "" {
		return report, errors.New("boundary code is required")
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return report, fmt.Errorf(
			"begin geography resolution transaction: %w",
			err,
		)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	sourceID, boundarySetID, err := resolveSeedScope(
		ctx,
		tx,
		sourceCode,
		boundaryCode,
	)
	if err != nil {
		return report, err
	}

	report.UnclassifiedDatasets, err =
		countUnclassifiedGeographicDatasets(
			ctx,
			tx,
			sourceID,
		)
	if err != nil {
		return report, err
	}

	if err := loadGeographyResolutionCoverage(
		ctx,
		tx,
		sourceID,
		boundarySetID,
		&report,
	); err != nil {
		return report, err
	}

	report.RowsNeedingUpdate, err =
		countSilverRowsNeedingGeographyUpdate(
			ctx,
			tx,
			sourceID,
			boundarySetID,
		)
	if err != nil {
		return report, err
	}

	blockingErr := geographyResolutionBlockingError(report)
	report.CanApply = blockingErr == nil

	// Dry-run vẫn trả report đầy đủ khi có blocker.
	// Không thực hiện UPDATE vì kết quả chắc chắn chưa được phép commit.
	if blockingErr != nil && !options.Apply {
		if err := tx.Rollback(ctx); err != nil {
			return report, fmt.Errorf(
				"rollback blocked geography dry-run: %w",
				err,
			)
		}

		return report, nil
	}

	// Với --apply, blocker trở thành lỗi để command trả exit code khác 0.
	if blockingErr != nil {
		return report, blockingErr
	}

	report.RowsUpdated, err = updateSilverGeographies(
		ctx,
		tx,
		sourceID,
		boundarySetID,
	)
	if err != nil {
		return report, err
	}

	if !options.Apply {
		if err := tx.Rollback(ctx); err != nil {
			return report, fmt.Errorf(
				"rollback geography resolution dry-run: %w",
				err,
			)
		}

		report.Applied = false
		return report, nil
	}

	if err := tx.Commit(ctx); err != nil {
		return report, fmt.Errorf(
			"commit Silver geography resolution: %w",
			err,
		)
	}

	report.Applied = true
	return report, nil
}

func countUnclassifiedGeographicDatasets(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
) (int64, error) {
	const query = `
		SELECT count(*)
		FROM catalog.datasets AS dataset
		WHERE dataset.source_id = $1
		  AND dataset.geography_boundary_set_id IS NULL
		  AND EXISTS (
			  SELECT 1
			  FROM silver.observations AS observation
			  WHERE observation.dataset_id = dataset.id
			    AND observation.geo_name IS NOT NULL
			    AND char_length(btrim(observation.geo_name)) > 0
		  )
	`

	var count int64
	if err := tx.QueryRow(
		ctx,
		query,
		sourceID,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf(
			"count unclassified geographic datasets: %w",
			err,
		)
	}

	return count, nil
}

func loadGeographyResolutionCoverage(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
	boundarySetID int64,
	report *GeographyResolutionReport,
) error {
	const query = `
		SELECT
			count(*),

			count(*) FILTER (
				WHERE selected_mapping.resolution_status = 'resolved'
			),

			count(*) FILTER (
				WHERE selected_mapping.resolution_status =
				      'not_applicable'
			),

			count(*) FILTER (
				WHERE selected_mapping.resolution_status =
				      'unresolved'
			),

			count(*) FILTER (
				WHERE selected_mapping.id IS NULL
			),

			count(*) FILTER (
				WHERE mapping_counts.dataset_mapping_count > 1
				   OR (
					   mapping_counts.dataset_mapping_count = 0
					   AND
					   mapping_counts.global_mapping_count > 1
				   )
			),

			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
			),

			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
				  AND selected_mapping.resolution_status = 'resolved'
			),

			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
				  AND selected_mapping.resolution_status =
				      'not_applicable'
			),

			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
				  AND selected_mapping.resolution_status =
				      'unresolved'
			),

			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
				  AND selected_mapping.id IS NULL
			),

			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
				  AND (
					  mapping_counts.dataset_mapping_count > 1
					  OR (
						  mapping_counts.dataset_mapping_count = 0
						  AND
						  mapping_counts.global_mapping_count > 1
					  )
				  )
			)

		FROM silver.observations AS observation

		JOIN catalog.datasets AS dataset
		  ON dataset.id = observation.dataset_id

		LEFT JOIN LATERAL (
			SELECT
				count(*) FILTER (
					WHERE candidate.dataset_id = dataset.id
				) AS dataset_mapping_count,

				count(*) FILTER (
					WHERE candidate.dataset_id IS NULL
				) AS global_mapping_count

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
		) AS mapping_counts ON true

		LEFT JOIN LATERAL (
			SELECT candidate.*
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
		) AS selected_mapping ON true

		WHERE dataset.source_id = $1
		  AND dataset.geography_boundary_set_id = $2
		  AND observation.geo_name IS NOT NULL
		  AND char_length(btrim(observation.geo_name)) > 0
	`

	err := tx.QueryRow(
		ctx,
		query,
		sourceID,
		boundarySetID,
	).Scan(
		&report.TargetObservations,
		&report.ResolvedObservations,
		&report.NotApplicable,
		&report.UnresolvedObservations,
		&report.UnmappedObservations,
		&report.AmbiguousObservations,
		&report.GoldEligibleObservations,
		&report.GoldEligibleResolved,
		&report.GoldEligibleNotApplicable,
		&report.GoldEligibleUnresolved,
		&report.GoldEligibleUnmapped,
		&report.GoldEligibleAmbiguous,
	)
	if err != nil {
		return fmt.Errorf(
			"load geography resolution coverage: %w",
			err,
		)
	}

	return nil
}

func countSilverRowsNeedingGeographyUpdate(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
	boundarySetID int64,
) (int64, error) {
	const query = `
		WITH desired_geography AS (
			SELECT
				observation.id,

				CASE
					WHEN selected_mapping.resolution_status = 'resolved'
					THEN selected_mapping.admin_area_id
					ELSE NULL
				END AS desired_admin_area_id,

				CASE
					WHEN selected_mapping.resolution_status = 'resolved'
					THEN admin_area.admin_level
					ELSE NULL
				END AS desired_geo_level

			FROM silver.observations AS observation

			JOIN catalog.datasets AS dataset
			  ON dataset.id = observation.dataset_id

			LEFT JOIN LATERAL (
				SELECT candidate.*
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
			) AS selected_mapping ON true

			LEFT JOIN gis.admin_areas AS admin_area
			  ON admin_area.id = selected_mapping.admin_area_id
			 AND admin_area.boundary_set_id =
			     dataset.geography_boundary_set_id

			WHERE dataset.source_id = $1
			  AND dataset.geography_boundary_set_id = $2
			  AND observation.geo_name IS NOT NULL
			  AND char_length(btrim(observation.geo_name)) > 0
		)

		SELECT count(*)
		FROM desired_geography
		JOIN silver.observations AS observation
		  ON observation.id = desired_geography.id
		WHERE observation.admin_area_id IS DISTINCT FROM
		      desired_geography.desired_admin_area_id
		   OR observation.geo_level IS DISTINCT FROM
		      desired_geography.desired_geo_level
	`

	var count int64
	if err := tx.QueryRow(
		ctx,
		query,
		sourceID,
		boundarySetID,
	).Scan(&count); err != nil {
		return 0, fmt.Errorf(
			"count Silver geography updates: %w",
			err,
		)
	}

	return count, nil
}

func updateSilverGeographies(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
	boundarySetID int64,
) (int64, error) {
	const query = `
		WITH desired_geography AS (
			SELECT
				observation.id,

				CASE
					WHEN selected_mapping.resolution_status = 'resolved'
					THEN selected_mapping.admin_area_id
					ELSE NULL
				END AS desired_admin_area_id,

				CASE
					WHEN selected_mapping.resolution_status = 'resolved'
					THEN admin_area.admin_level
					ELSE NULL
				END AS desired_geo_level

			FROM silver.observations AS observation

			JOIN catalog.datasets AS dataset
			  ON dataset.id = observation.dataset_id

			LEFT JOIN LATERAL (
				SELECT candidate.*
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
			) AS selected_mapping ON true

			LEFT JOIN gis.admin_areas AS admin_area
			  ON admin_area.id = selected_mapping.admin_area_id
			 AND admin_area.boundary_set_id =
			     dataset.geography_boundary_set_id

			WHERE dataset.source_id = $1
			  AND dataset.geography_boundary_set_id = $2
			  AND observation.geo_name IS NOT NULL
			  AND char_length(btrim(observation.geo_name)) > 0
		)

		UPDATE silver.observations AS observation
		SET
			admin_area_id =
				desired_geography.desired_admin_area_id,

			geo_level =
				desired_geography.desired_geo_level

		FROM desired_geography

		WHERE observation.id = desired_geography.id
		  AND (
			  observation.admin_area_id IS DISTINCT FROM
			      desired_geography.desired_admin_area_id

			  OR

			  observation.geo_level IS DISTINCT FROM
			      desired_geography.desired_geo_level
		  )
	`

	tag, err := tx.Exec(
		ctx,
		query,
		sourceID,
		boundarySetID,
	)
	if err != nil {
		return 0, fmt.Errorf(
			"update Silver geography columns: %w",
			err,
		)
	}

	return tag.RowsAffected(), nil
}

func geographyResolutionBlockingError(
	report GeographyResolutionReport,
) error {
	var blockers []string

	if report.UnclassifiedDatasets > 0 {
		blockers = append(
			blockers,
			fmt.Sprintf(
				"%d geographic datasets do not have a boundary set",
				report.UnclassifiedDatasets,
			),
		)
	}

	if report.AmbiguousObservations > 0 {
		blockers = append(
			blockers,
			fmt.Sprintf(
				"%d observations have ambiguous mappings",
				report.AmbiguousObservations,
			),
		)
	}

	if report.UnmappedObservations > 0 {
		blockers = append(
			blockers,
			fmt.Sprintf(
				"%d observations do not have a mapping",
				report.UnmappedObservations,
			),
		)
	}

	if len(blockers) == 0 {
		return nil
	}

	return fmt.Errorf(
		"geography resolution is blocked: %s",
		strings.Join(blockers, "; "),
	)
}
