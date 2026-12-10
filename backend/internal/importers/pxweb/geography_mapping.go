// Đọc và validate JSON.
// Mở transaction.
// Gắn các dataset có geo_name với boundary set được review trong config.
// Khi config có datasets, chỉ những database/table đó được phân loại;
// nhờ vậy cùng nguồn PXWeb có thể chứa cả địa giới 63 và 34 tỉnh.
// Tự nối những tên tỉnh khớp duy nhất sau normalize.
// Seed alias và classification thủ công.
// Báo cáo độ phủ trên Silver.
// Rollback mặc định; chỉ commit khi truyền --apply.
package pxweb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type GeographyMappingConfig struct {
	Version       int                     `json:"version"`
	SourceCode    string                  `json:"source_code"`
	BoundaryCode  string                  `json:"boundary_code"`
	Datasets      []GeographyDatasetScope `json:"datasets,omitempty"`
	Aliases       []GeographyAliasConfig  `json:"aliases"`
	NotApplicable []GeographyMappingEntry `json:"not_applicable"`
	Unresolved    []GeographyMappingEntry `json:"unresolved"`
}

type GeographyDatasetScope struct {
	Database string `json:"database"`
	Table    string `json:"table"`
}

type GeographyAliasConfig struct {
	SourceName      string `json:"source_name"`
	TargetAdminCode string `json:"target_admin_code"`
	Notes           string `json:"notes"`
}

type GeographyMappingEntry struct {
	SourceName string `json:"source_name"`
	Notes      string `json:"notes"`
}

type SeedGeographyMappingsOptions struct {
	Apply bool
}

type GeographyMappingSeedReport struct {
	Applied bool

	DatasetsUpdated int64

	AutomaticMappingsUpserted int64
	AliasMappingsUpserted     int64
	NotApplicableUpserted     int64
	UnresolvedUpserted        int64

	ResolvedMappings      int64
	NotApplicableMappings int64
	UnresolvedMappings    int64

	SilverGeoObservations int64
	SilverResolved        int64
	SilverNotApplicable   int64
	SilverUnresolved      int64
	SilverUnmapped        int64

	GoldEligibleObservations  int64
	GoldEligibleResolved      int64
	GoldEligibleNotApplicable int64
	GoldEligibleUnresolved    int64
	GoldEligibleUnmapped      int64
}

type configName struct {
	SourceName string
	Category   string
}

func LoadGeographyMappingConfig(
	path string,
) (GeographyMappingConfig, error) {
	file, err := os.Open(path)
	if err != nil {
		return GeographyMappingConfig{}, fmt.Errorf(
			"open geography mapping config: %w",
			err,
		)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()

	var config GeographyMappingConfig
	if err := decoder.Decode(&config); err != nil {
		return GeographyMappingConfig{}, fmt.Errorf(
			"decode geography mapping config: %w",
			err,
		)
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return GeographyMappingConfig{}, errors.New(
				"geography mapping config contains multiple JSON values",
			)
		}

		return GeographyMappingConfig{}, fmt.Errorf(
			"read geography mapping config tail: %w",
			err,
		)
	}

	if err := validateGeographyMappingConfig(config); err != nil {
		return GeographyMappingConfig{}, err
	}

	return config, nil
}

