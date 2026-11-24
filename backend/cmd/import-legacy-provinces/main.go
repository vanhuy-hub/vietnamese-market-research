// Đọc toàn bộ FeatureCollection.
// Xác minh đúng 65 feature nguồn data/geojson_63_provinces.
// Mapping sang 63 mã tỉnh.
// Nhóm geometry theo mã tỉnh.
// Đà Nẵng và Khánh Hòa mỗi tỉnh có 2 geometry.
// PostGIS dùng ST_Collect và ST_UnaryUnion để gộp.
// Upsert theo (boundary_set_id, admin_level, code).
// Không activate bộ cũ nếu không truyền --activate=true.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sort"
	"strings"
	"syscall"
	"time"

	"app/internal/platform/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

const (
	expectedSourceFeatureCount = 65
	expectedProvinceCount      = 63
)

type options struct {
	DataFile      string
	BoundaryCode  string
	BoundaryName  string
	SourceName    string
	SourceURL     string
	License       string
	EffectiveFrom string
	EffectiveTo   string
	DryRun        bool
	Activate      bool
}

type featureCollection struct {
	Type     string          `json:"type"`
	Features []sourceFeature `json:"features"`
}

type sourceFeature struct {
	Type       string           `json:"type"`
	Properties sourceProperties `json:"properties"`
	Geometry   json.RawMessage  `json:"geometry"`
}

type sourceProperties struct {
	Name string `json:"Name"`
	Note string `json:"Note"`
}

type geometryHeader struct {
	Type string `json:"type"`
}

type provinceGroup struct {
	CatalogEntry provinceCatalogEntry
	SourceNames  []string
	Notes        []string
	Geometries   []json.RawMessage
}

type importPlan struct {
	Groups             map[string]*provinceGroup
	SourceFeatureCount int
	ProvinceCount      int
	IslandFeatureCount int
}

type dryRunReport struct {
	DataFile          string `json:"data_file"`
	FileSHA256        string `json:"file_sha256"`
	BoundaryCode      string `json:"boundary_code"`
	SourceFeatures    int    `json:"source_features"`
	UniqueProvinces   int    `json:"unique_provinces"`
	IslandFeatures    int    `json:"island_features"`
	ExpectedProvinces int    `json:"expected_provinces"`
	DatabaseWrites    int    `json:"database_writes"`
	WouldActivate     bool   `json:"would_activate"`
}

func main() {
	opts := parseOptions()

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	if err := run(ctx, opts); err != nil {
		log.Printf("import legacy provinces failed: %v", err)
		os.Exit(1)
	}
}

func parseOptions() options {
	var opts options

	flag.StringVar(
		&opts.DataFile,
		"data-file",
		"./data/geojson_63_provinces/Provinces_included_Paracel_SpratlyIslands.geojson",
		"path to the legacy province GeoJSON FeatureCollection",
	)

	flag.StringVar(
		&opts.BoundaryCode,
		"boundary-code",
		"vn_admin_pre_2025_63",
		"unique code for the boundary dataset",
	)

	flag.StringVar(
		&opts.BoundaryName,
		"boundary-name",
		"Địa giới Việt Nam trước sắp xếp 2025 - 63 tỉnh thành",
		"human-readable boundary dataset name",
	)

	flag.StringVar(
		&opts.SourceName,
		"source-name",
		"adminvsrm/GISData",
		"source dataset name",
	)

	flag.StringVar(
		&opts.SourceURL,
		"source-url",
		"https://github.com/adminvsrm/GISData",
		"source dataset URL",
	)

	flag.StringVar(
		&opts.License,
		"license",
		"",
		"source data license; leave blank when not verified",
	)

	flag.StringVar(
		&opts.EffectiveFrom,
		"effective-from",
		"2008-08-01",
		"boundary effective start date in YYYY-MM-DD",
	)

	flag.StringVar(
		&opts.EffectiveTo,
		"effective-to",
		"2024-12-31",
		"boundary effective end date in YYYY-MM-DD",
	)

	flag.BoolVar(
		&opts.DryRun,
		"dry-run",
		true,
		"validate and report without writing PostgreSQL",
	)

	flag.BoolVar(
		&opts.Activate,
		"activate",
		false,
		"make this the default boundary set after import",
	)

	flag.Parse()

	return opts
}

