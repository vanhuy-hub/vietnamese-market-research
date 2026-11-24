package pxweb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

var indicatorCodePattern = regexp.MustCompile(
	`^[a-z][a-z0-9]*(?:_[a-z0-9]+)*$`,
)

type IndicatorMappingConfig struct {
	Version    int                   `json:"version"`
	Indicators []IndicatorDefinition `json:"indicators"`
	Datasets   []DatasetMapping      `json:"datasets"`
}

type IndicatorDefinition struct {
	Code           string         `json:"code"`
	Name           string         `json:"name"`
	Domain         string         `json:"domain"`
	Description    string         `json:"description"`
	DefaultUnit    string         `json:"default_unit"`
	HigherIsBetter *bool          `json:"higher_is_better"`
	Metadata       map[string]any `json:"metadata"`
}

type DatasetMapping struct {
	SourceCode string                    `json:"source_code"`
	Database   string                    `json:"database"`
	Table      string                    `json:"table"`
	Mappings   []DatasetIndicatorMapping `json:"mappings"`
}

type DatasetIndicatorMapping struct {
	IndicatorCode string         `json:"indicator_code"`
	Selector      map[string]any `json:"selector"`
	SourceUnit    string         `json:"source_unit"`
	ScaleFactor   json.Number    `json:"scale_factor"`
}

type DatasetMappingReport struct {
	SourceCode        string
	Database          string
	Table             string
	TotalObservations int64
	MatchedExactlyOne int64
	Unmatched         int64
	MatchedMultiple   int64
}

type IndicatorSeedReport struct {
	IndicatorsUpserted int
	DatasetsProcessed  int
	MappingsUpserted   int
	TotalObservations  int64
	MatchedExactlyOne  int64
	DatasetReports     []DatasetMappingReport
}