func validateGeographyMappingConfig(
	config GeographyMappingConfig,
) error {
	if config.Version != 1 {
		return fmt.Errorf(
			"unsupported geography mapping config version %d",
			config.Version,
		)
	}

	if strings.TrimSpace(config.SourceCode) == "" {
		return errors.New("source_code is required")
	}

	if strings.TrimSpace(config.BoundaryCode) == "" {
		return errors.New("boundary_code is required")
	}

	datasetKeys := make(map[string]struct{}, len(config.Datasets))
	for index, dataset := range config.Datasets {
		database := strings.TrimSpace(dataset.Database)
		table := strings.TrimSpace(dataset.Table)
		if database == "" || table == "" {
			return fmt.Errorf("datasets[%d] requires database and table", index)
		}
		key := database + "\x00" + table
		if _, exists := datasetKeys[key]; exists {
			return fmt.Errorf("duplicate geography dataset scope %q/%q", database, table)
		}
		datasetKeys[key] = struct{}{}
	}

	seen := make(map[string]string)

	registerName := func(
		sourceName string,
		category string,
	) error {
		trimmed := strings.TrimSpace(sourceName)
		if trimmed == "" {
			return fmt.Errorf(
				"%s contains a blank source_name",
				category,
			)
		}

		// Đây chỉ là validation sơ bộ trong Go.
		// Validation chính xác theo unaccent được thực hiện bằng
		// catalog.normalize_geo_name() trong transaction.
		key := strings.ToLower(trimmed)

		if previousCategory, exists := seen[key]; exists {
			return fmt.Errorf(
				"source geography name %q appears in both %s and %s",
				sourceName,
				previousCategory,
				category,
			)
		}

		seen[key] = category
		return nil
	}

	for _, alias := range config.Aliases {
		if err := registerName(alias.SourceName, "aliases"); err != nil {
			return err
		}

		if strings.TrimSpace(alias.TargetAdminCode) == "" {
			return fmt.Errorf(
				"alias %q has blank target_admin_code",
				alias.SourceName,
			)
		}
	}

	for _, entry := range config.NotApplicable {
		if err := registerName(
			entry.SourceName,
			"not_applicable",
		); err != nil {
			return err
		}
	}

	for _, entry := range config.Unresolved {
		if err := registerName(
			entry.SourceName,
			"unresolved",
		); err != nil {
			return err
		}
	}

	return nil
}

func SeedGeographyMappings(
	ctx context.Context,
	pool *pgxpool.Pool,
	config GeographyMappingConfig,
	options SeedGeographyMappingsOptions,
) (GeographyMappingSeedReport, error) {
	var report GeographyMappingSeedReport

	if err := validateGeographyMappingConfig(config); err != nil {
		return report, err
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return report, fmt.Errorf(
			"begin geography mapping transaction: %w",
			err,
		)
	}
	defer func() {
		_ = tx.Rollback(ctx)
	}()

	sourceID, boundarySetID, err := resolveSeedScope(
		ctx,
		tx,
		config.SourceCode,
		config.BoundaryCode,
	)
	if err != nil {
		return report, err
	}
	datasetDatabases, datasetTables := geographyDatasetScope(config.Datasets)

	if err := validateNormalizedConfigNames(
		ctx,
		tx,
		config,
	); err != nil {
		return report, err
	}

	if err := ensureNoAmbiguousAdminNames(
		ctx,
		tx,
		boundarySetID,
	); err != nil {
		return report, err
	}

	if len(config.Datasets) > 0 {
		if err := ensureDatasetsDoNotUseAnotherBoundary(
			ctx,
			tx,
			sourceID,
			boundarySetID,
			datasetDatabases,
			datasetTables,
		); err != nil {
			return report, err
		}
	}

	report.DatasetsUpdated, err = classifyGeographicDatasets(
		ctx,
		tx,
		sourceID,
		boundarySetID,
		datasetDatabases,
		datasetTables,
	)
	if err != nil {
		return report, err
	}

	report.AutomaticMappingsUpserted, err =
		upsertAutomaticMappings(
			ctx,
			tx,
			sourceID,
			boundarySetID,
		)
	if err != nil {
		return report, err
	}

	for _, alias := range config.Aliases {
		adminAreaID, resolveErr := resolveAdminAreaByCode(
			ctx,
			tx,
			boundarySetID,
			alias.TargetAdminCode,
		)
		if resolveErr != nil {
			return report, fmt.Errorf(
				"resolve alias target for %q: %w",
				alias.SourceName,
				resolveErr,
			)
		}

		affected, upsertErr := upsertReviewedMapping(
			ctx,
			tx,
			sourceID,
			boundarySetID,
			alias.SourceName,
			&adminAreaID,
			"resolved",
			"alias",
			alias.Notes,
		)
		if upsertErr != nil {
			return report, upsertErr
		}

		report.AliasMappingsUpserted += affected
	}

	for _, entry := range config.NotApplicable {
		affected, upsertErr := upsertReviewedMapping(
			ctx,
			tx,
			sourceID,
			boundarySetID,
			entry.SourceName,
			nil,
			"not_applicable",
			"manual",
			entry.Notes,
		)
		if upsertErr != nil {
			return report, upsertErr
		}

		report.NotApplicableUpserted += affected
	}

	for _, entry := range config.Unresolved {
		affected, upsertErr := upsertReviewedMapping(
			ctx,
			tx,
			sourceID,
			boundarySetID,
			entry.SourceName,
			nil,
			"unresolved",
			"manual",
			entry.Notes,
		)
		if upsertErr != nil {
			return report, upsertErr
		}

		report.UnresolvedUpserted += affected
	}

	if err := loadMappingCounts(
		ctx,
		tx,
		sourceID,
		boundarySetID,
		&report,
	); err != nil {
		return report, err
	}

	if err := loadObservationCoverage(
		ctx,
		tx,
		sourceID,
		&report,
	); err != nil {
		return report, err
	}

	if !options.Apply {
		if err := tx.Rollback(ctx); err != nil {
			return report, fmt.Errorf(
				"rollback geography mapping dry-run: %w",
				err,
			)
		}

		report.Applied = false
		return report, nil
	}

	if err := tx.Commit(ctx); err != nil {
		return report, fmt.Errorf(
			"commit geography mappings: %w",
			err,
		)
	}

	report.Applied = true
	return report, nil
}