func run(ctx context.Context, opts options) error {
	if opts.DryRun && opts.Activate {
		return errors.New(
			"--activate=true cannot be used while --dry-run=true",
		)
	}

	dataFile, err := filepath.Abs(opts.DataFile)
	if err != nil {
		return fmt.Errorf("resolve data file: %w", err)
	}

	content, err := os.ReadFile(dataFile)
	if err != nil {
		return fmt.Errorf("read data file %q: %w", dataFile, err)
	}

	fileHash := sha256.Sum256(content)
	fileSHA256 := hex.EncodeToString(fileHash[:])

	plan, err := buildImportPlan(content)
	if err != nil {
		return err
	}

	if opts.DryRun {
		return printDryRunReport(
			opts,
			dataFile,
			fileSHA256,
			plan,
		)
	}

	if err := loadDotEnv(); err != nil {
		return err
	}

	databaseURL := strings.TrimSpace(
		os.Getenv("DATABASE_URL"),
	)
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	effectiveFrom, err := parseOptionalDate(
		opts.EffectiveFrom,
		"effective-from",
	)
	if err != nil {
		return err
	}

	effectiveTo, err := parseOptionalDate(
		opts.EffectiveTo,
		"effective-to",
	)
	if err != nil {
		return err
	}

	if effectiveFrom != nil &&
		effectiveTo != nil &&
		effectiveTo.Before(*effectiveFrom) {
		return errors.New(
			"effective-to cannot be before effective-from",
		)
	}

	pool, err := database.NewPostgrePool(
		ctx,
		databaseURL,
	)
	if err != nil {
		return fmt.Errorf("connect PostgreSQL: %w", err)
	}
	defer pool.Close()

	if err := importPlanToDatabase(
		ctx,
		pool,
		opts,
		dataFile,
		fileSHA256,
		effectiveFrom,
		effectiveTo,
		plan,
	); err != nil {
		return err
	}

	log.Printf(
		"import completed: boundary_code=%s provinces=%d source_features=%d active=%t",
		opts.BoundaryCode,
		plan.ProvinceCount,
		plan.SourceFeatureCount,
		opts.Activate,
	)

	return nil
}

