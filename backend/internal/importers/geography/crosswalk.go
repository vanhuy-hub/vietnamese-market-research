// Package geography loads reviewed relationships between versioned
// administrative boundaries. It resolves stable area codes to database IDs
// inside one transaction and refuses incomplete boundary coverage.
package geography

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

const crosswalkDateLayout = "2006-01-02"

type AdminAreaCrosswalkConfig struct {
	Version            int                         `json:"version"`
	Code               string                      `json:"code"`
	Name               string                      `json:"name"`
	SourceBoundaryCode string                      `json:"source_boundary_code"`
	TargetBoundaryCode string                      `json:"target_boundary_code"`
	EffectiveFrom      string                      `json:"effective_from"`
	LegalBasis         []CrosswalkLegalBasis       `json:"legal_basis"`
	Mappings           []AdminAreaCrosswalkMapping `json:"mappings"`
}

type CrosswalkLegalBasis struct {
	DocumentNumber string `json:"document_number"`
	Title          string `json:"title"`
	URL            string `json:"url"`
}

type AdminAreaCrosswalkMapping struct {
	TargetAdminCode string                     `json:"target_admin_code"`
	TargetAdminName string                     `json:"target_admin_name"`
	RelationType    string                     `json:"relation_type"`
	Notes           string                     `json:"notes,omitempty"`
	Sources         []AdminAreaCrosswalkSource `json:"sources"`
}

type AdminAreaCrosswalkSource struct {
	AdminCode        string      `json:"admin_code"`
	AdminName        string      `json:"admin_name"`
	AllocationWeight json.Number `json:"allocation_weight"`
}

type SeedAdminAreaCrosswalkOptions struct {
	Apply bool
}

type AdminAreaCrosswalkSeedReport struct {
	Applied bool

	CrosswalkSetID int64
	SourceAreas    int
	TargetAreas    int
	Entries        int
	UnchangedAreas int
	MergedAreas    int
}

type adminArea struct {
	ID   int64
	Code string
	Name string
}

func LoadAdminAreaCrosswalkConfig(
	path string,
) (AdminAreaCrosswalkConfig, error) {
	file, err := os.Open(path)
	if err != nil {
		return AdminAreaCrosswalkConfig{}, fmt.Errorf(
			"open admin area crosswalk config: %w",
			err,
		)
	}
	defer file.Close()

	decoder := json.NewDecoder(file)
	decoder.DisallowUnknownFields()
	decoder.UseNumber()

	var config AdminAreaCrosswalkConfig
	if err := decoder.Decode(&config); err != nil {
		return AdminAreaCrosswalkConfig{}, fmt.Errorf(
			"decode admin area crosswalk config: %w",
			err,
		)
	}

	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return AdminAreaCrosswalkConfig{}, errors.New(
				"admin area crosswalk config contains multiple JSON values",
			)
		}

		return AdminAreaCrosswalkConfig{}, fmt.Errorf(
			"read admin area crosswalk config tail: %w",
			err,
		)
	}

	if err := config.Validate(); err != nil {
		return AdminAreaCrosswalkConfig{}, err
	}

	return config, nil
}