func resolveSeedScope(
	ctx context.Context,
	tx pgx.Tx,
	sourceCode string,
	boundaryCode string,
) (int64, int64, error) {
	const query = `
		SELECT source.id, boundary.id
		FROM catalog.sources AS source
		CROSS JOIN gis.boundary_sets AS boundary
		WHERE source.code = $1
		  AND boundary.code = $2
	`

	var sourceID int64
	var boundarySetID int64

	err := tx.QueryRow(
		ctx,
		query,
		sourceCode,
		boundaryCode,
	).Scan(
		&sourceID,
		&boundarySetID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, fmt.Errorf(
			"source %q or boundary set %q does not exist",
			sourceCode,
			boundaryCode,
		)
	}
	if err != nil {
		return 0, 0, fmt.Errorf(
			"resolve geography seed scope: %w",
			err,
		)
	}

	return sourceID, boundarySetID, nil
}

func validateNormalizedConfigNames(
	ctx context.Context,
	tx pgx.Tx,
	config GeographyMappingConfig,
) error {
	names := make([]configName, 0,
		len(config.Aliases)+
			len(config.NotApplicable)+
			len(config.Unresolved),
	)

	for _, alias := range config.Aliases {
		names = append(names, configName{
			SourceName: alias.SourceName,
			Category:   "alias",
		})
	}

	for _, entry := range config.NotApplicable {
		names = append(names, configName{
			SourceName: entry.SourceName,
			Category:   "not_applicable",
		})
	}

	for _, entry := range config.Unresolved {
		names = append(names, configName{
			SourceName: entry.SourceName,
			Category:   "unresolved",
		})
	}

	seen := make(map[string]configName)

	for _, name := range names {
		var normalized string

		err := tx.QueryRow(
			ctx,
			`SELECT catalog.normalize_geo_name($1)`,
			name.SourceName,
		).Scan(&normalized)
		if err != nil {
			return fmt.Errorf(
				"normalize config geography %q: %w",
				name.SourceName,
				err,
			)
		}

		if previous, exists := seen[normalized]; exists {
			return fmt.Errorf(
				"normalized geography %q is declared twice: %q (%s) and %q (%s)",
				normalized,
				previous.SourceName,
				previous.Category,
				name.SourceName,
				name.Category,
			)
		}

		seen[normalized] = name
	}

	return nil
}