func buildImportPlan(
	content []byte,
) (importPlan, error) {
	var collection featureCollection

	if err := json.Unmarshal(content, &collection); err != nil {
		return importPlan{},
			fmt.Errorf("decode FeatureCollection: %w", err)
	}

	if collection.Type != "FeatureCollection" {
		return importPlan{}, fmt.Errorf(
			"expected FeatureCollection, got %q",
			collection.Type,
		)
	}

	if len(collection.Features) != expectedSourceFeatureCount {
		return importPlan{}, fmt.Errorf(
			"expected %d source features, got %d",
			expectedSourceFeatureCount,
			len(collection.Features),
		)
	}

	if len(legacyProvinceCatalog) != expectedProvinceCount {
		return importPlan{}, fmt.Errorf(
			"province catalog must contain %d entries, got %d",
			expectedProvinceCount,
			len(legacyProvinceCatalog),
		)
	}

	groups := make(
		map[string]*provinceGroup,
		expectedProvinceCount,
	)

	sourceNamesSeen := make(
		map[string]struct{},
		expectedProvinceCount,
	)

	codesSeen := make(map[string]string)

	for index, feature := range collection.Features {
		if feature.Type != "Feature" {
			return importPlan{}, fmt.Errorf(
				"feature %d: expected type Feature, got %q",
				index,
				feature.Type,
			)
		}

		sourceName := strings.TrimSpace(
			feature.Properties.Name,
		)
		if sourceName == "" {
			return importPlan{}, fmt.Errorf(
				"feature %d: properties.Name is required",
				index,
			)
		}

		catalogEntry, exists :=
			legacyProvinceCatalog[sourceName]
		if !exists {
			return importPlan{}, fmt.Errorf(
				"feature %d: source province %q has no catalog mapping",
				index,
				sourceName,
			)
		}

		if previousName, exists :=
			codesSeen[catalogEntry.Code]; exists &&
			previousName != sourceName {
			return importPlan{}, fmt.Errorf(
				"province code %q is mapped by both %q and %q",
				catalogEntry.Code,
				previousName,
				sourceName,
			)
		}
		codesSeen[catalogEntry.Code] = sourceName
		sourceNamesSeen[sourceName] = struct{}{}

		if err := validateGeometry(
			feature.Geometry,
		); err != nil {
			return importPlan{}, fmt.Errorf(
				"feature %d %q: %w",
				index,
				sourceName,
				err,
			)
		}

		group, exists := groups[catalogEntry.Code]
		if !exists {
			group = &provinceGroup{
				CatalogEntry: catalogEntry,
			}
			groups[catalogEntry.Code] = group
		}

		group.SourceNames = append(
			group.SourceNames,
			sourceName,
		)

		note := strings.TrimSpace(
			feature.Properties.Note,
		)
		if note != "" {
			group.Notes = append(group.Notes, note)
		}

		group.Geometries = append(
			group.Geometries,
			feature.Geometry,
		)
	}

	for sourceName := range legacyProvinceCatalog {
		if _, exists := sourceNamesSeen[sourceName]; !exists {
			return importPlan{}, fmt.Errorf(
				"catalog province %q is missing from source GeoJSON",
				sourceName,
			)
		}
	}

	if len(groups) != expectedProvinceCount {
		return importPlan{}, fmt.Errorf(
			"expected %d normalized provinces, got %d",
			expectedProvinceCount,
			len(groups),
		)
	}

	islandFeatureCount := 0

	for code, group := range groups {
		expectedGeometryCount := 1

		if code == "48" || code == "56" {
			expectedGeometryCount = 2
		}

		if len(group.Geometries) != expectedGeometryCount {
			return importPlan{}, fmt.Errorf(
				"province code %s expected %d geometries, got %d",
				code,
				expectedGeometryCount,
				len(group.Geometries),
			)
		}

		if len(group.Geometries) > 1 {
			islandFeatureCount += len(group.Geometries) - 1
		}
	}

	if islandFeatureCount != 2 {
		return importPlan{}, fmt.Errorf(
			"expected 2 separate island features, got %d",
			islandFeatureCount,
		)
	}

	return importPlan{
		Groups:             groups,
		SourceFeatureCount: len(collection.Features),
		ProvinceCount:      len(groups),
		IslandFeatureCount: islandFeatureCount,
	}, nil
}

func validateGeometry(
	geometryJSON json.RawMessage,
) error {
	if !json.Valid(geometryJSON) {
		return errors.New("geometry is not valid JSON")
	}

	var header geometryHeader
	if err := json.Unmarshal(
		geometryJSON,
		&header,
	); err != nil {
		return fmt.Errorf(
			"decode geometry header: %w",
			err,
		)
	}

	switch header.Type {
	case "Polygon", "MultiPolygon":
		return nil
	default:
		return fmt.Errorf(
			"unsupported geometry type %q",
			header.Type,
		)
	}
}

func printDryRunReport(
	opts options,
	dataFile string,
	fileSHA256 string,
	plan importPlan,
) error {
	report := dryRunReport{
		DataFile:          dataFile,
		FileSHA256:        fileSHA256,
		BoundaryCode:      opts.BoundaryCode,
		SourceFeatures:    plan.SourceFeatureCount,
		UniqueProvinces:   plan.ProvinceCount,
		IslandFeatures:    plan.IslandFeatureCount,
		ExpectedProvinces: expectedProvinceCount,
		DatabaseWrites:    0,
		WouldActivate:     opts.Activate,
	}

	encoded, err := json.MarshalIndent(
		report,
		"",
		"  ",
	)
	if err != nil {
		return fmt.Errorf(
			"encode dry-run report: %w",
			err,
		)
	}

	fmt.Println(string(encoded))
	return nil
}