func (config AdminAreaCrosswalkConfig) Validate() error {
	if config.Version != 1 {
		return fmt.Errorf(
			"unsupported admin area crosswalk config version %d",
			config.Version,
		)
	}

	required := []struct {
		field string
		value string
	}{
		{field: "code", value: config.Code},
		{field: "name", value: config.Name},
		{
			field: "source_boundary_code",
			value: config.SourceBoundaryCode,
		},
		{
			field: "target_boundary_code",
			value: config.TargetBoundaryCode,
		},
		{field: "effective_from", value: config.EffectiveFrom},
	}

	for _, item := range required {
		if strings.TrimSpace(item.value) == "" {
			return fmt.Errorf("%s is required", item.field)
		}
	}

	if config.SourceBoundaryCode == config.TargetBoundaryCode {
		return errors.New(
			"source_boundary_code and target_boundary_code must differ",
		)
	}

	if _, err := time.Parse(
		crosswalkDateLayout,
		config.EffectiveFrom,
	); err != nil {
		return fmt.Errorf(
			"effective_from must use YYYY-MM-DD: %w",
			err,
		)
	}

	if len(config.LegalBasis) == 0 {
		return errors.New("legal_basis must contain at least one document")
	}

	seenDocuments := make(map[string]struct{}, len(config.LegalBasis))
	for index, document := range config.LegalBasis {
		documentNumber := strings.TrimSpace(document.DocumentNumber)
		if documentNumber == "" {
			return fmt.Errorf(
				"legal_basis[%d].document_number is required",
				index,
			)
		}
		if strings.TrimSpace(document.Title) == "" {
			return fmt.Errorf(
				"legal_basis[%d].title is required",
				index,
			)
		}

		parsedURL, err := url.ParseRequestURI(
			strings.TrimSpace(document.URL),
		)
		if err != nil || parsedURL.Scheme != "https" || parsedURL.Host == "" {
			return fmt.Errorf(
				"legal_basis[%d].url must be an absolute HTTPS URL",
				index,
			)
		}

		if _, exists := seenDocuments[documentNumber]; exists {
			return fmt.Errorf(
				"legal document %q is declared more than once",
				documentNumber,
			)
		}
		seenDocuments[documentNumber] = struct{}{}
	}

	if len(config.Mappings) == 0 {
		return errors.New("mappings must not be empty")
	}

	seenTargets := make(map[string]struct{}, len(config.Mappings))
	seenSources := make(map[string]string)

	for mappingIndex, mapping := range config.Mappings {
		targetCode := strings.TrimSpace(mapping.TargetAdminCode)
		if targetCode == "" {
			return fmt.Errorf(
				"mappings[%d].target_admin_code is required",
				mappingIndex,
			)
		}
		if strings.TrimSpace(mapping.TargetAdminName) == "" {
			return fmt.Errorf(
				"mapping target %q has blank target_admin_name",
				targetCode,
			)
		}
		if _, exists := seenTargets[targetCode]; exists {
			return fmt.Errorf(
				"target admin code %q is declared more than once",
				targetCode,
			)
		}
		seenTargets[targetCode] = struct{}{}

		switch mapping.RelationType {
		case "unchanged":
			if len(mapping.Sources) != 1 {
				return fmt.Errorf(
					"unchanged target %q must have exactly one source",
					targetCode,
				)
			}
		case "whole_merge":
			if len(mapping.Sources) < 2 {
				return fmt.Errorf(
					"whole_merge target %q must have at least two sources",
					targetCode,
				)
			}
		default:
			return fmt.Errorf(
				"target %q has unsupported relation_type %q",
				targetCode,
				mapping.RelationType,
			)
		}

		if mapping.Notes != "" && strings.TrimSpace(mapping.Notes) == "" {
			return fmt.Errorf(
				"target %q has blank notes",
				targetCode,
			)
		}

		for sourceIndex, source := range mapping.Sources {
			sourceCode := strings.TrimSpace(source.AdminCode)
			if sourceCode == "" {
				return fmt.Errorf(
					"target %q source[%d].admin_code is required",
					targetCode,
					sourceIndex,
				)
			}
			if strings.TrimSpace(source.AdminName) == "" {
				return fmt.Errorf(
					"target %q source %q has blank admin_name",
					targetCode,
					sourceCode,
				)
			}
			if previousTarget, exists := seenSources[sourceCode]; exists {
				return fmt.Errorf(
					"source admin code %q maps to both %q and %q",
					sourceCode,
					previousTarget,
					targetCode,
				)
			}
			seenSources[sourceCode] = targetCode

			weight, err := source.AllocationWeight.Float64()
			if err != nil || weight != 1 {
				return fmt.Errorf(
					"target %q source %q allocation_weight must equal 1 for a whole-province crosswalk",
					targetCode,
					sourceCode,
				)
			}
		}

		if mapping.RelationType == "unchanged" &&
			strings.TrimSpace(mapping.Sources[0].AdminCode) != targetCode {
			return fmt.Errorf(
				"unchanged target %q must keep the source admin code",
				targetCode,
			)
		}
	}

	return nil
}

