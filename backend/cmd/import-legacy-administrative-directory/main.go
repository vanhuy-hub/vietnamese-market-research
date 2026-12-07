// Command import-legacy-administrative-directory imports the pre-2025
// Vietnamese administrative directory into an existing legacy boundary set.
//
// Input:
//   - A provinces.open-api.vn/v1 depth=3 JSON file.
//   - DATABASE_URL from the environment or backend/.env.
//   - An existing boundary set containing exactly 63 province polygons.
//
// Output:
//   - Province source metadata merged into the 63 existing level-1 rows.
//   - 696 level-2 districts and 10,051 level-3 wards/communes/townships.
//   - Child rows use geom=NULL and geometry_status=missing because this source
//     is an administrative directory, not a GIS boundary dataset.
//
// Core logic:
//  1. Decode and validate counts, unique codes and all parent references.
//  2. Match every source province code with an existing legacy province row.
//  3. Upsert the hierarchy in one transaction, parent before child.
//  4. Verify counts and orphan-free parent relationships before commit.
//  5. Roll back by default; --apply commits. Re-running is idempotent because
//     the conflict key is (boundary_set_id, admin_level, code).
//
// Libraries:
//   - Go standard library: JSON, hashing, flags, files, signals and time.
//   - pgx/v5: PostgreSQL transaction and batched upserts.
//   - godotenv: optional loading of backend/.env.
//
// Important:
//
//	The importer never fabricates child polygons and never overwrites a real
//	geometry if one is enriched later.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	dbplatform "app/internal/platform/database"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/joho/godotenv"
)

const (
	defaultInputFile      = "./data/provinces.open-api.vn/data.json"
	defaultBoundaryCode   = "vn_admin_pre_2025_63"
	directorySource       = "provinces.open-api.vn/v1"
	directorySourceURL    = "https://provinces.open-api.vn/api/v1?depth=3"
	expectedProvinceCount = 63
	expectedDistrictCount = 696
	expectedWardCount     = 10051
)

type options struct {
	InputFile    string
	BoundaryCode string
	Apply        bool
}

type sourceProvince struct {
	Name         string           `json:"name"`
	Code         int              `json:"code"`
	DivisionType string           `json:"division_type"`
	Codename     string           `json:"codename"`
	Districts    []sourceDistrict `json:"districts"`
}

type sourceDistrict struct {
	Name         string       `json:"name"`
	Code         int          `json:"code"`
	DivisionType string       `json:"division_type"`
	Codename     string       `json:"codename"`
	ProvinceCode int          `json:"province_code"`
	Wards        []sourceWard `json:"wards"`
}

type sourceWard struct {
	Name         string `json:"name"`
	Code         int    `json:"code"`
	DivisionType string `json:"division_type"`
	Codename     string `json:"codename"`
	DistrictCode int    `json:"district_code"`
}

type importPlan struct {
	Provinces []sourceProvince
	Districts int
	Wards     int
}

type areaCounts struct {
	Provinces         int64 `json:"provinces"`
	Districts         int64 `json:"districts"`
	Wards             int64 `json:"wards"`
	Total             int64 `json:"total"`
	GeometryAvailable int64 `json:"geometry_available"`
	GeometryMissing   int64 `json:"geometry_missing"`
	InvalidParents    int64 `json:"invalid_parents"`
}

type importReport struct {
	Mode            string     `json:"mode"`
	InputFile       string     `json:"input_file"`
	FileSHA256      string     `json:"file_sha256"`
	BoundaryCode    string     `json:"boundary_code"`
	BoundarySetID   int64      `json:"boundary_set_id"`
	SourceProvinces int        `json:"source_provinces"`
	SourceDistricts int        `json:"source_districts"`
	SourceWards     int        `json:"source_wards"`
	DatabaseCounts  areaCounts `json:"database_counts"`
}

type existingProvince struct {
	ID   int64
	Code string
}