// LoadIndicatorMappingConfig đọc và validate file cấu hình.
//
// Hàm chỉ đọc file, không kết nối hoặc ghi database.
func LoadIndicatorMappingConfig(
	path string,
) (IndicatorMappingConfig, error) {
	file, err := os.Open(path)
	if err != nil {
		return IndicatorMappingConfig{}, fmt.Errorf(
			"open indicator mapping config %q: %w",
			path,
			err,
		)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.UseNumber()

	var config IndicatorMappingConfig

	if err := decoder.Decode(&config); err != nil {
		return IndicatorMappingConfig{}, fmt.Errorf(
			"decode indicator mapping config: %w",
			err,
		)
	}

	var trailing any
	err = decoder.Decode(&trailing)

	if !errors.Is(err, io.EOF) {
		if err == nil {
			return IndicatorMappingConfig{}, errors.New(
				"indicator mapping config contains multiple JSON values",
			)
		}

		return IndicatorMappingConfig{}, fmt.Errorf(
			"read trailing indicator mapping content: %w",
			err,
		)
	}

	if err := validateIndicatorMappingConfig(&config); err != nil {
		return IndicatorMappingConfig{}, err
	}

	return config, nil
}

func validateIndicatorMappingConfig(
	config *IndicatorMappingConfig,
) error {
	if config.Version != 1 {
		return fmt.Errorf(
			"unsupported indicator mapping config version %d",
			config.Version,
		)
	}

	if len(config.Indicators) == 0 {
		return errors.New("indicator definitions are empty")
	}

	if len(config.Datasets) == 0 {
		return errors.New("dataset mappings are empty")
	}

	indicatorCodes := make(map[string]struct{})

	for index := range config.Indicators {
		indicator := &config.Indicators[index]

		indicator.Code = strings.TrimSpace(indicator.Code)
		indicator.Name = strings.TrimSpace(indicator.Name)
		indicator.Domain = strings.TrimSpace(indicator.Domain)
		indicator.Description = strings.TrimSpace(
			indicator.Description,
		)
		indicator.DefaultUnit = strings.TrimSpace(
			indicator.DefaultUnit,
		)

		if !indicatorCodePattern.MatchString(indicator.Code) {
			return fmt.Errorf(
				"indicator code %q must use lower snake_case",
				indicator.Code,
			)
		}

		if indicator.Name == "" {
			return fmt.Errorf(
				"indicator %q has blank name",
				indicator.Code,
			)
		}

		if indicator.Domain == "" {
			return fmt.Errorf(
				"indicator %q has blank domain",
				indicator.Code,
			)
		}

		if indicator.DefaultUnit == "" {
			return fmt.Errorf(
				"indicator %q has blank default_unit",
				indicator.Code,
			)
		}

		if _, duplicated := indicatorCodes[indicator.Code]; duplicated {
			return fmt.Errorf(
				"duplicate indicator code %q",
				indicator.Code,
			)
		}

		indicatorCodes[indicator.Code] = struct{}{}

		if indicator.Metadata == nil {
			indicator.Metadata = map[string]any{}
		}
	}

	datasetKeys := make(map[string]struct{})

	for datasetIndex := range config.Datasets {
		dataset := &config.Datasets[datasetIndex]

		dataset.SourceCode = strings.TrimSpace(dataset.SourceCode)
		dataset.Database = strings.TrimSpace(dataset.Database)
		dataset.Table = strings.TrimSpace(dataset.Table)

		if dataset.SourceCode == "" {
			return fmt.Errorf(
				"dataset at index %d has blank source_code",
				datasetIndex,
			)
		}

		if dataset.Database == "" {
			return fmt.Errorf(
				"dataset at index %d has blank database",
				datasetIndex,
			)
		}

		if dataset.Table == "" {
			return fmt.Errorf(
				"dataset at index %d has blank table",
				datasetIndex,
			)
		}

		datasetKey := strings.Join(
			[]string{
				dataset.SourceCode,
				dataset.Database,
				dataset.Table,
			},
			"\x00",
		)

		if _, duplicated := datasetKeys[datasetKey]; duplicated {
			return fmt.Errorf(
				"duplicate dataset mapping: source=%q database=%q table=%q",
				dataset.SourceCode,
				dataset.Database,
				dataset.Table,
			)
		}

		datasetKeys[datasetKey] = struct{}{}

		if len(dataset.Mappings) == 0 {
			return fmt.Errorf(
				"dataset %q/%q has no indicator mappings",
				dataset.Database,
				dataset.Table,
			)
		}

		mappedIndicators := make(map[string]struct{})

		for mappingIndex := range dataset.Mappings {
			mapping := &dataset.Mappings[mappingIndex]

			mapping.IndicatorCode = strings.TrimSpace(
				mapping.IndicatorCode,
			)
			mapping.SourceUnit = strings.TrimSpace(
				mapping.SourceUnit,
			)

			if _, exists := indicatorCodes[mapping.IndicatorCode]; !exists {
				return fmt.Errorf(
					"dataset %q/%q references undefined indicator %q",
					dataset.Database,
					dataset.Table,
					mapping.IndicatorCode,
				)
			}

			if _, duplicated := mappedIndicators[mapping.IndicatorCode]; duplicated {
				return fmt.Errorf(
					"dataset %q/%q maps indicator %q more than once",
					dataset.Database,
					dataset.Table,
					mapping.IndicatorCode,
				)
			}

			mappedIndicators[mapping.IndicatorCode] = struct{}{}

			if mapping.Selector == nil {
				return fmt.Errorf(
					"dataset %q/%q indicator %q has null selector",
					dataset.Database,
					dataset.Table,
					mapping.IndicatorCode,
				)
			}

			if mapping.SourceUnit == "" {
				return fmt.Errorf(
					"dataset %q/%q indicator %q has blank source_unit",
					dataset.Database,
					dataset.Table,
					mapping.IndicatorCode,
				)
			}

			scaleFactor, err := strconv.ParseFloat(
				mapping.ScaleFactor.String(),
				64,
			)
			if err != nil ||
				math.IsNaN(scaleFactor) ||
				math.IsInf(scaleFactor, 0) {
				return fmt.Errorf(
					"dataset %q/%q indicator %q has invalid scale_factor",
					dataset.Database,
					dataset.Table,
					mapping.IndicatorCode,
				)
			}

			if scaleFactor == 0 {
				return fmt.Errorf(
					"dataset %q/%q indicator %q has zero scale_factor",
					dataset.Database,
					dataset.Table,
					mapping.IndicatorCode,
				)
			}
		}
	}

	return nil
}

// SeedIndicatorMappings ghi indicator và dataset mapping trong
// một transaction.
//
// Nếu bất kỳ dataset nào có observation unmatched hoặc match nhiều
// mapping, toàn bộ transaction rollback.
func SeedIndicatorMappings(
	ctx context.Context,
	pool *pgxpool.Pool,
	config IndicatorMappingConfig,
) (IndicatorSeedReport, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return IndicatorSeedReport{}, fmt.Errorf(
			"begin indicator seed transaction: %w",
			err,
		)
	}

	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	report := IndicatorSeedReport{
		DatasetReports: make(
			[]DatasetMappingReport,
			0,
			len(config.Datasets),
		),
	}

	indicatorIDs := make(map[string]int64, len(config.Indicators))

	for _, indicator := range config.Indicators {
		indicatorID, err := upsertIndicator(
			ctx,
			tx,
			indicator,
		)
		if err != nil {
			return IndicatorSeedReport{}, err
		}

		indicatorIDs[indicator.Code] = indicatorID
		report.IndicatorsUpserted++
	}

	for _, datasetConfig := range config.Datasets {
		datasetID, err := findCatalogDatasetID(
			ctx,
			tx,
			datasetConfig,
		)
		if err != nil {
			return IndicatorSeedReport{}, err
		}

		for _, mapping := range datasetConfig.Mappings {
			indicatorID := indicatorIDs[mapping.IndicatorCode]

			if err := upsertDatasetIndicator(
				ctx,
				tx,
				datasetID,
				indicatorID,
				mapping,
			); err != nil {
				return IndicatorSeedReport{}, err
			}

			report.MappingsUpserted++
		}

		coverage, err := inspectMappingCoverage(
			ctx,
			tx,
			datasetID,
			datasetConfig,
		)
		if err != nil {
			return IndicatorSeedReport{}, err
		}

		report.DatasetsProcessed++
		report.TotalObservations += coverage.TotalObservations
		report.MatchedExactlyOne += coverage.MatchedExactlyOne
		report.DatasetReports = append(
			report.DatasetReports,
			coverage,
		)

		if coverage.TotalObservations == 0 {
			return IndicatorSeedReport{}, fmt.Errorf(
				"dataset %q/%q has no Silver observations",
				datasetConfig.Database,
				datasetConfig.Table,
			)
		}

		if coverage.Unmatched > 0 || coverage.MatchedMultiple > 0 {
			return IndicatorSeedReport{}, fmt.Errorf(
				"dataset %q/%q mapping coverage failed: unmatched=%d multiple=%d",
				datasetConfig.Database,
				datasetConfig.Table,
				coverage.Unmatched,
				coverage.MatchedMultiple,
			)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return IndicatorSeedReport{}, fmt.Errorf(
			"commit indicator mappings: %w",
			err,
		)
	}

	return report, nil
}

func upsertIndicator(
	ctx context.Context,
	tx pgx.Tx,
	indicator IndicatorDefinition,
) (int64, error) {
	const query = `
		INSERT INTO catalog.indicators (
			code,
			name,
			domain,
			description,
			default_unit,
			higher_is_better,
			metadata
		)
		VALUES (
			$1,
			$2,
			$3,
			$4,
			$5,
			$6,
			$7::jsonb
		)
		ON CONFLICT (code)
		DO UPDATE SET
			name = EXCLUDED.name,
			domain = EXCLUDED.domain,
			description = EXCLUDED.description,
			default_unit = EXCLUDED.default_unit,
			higher_is_better = EXCLUDED.higher_is_better,
			metadata = EXCLUDED.metadata,
			is_active = true,
			updated_at = now()
		RETURNING id
	`

	metadataJSON, err := json.Marshal(indicator.Metadata)
	if err != nil {
		return 0, fmt.Errorf(
			"encode indicator %q metadata: %w",
			indicator.Code,
			err,
		)
	}

	var higherIsBetter any
	if indicator.HigherIsBetter != nil {
		higherIsBetter = *indicator.HigherIsBetter
	}

	var description any
	if indicator.Description != "" {
		description = indicator.Description
	}

	var indicatorID int64

	err = tx.QueryRow(
		ctx,
		query,
		indicator.Code,
		indicator.Name,
		indicator.Domain,
		description,
		indicator.DefaultUnit,
		higherIsBetter,
		string(metadataJSON),
	).Scan(&indicatorID)
	if err != nil {
		return 0, fmt.Errorf(
			"upsert indicator %q: %w",
			indicator.Code,
			err,
		)
	}

	return indicatorID, nil
}

func findCatalogDatasetID(
	ctx context.Context,
	tx pgx.Tx,
	dataset DatasetMapping,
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
		dataset.SourceCode,
		dataset.Database,
		dataset.Table,
	).Scan(&datasetID)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf(
			"catalog dataset not found: source=%q database=%q table=%q; import Silver first",
			dataset.SourceCode,
			dataset.Database,
			dataset.Table,
		)
	}
	if err != nil {
		return 0, fmt.Errorf(
			"find catalog dataset %q/%q: %w",
			dataset.Database,
			dataset.Table,
			err,
		)
	}

	return datasetID, nil
}