func importPlanToDatabase(
	ctx context.Context,
	pool *pgxpool.Pool,
	opts options,
	dataFile string,
	fileSHA256 string,
	effectiveFrom *time.Time,
	effectiveTo *time.Time,
	plan importPlan,
) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf(
			"begin import transaction: %w",
			err,
		)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	boundarySetID, err := upsertBoundarySet(
		ctx,
		tx,
		opts,
		dataFile,
		fileSHA256,
		effectiveFrom,
		effectiveTo,
		plan,
	)
	if err != nil {
		return err
	}

	codes := make([]string, 0, len(plan.Groups))
	for code := range plan.Groups {
		codes = append(codes, code)
	}
	sort.Strings(codes)

	for index, code := range codes {
		if err := ctx.Err(); err != nil {
			return err
		}

		group := plan.Groups[code]

		if err := upsertProvince(
			ctx,
			tx,
			boundarySetID,
			group,
		); err != nil {
			return fmt.Errorf(
				"upsert province %s %q: %w",
				code,
				group.CatalogEntry.Name,
				err,
			)
		}

		log.Printf(
			"[%d/%d] imported %s - %s with %d source geometries",
			index+1,
			len(codes),
			code,
			group.CatalogEntry.Name,
			len(group.Geometries),
		)
	}

	if err := deleteStaleProvinces(
		ctx,
		tx,
		boundarySetID,
		codes,
	); err != nil {
		return err
	}

	if err := verifyImportedProvinceCount(
		ctx,
		tx,
		boundarySetID,
	); err != nil {
		return err
	}

	if opts.Activate {
		if err := activateBoundarySet(
			ctx,
			tx,
			boundarySetID,
		); err != nil {
			return err
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf(
			"commit import transaction: %w",
			err,
		)
	}

	return nil
}

func upsertBoundarySet(
	ctx context.Context,
	tx pgx.Tx,
	opts options,
	dataFile string,
	fileSHA256 string,
	effectiveFrom *time.Time,
	effectiveTo *time.Time,
	plan importPlan,
) (int64, error) {
	metadata := map[string]any{
		"format":                "GeoJSON",
		"importPath":            dataFile,
		"fileSHA256":            fileSHA256,
		"sourceFeatureCount":    plan.SourceFeatureCount,
		"normalizedAreaCount":   plan.ProvinceCount,
		"islandFeatureCount":    plan.IslandFeatureCount,
		"availableAdminLevels":  []string{"province"},
		"administrativeVersion": "pre_2025",
	}

	metadataJSON, err := json.Marshal(metadata)
	if err != nil {
		return 0, fmt.Errorf(
			"encode boundary metadata: %w",
			err,
		)
	}

	const query = `
		INSERT INTO gis.boundary_sets (
			code,
			name,
			source_name,
			source_url,
			license,
			effective_from,
			effective_to,
			srid,
			is_active,
			metadata
		)
		VALUES (
			$1,
			$2,
			$3,
			NULLIF($4, ''),
			NULLIF($5, ''),
			$6,
			$7,
			4326,
			false,
			$8::jsonb
		)
		ON CONFLICT (code)
		DO UPDATE SET
			name = EXCLUDED.name,
			source_name = EXCLUDED.source_name,
			source_url = EXCLUDED.source_url,
			license = EXCLUDED.license,
			effective_from = EXCLUDED.effective_from,
			effective_to = EXCLUDED.effective_to,
			srid = EXCLUDED.srid,
			metadata = EXCLUDED.metadata
		RETURNING id
	`

	var boundarySetID int64

	if err := tx.QueryRow(
		ctx,
		query,
		opts.BoundaryCode,
		opts.BoundaryName,
		opts.SourceName,
		opts.SourceURL,
		opts.License,
		effectiveFrom,
		effectiveTo,
		string(metadataJSON),
	).Scan(&boundarySetID); err != nil {
		return 0, fmt.Errorf(
			"upsert boundary set: %w",
			err,
		)
	}

	return boundarySetID, nil
}