func main() {
	opts := parseOptions()

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	report, err := run(ctx, opts)
	if err != nil {
		fmt.Fprintf(os.Stderr, "import legacy administrative directory failed: %v\n", err)
		os.Exit(1)
	}

	encoded, err := json.MarshalIndent(report, "", "  ")
	if err != nil {
		fmt.Fprintf(os.Stderr, "encode import report failed: %v\n", err)
		os.Exit(1)
	}

	fmt.Println(string(encoded))
}

func parseOptions() options {
	var opts options
	flag.StringVar(
		&opts.InputFile,
		"input",
		defaultInputFile,
		"path to provinces.open-api.vn v1 depth=3 JSON",
	)
	flag.StringVar(
		&opts.BoundaryCode,
		"boundary-code",
		defaultBoundaryCode,
		"existing legacy boundary set code",
	)
	flag.BoolVar(
		&opts.Apply,
		"apply",
		false,
		"commit changes; without this flag the transaction is rolled back",
	)
	flag.Parse()

	opts.InputFile = strings.TrimSpace(opts.InputFile)
	opts.BoundaryCode = strings.TrimSpace(opts.BoundaryCode)
	return opts
}

func run(ctx context.Context, opts options) (importReport, error) {
	if opts.InputFile == "" {
		return importReport{}, errors.New("--input is required")
	}
	if opts.BoundaryCode == "" {
		return importReport{}, errors.New("--boundary-code is required")
	}

	inputFile, err := filepath.Abs(opts.InputFile)
	if err != nil {
		return importReport{}, fmt.Errorf("resolve input file: %w", err)
	}

	content, err := os.ReadFile(inputFile)
	if err != nil {
		return importReport{}, fmt.Errorf("read input file %q: %w", inputFile, err)
	}

	fileHash := sha256.Sum256(content)
	fileSHA256 := hex.EncodeToString(fileHash[:])

	plan, err := buildImportPlan(content)
	if err != nil {
		return importReport{}, err
	}

	if err := loadDotEnv(); err != nil {
		return importReport{}, err
	}

	databaseURL := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if databaseURL == "" {
		return importReport{}, errors.New("DATABASE_URL is required")
	}

	pool, err := dbplatform.NewPostgrePool(ctx, databaseURL)
	if err != nil {
		return importReport{}, fmt.Errorf("connect PostgreSQL: %w", err)
	}
	defer pool.Close()

	report, err := importToDatabase(
		ctx,
		pool,
		opts,
		inputFile,
		fileSHA256,
		plan,
	)
	if err != nil {
		return importReport{}, err
	}

	return report, nil
}

func loadDotEnv() error {
	err := godotenv.Load()
	if err == nil || errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return fmt.Errorf("load .env: %w", err)
}

func buildImportPlan(content []byte) (importPlan, error) {
	var provinces []sourceProvince
	if err := json.Unmarshal(content, &provinces); err != nil {
		return importPlan{}, fmt.Errorf("decode source JSON: %w", err)
	}

	plan := importPlan{Provinces: provinces}
	for _, province := range provinces {
		plan.Districts += len(province.Districts)
		for _, district := range province.Districts {
			plan.Wards += len(district.Wards)
		}
	}

	if len(provinces) != expectedProvinceCount {
		return importPlan{}, fmt.Errorf(
			"expected %d provinces, got %d",
			expectedProvinceCount,
			len(provinces),
		)
	}
	if plan.Districts != expectedDistrictCount {
		return importPlan{}, fmt.Errorf(
			"expected %d districts, got %d",
			expectedDistrictCount,
			plan.Districts,
		)
	}
	if plan.Wards != expectedWardCount {
		return importPlan{}, fmt.Errorf(
			"expected %d wards, got %d",
			expectedWardCount,
			plan.Wards,
		)
	}

	if err := validateHierarchy(provinces); err != nil {
		return importPlan{}, err
	}

	return plan, nil
}