func SeedAdminAreaCrosswalk(
	ctx context.Context,
	pool *pgxpool.Pool,
	config AdminAreaCrosswalkConfig,
	options SeedAdminAreaCrosswalkOptions,
) (AdminAreaCrosswalkSeedReport, error) {
	var report AdminAreaCrosswalkSeedReport

	if err := config.Validate(); err != nil {
		return report, err
	}

	effectiveFrom, err := time.Parse(
		crosswalkDateLayout,
		config.EffectiveFrom,
	)
	if err != nil {
		return report, fmt.Errorf("parse effective_from: %w", err)
	}

	legalBasis, err := json.Marshal(config.LegalBasis)
	if err != nil {
		return report, fmt.Errorf("encode legal_basis: %w", err)
	}

	tx, err := pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return report, fmt.Errorf("begin crosswalk seed transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	sourceBoundaryID, targetBoundaryID, err := resolveBoundaryScope(
		ctx,
		tx,
		config.SourceBoundaryCode,
		config.TargetBoundaryCode,
	)
	if err != nil {
		return report, err
	}

	sourceAreas, err := loadProvinceAreas(ctx, tx, sourceBoundaryID)
	if err != nil {
		return report, fmt.Errorf("load source provinces: %w", err)
	}
	targetAreas, err := loadProvinceAreas(ctx, tx, targetBoundaryID)
	if err != nil {
		return report, fmt.Errorf("load target provinces: %w", err)
	}

	if err := validateDatabaseCoverage(
		config,
		sourceAreas,
		targetAreas,
	); err != nil {
		return report, err
	}

	report.SourceAreas = len(sourceAreas)
	report.TargetAreas = len(targetAreas)
	for _, mapping := range config.Mappings {
		switch mapping.RelationType {
		case "unchanged":
			report.UnchangedAreas++
		case "whole_merge":
			report.MergedAreas++
		}
		report.Entries += len(mapping.Sources)
	}

	metadata, err := json.Marshal(map[string]any{
		"coverage":              "complete_admin_level_1",
		"source_area_count":     report.SourceAreas,
		"target_area_count":     report.TargetAreas,
		"crosswalk_entry_count": report.Entries,
	})
	if err != nil {
		return report, fmt.Errorf("encode crosswalk metadata: %w", err)
	}

	report.CrosswalkSetID, err = upsertCrosswalkSet(
		ctx,
		tx,
		config,
		sourceBoundaryID,
		targetBoundaryID,
		effectiveFrom,
		legalBasis,
		metadata,
	)
	if err != nil {
		return report, err
	}

	for _, mapping := range config.Mappings {
		targetArea := targetAreas[mapping.TargetAdminCode]

		for _, source := range mapping.Sources {
			sourceArea := sourceAreas[source.AdminCode]

			if err := upsertCrosswalkEntry(
				ctx,
				tx,
				report.CrosswalkSetID,
				sourceBoundaryID,
				targetBoundaryID,
				sourceArea.ID,
				targetArea.ID,
				mapping.RelationType,
				source.AllocationWeight.String(),
				mapping.Notes,
			); err != nil {
				return report, fmt.Errorf(
					"upsert source %s (%s) to target %s (%s): %w",
					sourceArea.Code,
					sourceArea.Name,
					targetArea.Code,
					targetArea.Name,
					err,
				)
			}
		}
	}

	if err := verifyPersistedCoverage(
		ctx,
		tx,
		report.CrosswalkSetID,
		report.Entries,
		report.SourceAreas,
		report.TargetAreas,
	); err != nil {
		return report, err
	}

	if !options.Apply {
		if err := tx.Rollback(ctx); err != nil {
			return report, fmt.Errorf("rollback crosswalk dry-run: %w", err)
		}

		report.Applied = false
		return report, nil
	}

	if err := tx.Commit(ctx); err != nil {
		return report, fmt.Errorf("commit admin area crosswalk: %w", err)
	}

	report.Applied = true
	return report, nil
}