func upsertProvince(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
	group *provinceGroup,
) error {
	properties := map[string]any{
		"fullName":           group.CatalogEntry.FullName,
		"sourceNames":        group.SourceNames,
		"notes":              group.Notes,
		"sourceFeatureCount": len(group.Geometries),
	}

	propertiesJSON, err := json.Marshal(properties)
	if err != nil {
		return fmt.Errorf(
			"encode source properties: %w",
			err,
		)
	}

	geometriesJSON, err := json.Marshal(group.Geometries)
	if err != nil {
		return fmt.Errorf(
			"encode source geometries: %w",
			err,
		)
	}

	const query = `
		WITH source_geometries AS (
			SELECT
				ST_Force2D(
					ST_SetSRID(
						ST_GeomFromGeoJSON(
							item.geometry_json::text
						),
						4326
					)
				) AS geom

			FROM jsonb_array_elements(
				$6::jsonb
			) AS item(geometry_json)
		),
		normalized_geometry AS (
			SELECT
				ST_Multi(
					ST_CollectionExtract(
						ST_MakeValid(
							ST_UnaryUnion(
								ST_Collect(geom)
							)
						),
						3
					)
				)::geometry(MultiPolygon, 4326) AS geom

			FROM source_geometries
		)
		INSERT INTO gis.admin_areas (
			boundary_set_id,
			parent_id,
			code,
			name,
			admin_level,
			admin_type,
			geom,
			source_properties
		)
		SELECT
			$1,
			NULL,
			$2,
			$3,
			1,
			$4,
			normalized_geometry.geom,
			$5::jsonb

		FROM normalized_geometry

		WHERE normalized_geometry.geom IS NOT NULL
		  AND NOT ST_IsEmpty(normalized_geometry.geom)
		  AND ST_IsValid(normalized_geometry.geom)

		ON CONFLICT (
			boundary_set_id,
			admin_level,
			code
		)
		DO UPDATE SET
			parent_id = NULL,
			name = EXCLUDED.name,
			admin_type = EXCLUDED.admin_type,
			geom = EXCLUDED.geom,
			source_properties = EXCLUDED.source_properties,
			updated_at = now()

		RETURNING id
	`

	var provinceID int64

	err = tx.QueryRow(
		ctx,
		query,
		boundarySetID,
		group.CatalogEntry.Code,
		group.CatalogEntry.Name,
		group.CatalogEntry.AdminType,
		string(propertiesJSON),
		string(geometriesJSON),
	).Scan(&provinceID)
	if errors.Is(err, pgx.ErrNoRows) {
		return errors.New(
			"normalized geometry is empty or invalid",
		)
	}
	if err != nil {
		return fmt.Errorf(
			"execute province upsert: %w",
			err,
		)
	}

	return nil
}

func deleteStaleProvinces(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
	codes []string,
) error {
	const query = `
		DELETE FROM gis.admin_areas
		WHERE boundary_set_id = $1
		  AND admin_level = 1
		  AND NOT (
				code = ANY($2::text[])
		  )
	`

	if _, err := tx.Exec(
		ctx,
		query,
		boundarySetID,
		codes,
	); err != nil {
		return fmt.Errorf(
			"delete stale legacy provinces: %w",
			err,
		)
	}

	return nil
}

func verifyImportedProvinceCount(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
) error {
	const query = `
		SELECT COUNT(*)::bigint
		FROM gis.admin_areas
		WHERE boundary_set_id = $1
		  AND admin_level = 1
	`

	var count int64

	if err := tx.QueryRow(
		ctx,
		query,
		boundarySetID,
	).Scan(&count); err != nil {
		return fmt.Errorf(
			"count imported provinces: %w",
			err,
		)
	}

	if count != expectedProvinceCount {
		return fmt.Errorf(
			"expected %d imported provinces, found %d",
			expectedProvinceCount,
			count,
		)
	}

	return nil
}

func activateBoundarySet(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
) error {
	if _, err := tx.Exec(
		ctx,
		`
			UPDATE gis.boundary_sets
			SET is_active = false
			WHERE is_active = true
			  AND id <> $1
		`,
		boundarySetID,
	); err != nil {
		return fmt.Errorf(
			"deactivate current boundary set: %w",
			err,
		)
	}

	commandTag, err := tx.Exec(
		ctx,
		`
			UPDATE gis.boundary_sets
			SET is_active = true
			WHERE id = $1
		`,
		boundarySetID,
	)
	if err != nil {
		return fmt.Errorf(
			"activate imported boundary set: %w",
			err,
		)
	}

	if commandTag.RowsAffected() != 1 {
		return fmt.Errorf(
			"expected to activate one boundary set, affected %d",
			commandTag.RowsAffected(),
		)
	}

	return nil
}

func parseOptionalDate(
	value string,
	flagName string,
) (*time.Time, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}

	parsed, err := time.Parse(
		time.DateOnly,
		value,
	)
	if err != nil {
		return nil, fmt.Errorf(
			"%s must use YYYY-MM-DD: %w",
			flagName,
			err,
		)
	}

	return &parsed, nil
}

func loadDotEnv() error {
	err := godotenv.Load()
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return fmt.Errorf("load .env: %w", err)
}
