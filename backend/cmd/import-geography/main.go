package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	"app/internal/platform/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

type options struct {
	DataDir      string
	BoundaryCode string
	BoundaryName string
	SourceName   string
	SourceURL    string
}

type featureCollection struct {
	Type     string    `json:"type"`
	Features []feature `json:"features"`
}

type feature struct {
	Type       string          `json:"type"`
	Properties json.RawMessage `json:"properties"`
	Geometry   json.RawMessage `json:"geometry"`
}

type areaProperties struct {
	Code         string  `json:"code"`
	Name         string  `json:"name"`
	NameEn       string  `json:"nameEn"`
	FullName     string  `json:"fullName"`
	FullNameEn   string  `json:"fullNameEn"`
	CodeName     string  `json:"codeName"`
	PostalCode   string  `json:"postalCode"`
	GISServerID  string  `json:"gisServerId"`
	AreaSquareKM float64 `json:"areaKm2"`
}

type geometryHeader struct {
	Type string `json:"type"`
}

type areaDocument struct {
	PropertiesRaw json.RawMessage
	GeometryRaw   json.RawMessage
	Properties    areaProperties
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
		log.Printf("import geography failed: %v", err)
		os.Exit(1)
	}
}

func parseOptions() options {
	var opts options

	flag.StringVar(
		&opts.DataDir,
		"data-dir",
		"./data/geojson",
		"directory containing province GeoJSON folders",
	)

	flag.StringVar(
		&opts.BoundaryCode,
		"boundary-code",
		"vn_admin_2025_34",
		"unique boundary dataset code",
	)

	flag.StringVar(
		&opts.BoundaryName,
		"boundary-name",
		"Vietnam administrative boundaries - 34 provinces",
		"human-readable boundary dataset name",
	)

	flag.StringVar(
		&opts.SourceName,
		"source-name",
		"vietnamese-provinces-database",
		"source dataset name",
	)

	flag.StringVar(
		&opts.SourceURL,
		"source-url",
		"https://github.com/thanglequoc/vietnamese-provinces-database",
		"source dataset URL",
	)

	flag.Parse()

	return opts
}

func run(ctx context.Context, opts options) error {
	if err := loadDotEnv(); err != nil {
		return err
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return errors.New("DATABASE_URL is required")
	}

	dataDir, err := filepath.Abs(opts.DataDir)
	if err != nil {
		return fmt.Errorf("resolve data directory: %w", err)
	}

	info, err := os.Stat(dataDir)
	if err != nil {
		return fmt.Errorf("stat data directory %q: %w", dataDir, err)
	}
	if !info.IsDir() {
		return fmt.Errorf("data path %q is not a directory", dataDir)
	}

	pool, err := database.NewPostgrePool(ctx, databaseURL)
	if err != nil {
		return fmt.Errorf("connect PostgreSQL: %w", err)
	}
	defer pool.Close()

	boundarySetID, err := ensureBoundarySet(ctx, pool, opts, dataDir)
	if err != nil {
		return err
	}

	provinceDirs, err := listProvinceDirectories(dataDir)
	if err != nil {
		return err
	}

	if len(provinceDirs) == 0 {
		return fmt.Errorf("no province directories found in %q", dataDir)
	}

	totalWards := 0

	for index, provinceDir := range provinceDirs {
		if err := ctx.Err(); err != nil {
			return err
		}

		provinceName, wardCount, err := importProvince(
			ctx,
			pool,
			boundarySetID,
			provinceDir,
		)
		if err != nil {
			return fmt.Errorf(
				"import province directory %q: %w",
				provinceDir,
				err,
			)
		}

		totalWards += wardCount

		log.Printf(
			"[%d/%d] imported %s with %d wards",
			index+1,
			len(provinceDirs),
			provinceName,
			wardCount,
		)
	}

	if err := activateBoundarySet(ctx, pool, boundarySetID); err != nil {
		return err
	}

	log.Printf(
		"import completed: boundary_set_id=%d provinces=%d wards=%d",
		boundarySetID,
		len(provinceDirs),
		totalWards,
	)

	return nil
}
func loadDotEnv() error {
	err := godotenv.Load()
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}

	return fmt.Errorf("load .env: %w", err)
}