func validateHierarchy(provinces []sourceProvince) error {
	provinceCodes := make(map[int]string, len(provinces))
	districtCodes := make(map[int]string)
	wardCodes := make(map[int]string)

	for _, province := range provinces {
		if err := validateAreaFields(
			"province",
			province.Code,
			province.Name,
			province.Codename,
			province.DivisionType,
		); err != nil {
			return err
		}
		if previous, exists := provinceCodes[province.Code]; exists {
			return fmt.Errorf(
				"duplicate province code %d for %q and %q",
				province.Code,
				previous,
				province.Name,
			)
		}
		if _, err := mapProvinceType(province.DivisionType); err != nil {
			return fmt.Errorf("province %d %q: %w", province.Code, province.Name, err)
		}
		provinceCodes[province.Code] = province.Name

		for _, district := range province.Districts {
			if err := validateAreaFields(
				"district",
				district.Code,
				district.Name,
				district.Codename,
				district.DivisionType,
			); err != nil {
				return err
			}
			if district.ProvinceCode != province.Code {
				return fmt.Errorf(
					"district %d %q references province %d, expected %d",
					district.Code,
					district.Name,
					district.ProvinceCode,
					province.Code,
				)
			}
			if previous, exists := districtCodes[district.Code]; exists {
				return fmt.Errorf(
					"duplicate district code %d for %q and %q",
					district.Code,
					previous,
					district.Name,
				)
			}
			if _, err := mapDistrictType(district.DivisionType); err != nil {
				return fmt.Errorf("district %d %q: %w", district.Code, district.Name, err)
			}
			districtCodes[district.Code] = district.Name

			for _, ward := range district.Wards {
				if err := validateAreaFields(
					"ward",
					ward.Code,
					ward.Name,
					ward.Codename,
					ward.DivisionType,
				); err != nil {
					return err
				}
				if ward.DistrictCode != district.Code {
					return fmt.Errorf(
						"ward %d %q references district %d, expected %d",
						ward.Code,
						ward.Name,
						ward.DistrictCode,
						district.Code,
					)
				}
				if previous, exists := wardCodes[ward.Code]; exists {
					return fmt.Errorf(
						"duplicate ward code %d for %q and %q",
						ward.Code,
						previous,
						ward.Name,
					)
				}
				if _, err := mapWardType(ward.DivisionType); err != nil {
					return fmt.Errorf("ward %d %q: %w", ward.Code, ward.Name, err)
				}
				wardCodes[ward.Code] = ward.Name
			}
		}
	}

	return nil
}

func validateAreaFields(
	level string,
	code int,
	name string,
	codename string,
	divisionType string,
) error {
	if code <= 0 {
		return fmt.Errorf("%s code must be positive, got %d", level, code)
	}
	if strings.TrimSpace(name) == "" {
		return fmt.Errorf("%s %d has a blank name", level, code)
	}
	if strings.TrimSpace(codename) == "" {
		return fmt.Errorf("%s %d has a blank codename", level, code)
	}
	if strings.TrimSpace(divisionType) == "" {
		return fmt.Errorf("%s %d has a blank division_type", level, code)
	}
	return nil
}