func resolveBoundaryScope(
	ctx context.Context,
	tx pgx.Tx,
	sourceCode string,
	targetCode string,
) (int64, int64, error) {
	const query = `
		SELECT source.id, target.id
		FROM gis.boundary_sets AS source
		CROSS JOIN gis.boundary_sets AS target
		WHERE source.code = $1
		  AND target.code = $2
	`

	var sourceID int64
	var targetID int64

	err := tx.QueryRow(ctx, query, sourceCode, targetCode).Scan(
		&sourceID,
		&targetID,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, 0, fmt.Errorf(
			"source boundary %q or target boundary %q does not exist",
			sourceCode,
			targetCode,
		)
	}
	if err != nil {
		return 0, 0, fmt.Errorf("resolve crosswalk boundary scope: %w", err)
	}

	return sourceID, targetID, nil
}

func loadProvinceAreas(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
) (map[string]adminArea, error) {
	const query = `
		SELECT id, code, name
		FROM gis.admin_areas
		WHERE boundary_set_id = $1
		  AND admin_level = 1
		ORDER BY code
	`

	rows, err := tx.Query(ctx, query, boundarySetID)
	if err != nil {
		return nil, fmt.Errorf("query province areas: %w", err)
	}
	defer rows.Close()

	areas := make(map[string]adminArea)
	for rows.Next() {
		var area adminArea
		if err := rows.Scan(&area.ID, &area.Code, &area.Name); err != nil {
			return nil, fmt.Errorf("scan province area: %w", err)
		}
		areas[area.Code] = area
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate province areas: %w", err)
	}

	return areas, nil
}

func validateDatabaseCoverage(
	config AdminAreaCrosswalkConfig,
	sourceAreas map[string]adminArea,
	targetAreas map[string]adminArea,
) error {
	configuredSources := make(map[string]string)
	configuredTargets := make(map[string]string)

	for _, mapping := range config.Mappings {
		configuredTargets[mapping.TargetAdminCode] = mapping.TargetAdminName
		for _, source := range mapping.Sources {
			configuredSources[source.AdminCode] = source.AdminName
		}
	}

	if err := compareAreaCatalog(
		"source",
		configuredSources,
		sourceAreas,
	); err != nil {
		return err
	}

	if err := compareAreaCatalog(
		"target",
		configuredTargets,
		targetAreas,
	); err != nil {
		return err
	}

	return nil
}

func compareAreaCatalog(
	label string,
	configured map[string]string,
	database map[string]adminArea,
) error {
	var problems []string

	for code, configuredName := range configured {
		area, exists := database[code]
		if !exists {
			problems = append(
				problems,
				fmt.Sprintf("config code %s is absent from database", code),
			)
			continue
		}

		if area.Name != configuredName {
			problems = append(
				problems,
				fmt.Sprintf(
					"code %s name mismatch: config=%q database=%q",
					code,
					configuredName,
					area.Name,
				),
			)
		}
	}

	for code, area := range database {
		if _, exists := configured[code]; !exists {
			problems = append(
				problems,
				fmt.Sprintf(
					"database code %s (%s) is absent from config",
					code,
					area.Name,
				),
			)
		}
	}

	if len(problems) == 0 {
		return nil
	}

	sort.Strings(problems)
	return fmt.Errorf(
		"%s boundary coverage is incomplete: %s",
		label,
		strings.Join(problems, "; "),
	)
}