func upsertDatasetIndicator(
	ctx context.Context,
	tx pgx.Tx,
	datasetID int64,
	indicatorID int64,
	mapping DatasetIndicatorMapping,
) error {
	const query = `
		INSERT INTO catalog.dataset_indicators (
			dataset_id,
			indicator_id,
			selector,
			source_unit,
			scale_factor
		)
		VALUES (
			$1,
			$2,
			$3::jsonb,
			$4,
			$5::numeric
		)
		ON CONFLICT (dataset_id, indicator_id)
		DO UPDATE SET
			selector = EXCLUDED.selector,
			source_unit = EXCLUDED.source_unit,
			scale_factor = EXCLUDED.scale_factor
	`

	selectorJSON, err := json.Marshal(mapping.Selector)
	if err != nil {
		return fmt.Errorf(
			"encode selector for indicator %q: %w",
			mapping.IndicatorCode,
			err,
		)
	}

	_, err = tx.Exec(
		ctx,
		query,
		datasetID,
		indicatorID,
		string(selectorJSON),
		mapping.SourceUnit,
		mapping.ScaleFactor.String(),
	)
	if err != nil {
		return fmt.Errorf(
			"upsert dataset indicator %q: %w",
			mapping.IndicatorCode,
			err,
		)
	}

	return nil
}