func importToDatabase(
	ctx context.Context,
	pool *pgxpool.Pool,
	opts options,
	inputFile string,
	fileSHA256 string,
	plan importPlan,
) (importReport, error) {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return importReport{}, fmt.Errorf("begin transaction: %w", err)
	}
	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	if _, err := tx.Exec(ctx, "SET LOCAL lock_timeout = '5s'"); err != nil {
		return importReport{}, fmt.Errorf("set lock timeout: %w", err)
	}
	if _, err := tx.Exec(ctx, "SET LOCAL statement_timeout = '180s'"); err != nil {
		return importReport{}, fmt.Errorf("set statement timeout: %w", err)
	}

	boundarySetID, provincesByCode, err := loadLegacyBoundary(
		ctx,
		tx,
		opts.BoundaryCode,
		plan.Provinces,
	)
	if err != nil {
		return importReport{}, err
	}

	if err := mergeProvinceMetadata(
		ctx,
		tx,
		plan.Provinces,
		provincesByCode,
	); err != nil {
		return importReport{}, err
	}

	districtIDs, err := upsertDistricts(
		ctx,
		tx,
		boundarySetID,
		plan.Provinces,
		provincesByCode,
	)
	if err != nil {
		return importReport{}, err
	}

	if err := upsertWards(
		ctx,
		tx,
		boundarySetID,
		plan.Provinces,
		districtIDs,
	); err != nil {
		return importReport{}, err
	}

	if err := updateBoundaryMetadata(
		ctx,
		tx,
		boundarySetID,
		inputFile,
		fileSHA256,
		plan,
	); err != nil {
		return importReport{}, err
	}

	counts, err := queryAndVerifyCounts(ctx, tx, boundarySetID)
	if err != nil {
		return importReport{}, err
	}

	report := importReport{
		Mode:            "DRY RUN",
		InputFile:       inputFile,
		FileSHA256:      fileSHA256,
		BoundaryCode:    opts.BoundaryCode,
		BoundarySetID:   boundarySetID,
		SourceProvinces: len(plan.Provinces),
		SourceDistricts: plan.Districts,
		SourceWards:     plan.Wards,
		DatabaseCounts:  counts,
	}

	if opts.Apply {
		if err := tx.Commit(ctx); err != nil {
			return importReport{}, fmt.Errorf("commit transaction: %w", err)
		}
		report.Mode = "APPLIED"
		return report, nil
	}

	if err := tx.Rollback(ctx); err != nil && !errors.Is(err, pgx.ErrTxClosed) {
		return importReport{}, fmt.Errorf("rollback dry run: %w", err)
	}

	return report, nil
}

func loadLegacyBoundary(
	ctx context.Context,
	tx pgx.Tx,
	boundaryCode string,
	sourceProvinces []sourceProvince,
) (int64, map[string]existingProvince, error) {
	var boundarySetID int64
	if err := tx.QueryRow(
		ctx,
		`SELECT id FROM gis.boundary_sets WHERE code = $1`,
		boundaryCode,
	).Scan(&boundarySetID); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return 0, nil, fmt.Errorf(
				"boundary set %q does not exist; import the 63 province polygons first",
				boundaryCode,
			)
		}
		return 0, nil, fmt.Errorf("resolve boundary set: %w", err)
	}

	rows, err := tx.Query(
		ctx,
		`SELECT id, code
		 FROM gis.admin_areas
		 WHERE boundary_set_id = $1
		   AND admin_level = 1`,
		boundarySetID,
	)
	if err != nil {
		return 0, nil, fmt.Errorf("query existing provinces: %w", err)
	}
	defer rows.Close()

	provincesByCode := make(map[string]existingProvince, expectedProvinceCount)
	for rows.Next() {
		var province existingProvince
		if err := rows.Scan(&province.ID, &province.Code); err != nil {
			return 0, nil, fmt.Errorf("scan existing province: %w", err)
		}
		provincesByCode[province.Code] = province
	}
	if err := rows.Err(); err != nil {
		return 0, nil, fmt.Errorf("iterate existing provinces: %w", err)
	}

	if len(provincesByCode) != expectedProvinceCount {
		return 0, nil, fmt.Errorf(
			"boundary set %q must contain %d provinces, found %d",
			boundaryCode,
			expectedProvinceCount,
			len(provincesByCode),
		)
	}

	for _, sourceProvince := range sourceProvinces {
		code := formatProvinceCode(sourceProvince.Code)
		if _, exists := provincesByCode[code]; !exists {
			return 0, nil, fmt.Errorf(
				"source province %d %q maps to code %q, but that code is missing from boundary set %q",
				sourceProvince.Code,
				sourceProvince.Name,
				code,
				boundaryCode,
			)
		}
	}

	return boundarySetID, provincesByCode, nil
}