func upsertCrosswalkSet(
	ctx context.Context,
	tx pgx.Tx,
	config AdminAreaCrosswalkConfig,
	sourceBoundaryID int64,
	targetBoundaryID int64,
	effectiveFrom time.Time,
	legalBasis []byte,
	metadata []byte,
) (int64, error) {
	const query = `
		INSERT INTO gis.admin_area_crosswalk_sets AS existing (
			code,
			name,
			source_boundary_set_id,
			target_boundary_set_id,
			effective_from,
			legal_basis,
			config_version,
			metadata
		)
		VALUES (
			$1,
			$2,
			$3,
			$4,
			$5,
			$6::jsonb,
			$7,
			$8::jsonb
		)
		ON CONFLICT (code)
		DO UPDATE SET
			name = EXCLUDED.name,
			legal_basis = EXCLUDED.legal_basis,
			config_version = EXCLUDED.config_version,
			metadata = EXCLUDED.metadata,
			updated_at = now()
		WHERE existing.source_boundary_set_id =
				EXCLUDED.source_boundary_set_id
		  AND existing.target_boundary_set_id =
				EXCLUDED.target_boundary_set_id
		  AND existing.effective_from = EXCLUDED.effective_from
		RETURNING id
	`

	var crosswalkSetID int64
	err := tx.QueryRow(
		ctx,
		query,
		config.Code,
		config.Name,
		sourceBoundaryID,
		targetBoundaryID,
		effectiveFrom,
		string(legalBasis),
		config.Version,
		string(metadata),
	).Scan(&crosswalkSetID)
	if errors.Is(err, pgx.ErrNoRows) {
		return 0, fmt.Errorf(
			"crosswalk code %q already exists with another boundary scope or effective date",
			config.Code,
		)
	}
	if err != nil {
		return 0, fmt.Errorf("upsert crosswalk set: %w", err)
	}

	return crosswalkSetID, nil
}

func upsertCrosswalkEntry(
	ctx context.Context,
	tx pgx.Tx,
	crosswalkSetID int64,
	sourceBoundaryID int64,
	targetBoundaryID int64,
	sourceAreaID int64,
	targetAreaID int64,
	relationType string,
	allocationWeight string,
	notes string,
) error {
	const query = `
		INSERT INTO gis.admin_area_crosswalk_entries AS existing (
			crosswalk_set_id,
			source_boundary_set_id,
			target_boundary_set_id,
			source_admin_area_id,
			target_admin_area_id,
			relation_type,
			allocation_weight,
			notes
		)
		VALUES (
			$1,
			$2,
			$3,
			$4,
			$5,
			$6,
			$7::numeric,
			NULLIF($8, '')
		)
		ON CONFLICT (crosswalk_set_id, source_admin_area_id)
		DO UPDATE SET
			source_boundary_set_id = EXCLUDED.source_boundary_set_id,
			target_boundary_set_id = EXCLUDED.target_boundary_set_id,
			target_admin_area_id = EXCLUDED.target_admin_area_id,
			relation_type = EXCLUDED.relation_type,
			allocation_weight = EXCLUDED.allocation_weight,
			notes = EXCLUDED.notes,
			updated_at = now()
	`

	_, err := tx.Exec(
		ctx,
		query,
		crosswalkSetID,
		sourceBoundaryID,
		targetBoundaryID,
		sourceAreaID,
		targetAreaID,
		relationType,
		allocationWeight,
		strings.TrimSpace(notes),
	)
	if err != nil {
		return fmt.Errorf("execute crosswalk entry upsert: %w", err)
	}

	return nil
}

func verifyPersistedCoverage(
	ctx context.Context,
	tx pgx.Tx,
	crosswalkSetID int64,
	expectedEntries int,
	expectedSources int,
	expectedTargets int,
) error {
	const query = `
		SELECT
			count(*)::integer,
			count(DISTINCT source_admin_area_id)::integer,
			count(DISTINCT target_admin_area_id)::integer
		FROM gis.admin_area_crosswalk_entries
		WHERE crosswalk_set_id = $1
	`

	var entries int
	var sources int
	var targets int
	if err := tx.QueryRow(ctx, query, crosswalkSetID).Scan(
		&entries,
		&sources,
		&targets,
	); err != nil {
		return fmt.Errorf("verify persisted crosswalk coverage: %w", err)
	}

	if entries != expectedEntries ||
		sources != expectedSources ||
		targets != expectedTargets {
		return fmt.Errorf(
			"persisted crosswalk coverage mismatch: entries=%d/%d sources=%d/%d targets=%d/%d",
			entries,
			expectedEntries,
			sources,
			expectedSources,
			targets,
			expectedTargets,
		)
	}

	return nil
}