func ensureNoAmbiguousAdminNames(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
) error {
	const query = `
		WITH ambiguous AS (
			SELECT
				catalog.normalize_geo_name(name) AS normalized_name,
				count(*) AS area_count
			FROM gis.admin_areas
			WHERE boundary_set_id = $1
			  AND admin_level = 1
			GROUP BY catalog.normalize_geo_name(name)
			HAVING count(*) > 1
		)
		SELECT coalesce(
			string_agg(
				normalized_name || ' (' || area_count::text || ')',
				', '
			),
			''
		)
		FROM ambiguous
	`

	var ambiguous string
	if err := tx.QueryRow(
		ctx,
		query,
		boundarySetID,
	).Scan(&ambiguous); err != nil {
		return fmt.Errorf(
			"check ambiguous admin area names: %w",
			err,
		)
	}

	if ambiguous != "" {
		return fmt.Errorf(
			"boundary set contains ambiguous normalized province names: %s",
			ambiguous,
		)
	}

	return nil
}

func ensureDatasetsDoNotUseAnotherBoundary(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
	boundarySetID int64,
	datasetDatabases []string,
	datasetTables []string,
) error {
	const query = `
		SELECT coalesce(
			string_agg(
				dataset.source_database || '/' ||
				dataset.source_table || ' -> ' ||
				boundary.code,
				', '
			),
			''
		)
		FROM catalog.datasets AS dataset
		JOIN gis.boundary_sets AS boundary
		  ON boundary.id = dataset.geography_boundary_set_id
		WHERE dataset.source_id = $1
		  AND dataset.geography_boundary_set_id <> $2
		  AND EXISTS (
			  SELECT 1
			  FROM unnest($3::text[], $4::text[])
			      AS scope(source_database, source_table)
			  WHERE scope.source_database = dataset.source_database
			    AND scope.source_table = dataset.source_table
		  )
		  AND EXISTS (
			  SELECT 1
			  FROM silver.observations AS observation
			  WHERE observation.dataset_id = dataset.id
			    AND observation.geo_name IS NOT NULL
			    AND char_length(btrim(observation.geo_name)) > 0
		  )
	`

	var conflicts string
	if err := tx.QueryRow(
		ctx,
		query,
		sourceID,
		boundarySetID,
		datasetDatabases,
		datasetTables,
	).Scan(&conflicts); err != nil {
		return fmt.Errorf(
			"check dataset boundary conflicts: %w",
			err,
		)
	}

	if conflicts != "" {
		return fmt.Errorf(
			"geographic datasets already use another boundary set: %s",
			conflicts,
		)
	}

	return nil
}

func classifyGeographicDatasets(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
	boundarySetID int64,
	datasetDatabases []string,
	datasetTables []string,
) (int64, error) {
	const query = `
		UPDATE catalog.datasets AS dataset
		SET
			geography_boundary_set_id = $2,
			updated_at = now()
		WHERE dataset.source_id = $1
		  AND dataset.geography_boundary_set_id IS NULL
		  AND (
			  cardinality($3::text[]) = 0
			  OR EXISTS (
				  SELECT 1
				  FROM unnest($3::text[], $4::text[])
				      AS scope(source_database, source_table)
				  WHERE scope.source_database = dataset.source_database
				    AND scope.source_table = dataset.source_table
			  )
		  )
		  AND EXISTS (
			  SELECT 1
			  FROM silver.observations AS observation
			  WHERE observation.dataset_id = dataset.id
			    AND observation.geo_name IS NOT NULL
			    AND char_length(btrim(observation.geo_name)) > 0
		  )
	`

	tag, err := tx.Exec(
		ctx,
		query,
		sourceID,
		boundarySetID,
		datasetDatabases,
		datasetTables,
	)
	if err != nil {
		return 0, fmt.Errorf(
			"classify geographic datasets: %w",
			err,
		)
	}

	return tag.RowsAffected(), nil
}