func importProvince(
	ctx context.Context,
	pool *pgxpool.Pool,
	boundarySetID int64,
	provinceDir string,
) (string, int, error) {
	provinceFile, err := findProvinceFile(provinceDir)
	if err != nil {
		return "", 0, err
	}

	province, err := loadAreaDocument(provinceFile)
	if err != nil {
		return "", 0, fmt.Errorf(
			"load province file %q: %w",
			provinceFile,
			err,
		)
	}

	provinceType, err := provinceAdminType(province.Properties.FullName)
	if err != nil {
		return "", 0, err
	}

	wardFiles, err := listWardFiles(provinceDir)
	if err != nil {
		return "", 0, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return "", 0, fmt.Errorf("begin province transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	provinceID, err := upsertAdminArea(
		ctx,
		tx,
		boundarySetID,
		nil,
		province,
		1,
		provinceType,
	)
	if err != nil {
		return "", 0, fmt.Errorf(
			"upsert province %q: %w",
			province.Properties.Name,
			err,
		)
	}

	for _, wardFile := range wardFiles {
		if err := ctx.Err(); err != nil {
			return "", 0, err
		}

		ward, err := loadAreaDocument(wardFile)
		if err != nil {
			return "", 0, fmt.Errorf(
				"load ward file %q: %w",
				wardFile,
				err,
			)
		}

		wardType, err := wardAdminType(ward.Properties.FullName)
		if err != nil {
			return "", 0, fmt.Errorf(
				"classify ward file %q: %w",
				wardFile,
				err,
			)
		}

		if _, err := upsertAdminArea(
			ctx,
			tx,
			boundarySetID,
			provinceID,
			ward,
			3,
			wardType,
		); err != nil {
			return "", 0, fmt.Errorf(
				"upsert ward %q from %q: %w",
				ward.Properties.Name,
				wardFile,
				err,
			)
		}
	}

	if err := tx.Commit(ctx); err != nil {
		return "", 0, fmt.Errorf("commit province transaction: %w", err)
	}

	return province.Properties.Name, len(wardFiles), nil
}

func listProvinceDirectories(dataDir string) ([]string, error) {
	entries, err := os.ReadDir(dataDir)
	if err != nil {
		return nil, fmt.Errorf("read data directory: %w", err)
	}

	directories := make([]string, 0, len(entries))

	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		directories = append(
			directories,
			filepath.Join(dataDir, entry.Name()),
		)
	}

	return directories, nil
}

func findProvinceFile(provinceDir string) (string, error) {
	entries, err := os.ReadDir(provinceDir)
	if err != nil {
		return "", fmt.Errorf("read province directory: %w", err)
	}

	var files []string

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if !strings.EqualFold(filepath.Ext(entry.Name()), ".geojson") {
			continue
		}

		files = append(files, filepath.Join(provinceDir, entry.Name()))
	}

	if len(files) != 1 {
		return "", fmt.Errorf(
			"expected exactly one province GeoJSON file, found %d",
			len(files),
		)
	}

	return files[0], nil
}

func listWardFiles(provinceDir string) ([]string, error) {
	wardDir := filepath.Join(provinceDir, "wards")

	entries, err := os.ReadDir(wardDir)
	if err != nil {
		return nil, fmt.Errorf("read ward directory %q: %w", wardDir, err)
	}

	files := make([]string, 0, len(entries))

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}

		if !strings.EqualFold(filepath.Ext(entry.Name()), ".geojson") {
			continue
		}

		files = append(files, filepath.Join(wardDir, entry.Name()))
	}

	return files, nil
}

func loadAreaDocument(path string) (areaDocument, error) {
	content, err := os.ReadFile(path)
	if err != nil {
		return areaDocument{}, fmt.Errorf("read file: %w", err)
	}

	var collection featureCollection
	if err := json.Unmarshal(content, &collection); err != nil {
		return areaDocument{}, fmt.Errorf("decode FeatureCollection: %w", err)
	}

	if collection.Type != "FeatureCollection" {
		return areaDocument{}, fmt.Errorf(
			"expected FeatureCollection, got %q",
			collection.Type,
		)
	}

	if len(collection.Features) != 1 {
		return areaDocument{}, fmt.Errorf(
			"expected exactly one feature, got %d",
			len(collection.Features),
		)
	}

	sourceFeature := collection.Features[0]
	if sourceFeature.Type != "Feature" {
		return areaDocument{}, fmt.Errorf(
			"expected Feature, got %q",
			sourceFeature.Type,
		)
	}

	var properties areaProperties
	if err := json.Unmarshal(sourceFeature.Properties, &properties); err != nil {
		return areaDocument{}, fmt.Errorf("decode properties: %w", err)
	}

	properties.Code = strings.TrimSpace(properties.Code)
	properties.Name = strings.TrimSpace(properties.Name)
	properties.FullName = strings.TrimSpace(properties.FullName)

	if properties.Code == "" {
		return areaDocument{}, errors.New("properties.code is required")
	}
	if properties.Name == "" {
		return areaDocument{}, errors.New("properties.name is required")
	}
	if properties.FullName == "" {
		return areaDocument{}, errors.New("properties.fullName is required")
	}

	var geometry geometryHeader
	if err := json.Unmarshal(sourceFeature.Geometry, &geometry); err != nil {
		return areaDocument{}, fmt.Errorf("decode geometry header: %w", err)
	}

	switch geometry.Type {
	case "Polygon", "MultiPolygon":
	default:
		return areaDocument{}, fmt.Errorf(
			"unsupported geometry type %q",
			geometry.Type,
		)
	}

	return areaDocument{
		PropertiesRaw: sourceFeature.Properties,
		GeometryRaw:   sourceFeature.Geometry,
		Properties:    properties,
	}, nil
}