func inspectMappingCoverage(
	ctx context.Context,
	tx pgx.Tx,
	datasetID int64,
	dataset DatasetMapping,
) (DatasetMappingReport, error) {
	const query = `
		WITH observation_matches AS (
			SELECT
				observation.id,
				count(mapping.id) AS matched_mappings
			FROM silver.observations AS observation
			LEFT JOIN catalog.dataset_indicators AS mapping
				ON mapping.dataset_id = observation.dataset_id
			   AND observation.dimensions @> mapping.selector
			WHERE observation.dataset_id = $1
			GROUP BY observation.id
		)
		SELECT
			count(*) AS total_observations,
			count(*) FILTER (
				WHERE matched_mappings = 1
			) AS matched_exactly_one,
			count(*) FILTER (
				WHERE matched_mappings = 0
			) AS unmatched,
			count(*) FILTER (
				WHERE matched_mappings > 1
			) AS matched_multiple
		FROM observation_matches
	`

	report := DatasetMappingReport{
		SourceCode: dataset.SourceCode,
		Database:   dataset.Database,
		Table:      dataset.Table,
	}

	err := tx.QueryRow(
		ctx,
		query,
		datasetID,
	).Scan(
		&report.TotalObservations,
		&report.MatchedExactlyOne,
		&report.Unmatched,
		&report.MatchedMultiple,
	)
	if err != nil {
		return DatasetMappingReport{}, fmt.Errorf(
			"inspect mapping coverage for %q/%q: %w",
			dataset.Database,
			dataset.Table,
			err,
		)
	}

	return report, nil
}