func geographyDatasetScope(
	datasets []GeographyDatasetScope,
) ([]string, []string) {
	databases := make([]string, 0, len(datasets))
	tables := make([]string, 0, len(datasets))
	for _, dataset := range datasets {
		databases = append(databases, strings.TrimSpace(dataset.Database))
		tables = append(tables, strings.TrimSpace(dataset.Table))
	}
	return databases, tables
}

func upsertAutomaticMappings(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
	boundarySetID int64,
) (int64, error) {
	const query = `
		WITH source_names AS (
			SELECT
				catalog.normalize_geo_name(
					observation.geo_name
				) AS normalized_name,
				min(btrim(observation.geo_name)) AS source_geo_name
			FROM silver.observations AS observation
			JOIN catalog.datasets AS dataset
			  ON dataset.id = observation.dataset_id
			WHERE dataset.source_id = $1
			  AND dataset.geography_boundary_set_id = $2
			  AND observation.geo_name IS NOT NULL
			  AND char_length(btrim(observation.geo_name)) > 0
			GROUP BY catalog.normalize_geo_name(
				observation.geo_name
			)
		),
		unique_admin_areas AS (
			SELECT
				catalog.normalize_geo_name(name) AS normalized_name,
				min(id) AS admin_area_id,
				min(name) AS admin_area_name
			FROM gis.admin_areas
			WHERE boundary_set_id = $2
			  AND admin_level = 1
			GROUP BY catalog.normalize_geo_name(name)
			HAVING count(*) = 1
		)
		INSERT INTO catalog.geography_mappings (
			source_id,
			dataset_id,
			boundary_set_id,
			source_geo_name,
			admin_area_id,
			resolution_status,
			match_method,
			notes
		)
		SELECT
			$1,
			NULL,
			$2,
			source_names.source_geo_name,
			unique_admin_areas.admin_area_id,
			'resolved',
			CASE
				WHEN source_names.source_geo_name =
					 unique_admin_areas.admin_area_name
				THEN 'exact'
				ELSE 'normalized'
			END,
			'Automatically matched to a unique normalized province name.'
		FROM source_names
		JOIN unique_admin_areas
		  ON unique_admin_areas.normalized_name =
			 source_names.normalized_name
		ON CONFLICT (
			source_id,
			boundary_set_id,
			normalized_geo_name
		)
		WHERE dataset_id IS NULL
		DO UPDATE SET
			source_geo_name = EXCLUDED.source_geo_name,
			admin_area_id = EXCLUDED.admin_area_id,
			resolution_status = EXCLUDED.resolution_status,
			match_method = EXCLUDED.match_method,
			notes = EXCLUDED.notes,
			updated_at = now()
		WHERE catalog.geography_mappings.match_method
		      IN ('exact', 'normalized')
	`

	tag, err := tx.Exec(
		ctx,
		query,
		sourceID,
		boundarySetID,
	)
	if err != nil {
		return 0, fmt.Errorf(
			"upsert automatic geography mappings: %w",
			err,
		)
	}

	return tag.RowsAffected(), nil
}

func resolveAdminAreaByCode(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
	adminCode string,
) (int64, error) {
	const query = `
		SELECT id
		FROM gis.admin_areas
		WHERE boundary_set_id = $1
		  AND admin_level = 1
		  AND code = $2
	`

	var adminAreaID int64
	err := tx.QueryRow(
		ctx,
		query,
		boundarySetID,
		adminCode,
	).Scan(&adminAreaID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf(
			"province code %q does not exist in boundary set",
			adminCode,
		)
	}
	if err != nil {
		return 0, fmt.Errorf(
			"find province code %q: %w",
			adminCode,
			err,
		)
	}

	return adminAreaID, nil
}