func mergeProvinceMetadata(
	ctx context.Context,
	tx pgx.Tx,
	provinces []sourceProvince,
	provincesByCode map[string]existingProvince,
) error {
	const query = `
		UPDATE gis.admin_areas
		SET
			source_properties = source_properties || $2::jsonb,
			updated_at = now()
		WHERE id = $1
	`

	batch := &pgx.Batch{}
	for _, province := range provinces {
		properties, err := encodeSourceProperties(
			province.Name,
			province.Code,
			province.Codename,
			province.DivisionType,
			0,
		)
		if err != nil {
			return fmt.Errorf("encode province %d metadata: %w", province.Code, err)
		}
		batch.Queue(
			query,
			provincesByCode[formatProvinceCode(province.Code)].ID,
			properties,
		)
	}

	results := tx.SendBatch(ctx, batch)
	for index := range provinces {
		if _, err := results.Exec(); err != nil {
			_ = results.Close()
			return fmt.Errorf(
				"merge province metadata at index %d: %w",
				index,
				err,
			)
		}
	}
	if err := results.Close(); err != nil {
		return fmt.Errorf("close province metadata batch: %w", err)
	}
	return nil
}

func upsertDistricts(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
	provinces []sourceProvince,
	provincesByCode map[string]existingProvince,
) (map[int]int64, error) {
	const query = `
		INSERT INTO gis.admin_areas AS existing (
			boundary_set_id,
			parent_id,
			code,
			name,
			admin_level,
			admin_type,
			geom,
			geometry_status,
			source_properties
		)
		VALUES ($1, $2, $3, $4, 2, $5, NULL, 'missing', $6::jsonb)
		ON CONFLICT (boundary_set_id, admin_level, code)
		DO UPDATE SET
			parent_id = EXCLUDED.parent_id,
			name = EXCLUDED.name,
			admin_type = EXCLUDED.admin_type,
			geometry_status = CASE
				WHEN existing.geom IS NULL THEN 'missing'
				ELSE 'available'
			END,
			source_properties = existing.source_properties || EXCLUDED.source_properties,
			updated_at = now()
		RETURNING id
	`

	type districtInput struct {
		Source   sourceDistrict
		ParentID int64
		Type     string
		Metadata []byte
	}

	inputs := make([]districtInput, 0, expectedDistrictCount)
	batch := &pgx.Batch{}
	for _, province := range provinces {
		parentID := provincesByCode[formatProvinceCode(province.Code)].ID
		for _, district := range province.Districts {
			adminType, err := mapDistrictType(district.DivisionType)
			if err != nil {
				return nil, err
			}
			properties, err := encodeSourceProperties(
				district.Name,
				district.Code,
				district.Codename,
				district.DivisionType,
				district.ProvinceCode,
			)
			if err != nil {
				return nil, fmt.Errorf("encode district %d metadata: %w", district.Code, err)
			}

			input := districtInput{
				Source:   district,
				ParentID: parentID,
				Type:     adminType,
				Metadata: properties,
			}
			inputs = append(inputs, input)
			batch.Queue(
				query,
				boundarySetID,
				input.ParentID,
				formatDistrictCode(district.Code),
				district.Name,
				input.Type,
				input.Metadata,
			)
		}
	}

	results := tx.SendBatch(ctx, batch)
	districtIDs := make(map[int]int64, len(inputs))
	for _, input := range inputs {
		var id int64
		if err := results.QueryRow().Scan(&id); err != nil {
			_ = results.Close()
			return nil, fmt.Errorf(
				"upsert district %d %q: %w",
				input.Source.Code,
				input.Source.Name,
				err,
			)
		}
		districtIDs[input.Source.Code] = id
	}
	if err := results.Close(); err != nil {
		return nil, fmt.Errorf("close district batch: %w", err)
	}

	return districtIDs, nil
}