func provinceAdminType(fullName string) (string, error) {
	switch {
	case strings.HasPrefix(fullName, "Tỉnh "):
		return "province", nil

	case strings.HasPrefix(fullName, "Thành phố "):
		return "municipality", nil

	default:
		return "", fmt.Errorf(
			"unsupported province fullName %q",
			fullName,
		)
	}
}

func wardAdminType(fullName string) (string, error) {
	switch {
	case strings.HasPrefix(fullName, "Phường "):
		return "ward", nil

	case strings.HasPrefix(fullName, "Xã ") || strings.HasPrefix(fullName, "xã"):
		return "commune", nil

	case strings.HasPrefix(fullName, "Thị trấn "):
		return "township", nil

	case strings.HasPrefix(fullName, "Đặc khu "):
		return "special_zone", nil

	default:
		return "", fmt.Errorf(
			"unsupported ward fullName %q",
			fullName,
		)
	}
}

func ensureBoundarySet(
	ctx context.Context,
	pool *pgxpool.Pool,
	opts options,
	dataDir string,
) (int64, error) {
	metadata, err := json.Marshal(map[string]string{
		"import_path": dataDir,
		"format":      "GeoJSON",
	})
	if err != nil {
		return 0, fmt.Errorf("encode boundary metadata: %w", err)
	}

	const query = `
		INSERT INTO gis.boundary_sets (
			code,
			name,
			source_name,
			source_url,
			srid,
			is_active,
			metadata
		)
		VALUES (
			$1,
			$2,
			$3,
			NULLIF($4, ''),
			4326,
			false,
			$5::jsonb
		)
		ON CONFLICT (code)
		DO UPDATE SET
			name = EXCLUDED.name,
			source_name = EXCLUDED.source_name,
			source_url = EXCLUDED.source_url,
			metadata = EXCLUDED.metadata
		RETURNING id
	`

	var id int64

	err = pool.QueryRow(
		ctx,
		query,
		opts.BoundaryCode,
		opts.BoundaryName,
		opts.SourceName,
		opts.SourceURL,
		string(metadata),
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("upsert boundary set: %w", err)
	}

	return id, nil
}

func upsertAdminArea(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
	parentID any,
	area areaDocument,
	adminLevel int16,
	adminType string,
) (int64, error) {
	const query = `
		WITH normalized_geometry AS (
			SELECT
				ST_Multi(
					ST_CollectionExtract(
						ST_MakeValid(
							ST_Force2D(
								ST_SetSRID(
									ST_GeomFromGeoJSON($8::text),
									4326
								)
							)
						),
						3
					)
				)::geometry(MultiPolygon, 4326) AS geom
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
			$2,
			$3,
			$4,
			$5,
			$6,
			normalized_geometry.geom,
			$7::jsonb
		FROM normalized_geometry
		WHERE NOT ST_IsEmpty(normalized_geometry.geom)
		ON CONFLICT (
			boundary_set_id,
			admin_level,
			code
		)
		DO UPDATE SET
			parent_id = EXCLUDED.parent_id,
			name = EXCLUDED.name,
			admin_type = EXCLUDED.admin_type,
			geom = EXCLUDED.geom,
			source_properties = EXCLUDED.source_properties,
			updated_at = now()
		RETURNING id
	`

	var id int64

	err := tx.QueryRow(
		ctx,
		query,
		boundarySetID,
		parentID,
		area.Properties.Code,
		area.Properties.Name,
		adminLevel,
		adminType,
		string(area.PropertiesRaw),
		string(area.GeometryRaw),
	).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("execute admin area upsert: %w", err)
	}

	return id, nil
}

func activateBoundarySet(
	ctx context.Context,
	pool *pgxpool.Pool,
	boundarySetID int64,
) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin boundary activation transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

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
		return fmt.Errorf("deactivate previous boundary sets: %w", err)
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
		return fmt.Errorf("activate imported boundary set: %w", err)
	}

	if commandTag.RowsAffected() != 1 {
		return fmt.Errorf(
			"expected to activate one boundary set, affected %d rows",
			commandTag.RowsAffected(),
		)
	}

	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit boundary activation: %w", err)
	}

	return nil
}