func upsertReviewedMapping(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
	boundarySetID int64,
	sourceGeoName string,
	adminAreaID *int64,
	resolutionStatus string,
	matchMethod string,
	notes string,
) (int64, error) {
	const query = `
		INSERT INTO catalog.geography_mappings (
			source_id,
			dataset_id,
			boundary_set_id,
			source_geo_name,
			admin_area_id,
			resolution_status,
			match_method,
			notes
		)
		VALUES (
			$1,
			NULL,
			$2,
			$3,
			$4,
			$5,
			$6,
			$7
		)
		ON CONFLICT (
			source_id,
			boundary_set_id,
			normalized_geo_name
		)
		WHERE dataset_id IS NULL
		DO UPDATE SET
			source_geo_name = EXCLUDED.source_geo_name,
			admin_area_id = EXCLUDED.admin_area_id,
			resolution_status = EXCLUDED.resolution_status,
			match_method = EXCLUDED.match_method,
			notes = EXCLUDED.notes,
			updated_at = now()
	`

	var nullableNotes any
	if strings.TrimSpace(notes) != "" {
		nullableNotes = strings.TrimSpace(notes)
	}

	tag, err := tx.Exec(
		ctx,
		query,
		sourceID,
		boundarySetID,
		strings.TrimSpace(sourceGeoName),
		adminAreaID,
		resolutionStatus,
		matchMethod,
		nullableNotes,
	)
	if err != nil {
		return 0, fmt.Errorf(
			"upsert reviewed geography mapping %q: %w",
			sourceGeoName,
			err,
		)
	}

	return tag.RowsAffected(), nil
}

func loadMappingCounts(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
	boundarySetID int64,
	report *GeographyMappingSeedReport,
) error {
	const query = `
		SELECT
			count(*) FILTER (
				WHERE resolution_status = 'resolved'
			),
			count(*) FILTER (
				WHERE resolution_status = 'not_applicable'
			),
			count(*) FILTER (
				WHERE resolution_status = 'unresolved'
			)
		FROM catalog.geography_mappings
		WHERE source_id = $1
		  AND boundary_set_id = $2
	`

	err := tx.QueryRow(
		ctx,
		query,
		sourceID,
		boundarySetID,
	).Scan(
		&report.ResolvedMappings,
		&report.NotApplicableMappings,
		&report.UnresolvedMappings,
	)
	if err != nil {
		return fmt.Errorf(
			"load geography mapping counts: %w",
			err,
		)
	}

	return nil
}

func loadObservationCoverage(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
	report *GeographyMappingSeedReport,
) error {
	const query = `
		SELECT
			count(*),
			count(*) FILTER (
				WHERE mapping.resolution_status = 'resolved'
			),
			count(*) FILTER (
				WHERE mapping.resolution_status = 'not_applicable'
			),
			count(*) FILTER (
				WHERE mapping.resolution_status = 'unresolved'
			),
			count(*) FILTER (
				WHERE mapping.id IS NULL
			),

			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
			),
			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
				  AND mapping.resolution_status = 'resolved'
			),
			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
				  AND mapping.resolution_status = 'not_applicable'
			),
			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
				  AND mapping.resolution_status = 'unresolved'
			),
			count(*) FILTER (
				WHERE observation.indicator_id IS NOT NULL
				  AND mapping.id IS NULL
			)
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
				(candidate.dataset_id IS NOT NULL) DESC
			LIMIT 1
		) AS mapping ON true
		WHERE dataset.source_id = $1
		  AND observation.geo_name IS NOT NULL
		  AND char_length(btrim(observation.geo_name)) > 0
	`

	err := tx.QueryRow(
		ctx,
		query,
		sourceID,
	).Scan(
		&report.SilverGeoObservations,
		&report.SilverResolved,
		&report.SilverNotApplicable,
		&report.SilverUnresolved,
		&report.SilverUnmapped,
		&report.GoldEligibleObservations,
		&report.GoldEligibleResolved,
		&report.GoldEligibleNotApplicable,
		&report.GoldEligibleUnresolved,
		&report.GoldEligibleUnmapped,
	)
	if err != nil {
		return fmt.Errorf(
			"load geography observation coverage: %w",
			err,
		)
	}

	return nil
}