func upsertWards(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
	provinces []sourceProvince,
	districtIDs map[int]int64,
) error {
	const query = `
		INSERT INTO gis.admin_areas AS existing (
			boundary_set_id,
			parent_id,
			code,
			name,
			admin_level,
			admin_type,
			geom,
			geometry_status,
			source_properties
		)
		VALUES ($1, $2, $3, $4, 3, $5, NULL, 'missing', $6::jsonb)
		ON CONFLICT (boundary_set_id, admin_level, code)
		DO UPDATE SET	
			parent_id = EXCLUDED.parent_id,
			name = EXCLUDED.name,
			admin_type = EXCLUDED.admin_type,
			geometry_status = CASE
				WHEN existing.geom IS NULL THEN 'missing'
				ELSE 'available'
			END,
			source_properties = existing.source_properties || EXCLUDED.source_properties,
			updated_at = now()
	`

	type wardIdentity struct {
		Code int
		Name string
	}

	identities := make([]wardIdentity, 0, expectedWardCount)
	batch := &pgx.Batch{}
	for _, province := range provinces {
		for _, district := range province.Districts {
			parentID, exists := districtIDs[district.Code]
			if !exists {
				return fmt.Errorf("district %d has no imported database ID", district.Code)
			}

			for _, ward := range district.Wards {
				adminType, err := mapWardType(ward.DivisionType)
				if err != nil {
					return err
				}
				properties, err := encodeSourceProperties(
					ward.Name,
					ward.Code,
					ward.Codename,
					ward.DivisionType,
					ward.DistrictCode,
				)
				if err != nil {
					return fmt.Errorf("encode ward %d metadata: %w", ward.Code, err)
				}

				identities = append(identities, wardIdentity{
					Code: ward.Code,
					Name: ward.Name,
				})
				batch.Queue(
					query,
					boundarySetID,
					parentID,
					formatWardCode(ward.Code),
					ward.Name,
					adminType,
					properties,
				)
			}
		}
	}

	results := tx.SendBatch(ctx, batch)
	for _, identity := range identities {
		if _, err := results.Exec(); err != nil {
			_ = results.Close()
			return fmt.Errorf(
				"upsert ward %d %q: %w",
				identity.Code,
				identity.Name,
				err,
			)
		}
	}
	if err := results.Close(); err != nil {
		return fmt.Errorf("close ward batch: %w", err)
	}
	return nil
}

func encodeSourceProperties(
	fullName string,
	sourceCode int,
	codename string,
	divisionType string,
	parentSourceCode int,
) ([]byte, error) {
	properties := map[string]any{
		"fullName":        fullName,
		"codename":        codename,
		"divisionType":    divisionType,
		"sourceCode":      sourceCode,
		"directorySource": directorySource,
		"sourceURL":       directorySourceURL,
	}
	if parentSourceCode > 0 {
		properties["parentSourceCode"] = parentSourceCode
	}
	return json.Marshal(properties)
}

func updateBoundaryMetadata(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
	inputFile string,
	fileSHA256 string,
	plan importPlan,
) error {
	directoryMetadata := map[string]any{
		"legacyAdministrativeDirectory": map[string]any{
			"source":           directorySource,
			"sourceURL":        directorySourceURL,
			"inputFile":        inputFile,
			"fileSHA256":       fileSHA256,
			"importedAt":       time.Now().UTC().Format(time.RFC3339),
			"provinceCount":    len(plan.Provinces),
			"districtCount":    plan.Districts,
			"wardCount":        plan.Wards,
			"containsGeometry": false,
		},
	}
	metadataJSON, err := json.Marshal(directoryMetadata)
	if err != nil {
		return fmt.Errorf("encode boundary metadata: %w", err)
	}

	if _, err := tx.Exec(
		ctx,
		`UPDATE gis.boundary_sets
		 SET metadata = metadata || $2::jsonb
		 WHERE id = $1`,
		boundarySetID,
		metadataJSON,
	); err != nil {
		return fmt.Errorf("update boundary metadata: %w", err)
	}
	return nil
}

func queryAndVerifyCounts(
	ctx context.Context,
	tx pgx.Tx,
	boundarySetID int64,
) (areaCounts, error) {
	const query = `
		WITH parent_validation AS (
			SELECT COUNT(*)::bigint AS invalid_parents
			FROM gis.admin_areas AS child
			LEFT JOIN gis.admin_areas AS parent
				ON parent.id = child.parent_id
			   AND parent.boundary_set_id = child.boundary_set_id
			WHERE child.boundary_set_id = $1
			  AND child.admin_level IN (2, 3)
			  AND (
				parent.id IS NULL
				OR parent.admin_level <> child.admin_level - 1
			  )
		)
		SELECT
			COUNT(*) FILTER (WHERE area.admin_level = 1)::bigint,
			COUNT(*) FILTER (WHERE area.admin_level = 2)::bigint,
			COUNT(*) FILTER (WHERE area.admin_level = 3)::bigint,
			COUNT(*)::bigint,
			COUNT(*) FILTER (WHERE area.geometry_status = 'available')::bigint,
			COUNT(*) FILTER (WHERE area.geometry_status = 'missing')::bigint,
			parent_validation.invalid_parents
		FROM gis.admin_areas AS area
		CROSS JOIN parent_validation
		WHERE area.boundary_set_id = $1
		GROUP BY parent_validation.invalid_parents
	`

	var counts areaCounts
	if err := tx.QueryRow(ctx, query, boundarySetID).Scan(
		&counts.Provinces,
		&counts.Districts,
		&counts.Wards,
		&counts.Total,
		&counts.GeometryAvailable,
		&counts.GeometryMissing,
		&counts.InvalidParents,
	); err != nil {
		return areaCounts{}, fmt.Errorf("query imported counts: %w", err)
	}

	expectedTotal := int64(
		expectedProvinceCount + expectedDistrictCount + expectedWardCount,
	)
	if counts.Provinces != expectedProvinceCount ||
		counts.Districts != expectedDistrictCount ||
		counts.Wards != expectedWardCount ||
		counts.Total != expectedTotal {
		return areaCounts{}, fmt.Errorf(
			"unexpected database counts: provinces=%d districts=%d wards=%d total=%d; expected %d/%d/%d/%d",
			counts.Provinces,
			counts.Districts,
			counts.Wards,
			counts.Total,
			expectedProvinceCount,
			expectedDistrictCount,
			expectedWardCount,
			expectedTotal,
		)
	}
	if counts.InvalidParents != 0 {
		return areaCounts{}, fmt.Errorf(
			"imported hierarchy contains %d invalid parent relationships",
			counts.InvalidParents,
		)
	}

	return counts, nil
}

func mapProvinceType(divisionType string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(divisionType)) {
	case "tỉnh":
		return "province", nil
	case "thành phố trung ương":
		return "municipality", nil
	default:
		return "", fmt.Errorf("unsupported province division_type %q", divisionType)
	}
}

func mapDistrictType(divisionType string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(divisionType)) {
	case "huyện":
		return "district", nil
	case "quận":
		return "urban_district", nil
	case "thành phố":
		return "provincial_city", nil
	case "thị xã":
		return "town", nil
	default:
		return "", fmt.Errorf("unsupported district division_type %q", divisionType)
	}
}

func mapWardType(divisionType string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(divisionType)) {
	case "xã":
		return "commune", nil
	case "phường":
		return "ward", nil
	case "thị trấn":
		return "township", nil
	default:
		return "", fmt.Errorf("unsupported ward division_type %q", divisionType)
	}
}

func formatProvinceCode(code int) string {
	return fmt.Sprintf("%02d", code)
}

func formatDistrictCode(code int) string {
	return fmt.Sprintf("%03d", code)
}

func formatWardCode(code int) string {
	return fmt.Sprintf("%05d", code)
}
