package pxweb

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

const (
	nsoSourceCode = "nso_pxweb"
)

var qualifiedYearPattern = regexp.MustCompile(
	`(?i)^(?:sơ\s+bộ|ước\s+tính)\s+(\d{4})$`,
)

type dimensionValue struct {
	Code  string `json:"code"`
	Label string `json:"label"`
}

// ImportOne tìm và validate một dataset theo database/table/snapshot,
// sau đó chuyển cho logic import dùng chung.
func ImportOne(
	ctx context.Context,
	pool *pgxpool.Pool,
	options ImportOptions,
) (ImportResult, error) {
	dataset, err := findValidatedDataset(options)
	if err != nil {
		return ImportResult{}, err
	}

	return importValidatedDataset(ctx, pool, dataset)
}

// importValidatedDataset thực hiện database transaction cho một
// dataset đã được validate.
//
// ImportOne và ImportAll đều gọi hàm này để tránh hai luồng import
// có hành vi khác nhau.
func importValidatedDataset(
	ctx context.Context,
	pool *pgxpool.Pool,
	dataset ValidationResult,
) (ImportResult, error) {
	result := ImportResult{
		Database: dataset.Manifest.Database,
		Table:    dataset.Manifest.Table,
		Title:    dataset.Manifest.Title,
		Snapshot: dataset.Manifest.SourceSnapshot,
	}

	domain, err := domainForDatabase(dataset.Manifest.Database)
	if err != nil {
		return ImportResult{}, err
	}

	tx, err := pool.Begin(ctx)
	if err != nil {
		return ImportResult{}, fmt.Errorf(
			"begin statistics import transaction: %w",
			err,
		)
	}

	defer func() {
		_ = tx.Rollback(context.Background())
	}()

	sourceID, err := upsertSource(ctx, tx)
	if err != nil {
		return ImportResult{}, err
	}

	datasetID, err := upsertDataset(
		ctx,
		tx,
		sourceID,
		domain,
		dataset,
	)
	if err != nil {
		return ImportResult{}, err
	}

	importRunID, created, err := createImportRun(
		ctx,
		tx,
		datasetID,
		dataset,
	)
	if err != nil {
		return ImportResult{}, err
	}

	if !created {
		existingRun, err := findExistingImportRun(
			ctx,
			tx,
			datasetID,
			dataset.Manifest.SourceSnapshot,
			dataset.Manifest.OutputSHA256,
		)
		if err != nil {
			return ImportResult{}, err
		}

		if existingRun.Status != "completed" {
			return ImportResult{}, fmt.Errorf(
				"snapshot already exists with status %q",
				existingRun.Status,
			)
		}

		result.ImportRunID = existingRun.ID
		result.Skipped = true

		// Không commit các upsert phía trên khi đây là lần chạy skip.
		return result, nil
	}

	insertedRows, err := copyObservations(
		ctx,
		tx,
		importRunID,
		datasetID,
		dataset,
	)
	if err != nil {
		return ImportResult{}, err
	}

	if insertedRows != dataset.Manifest.RowCount {
		return ImportResult{}, fmt.Errorf(
			"inserted row count mismatch: expected=%d actual=%d",
			dataset.Manifest.RowCount,
			insertedRows,
		)
	}

	if err := completeImportRun(
		ctx,
		tx,
		importRunID,
		insertedRows,
	); err != nil {
		return ImportResult{}, err
	}

	if err := tx.Commit(ctx); err != nil {
		return ImportResult{}, fmt.Errorf(
			"commit statistics import: %w",
			err,
		)
	}

	result.ImportRunID = importRunID
	result.InsertedRows = insertedRows

	return result, nil
}

func findValidatedDataset(
	options ImportOptions,
) (ValidationResult, error) {
	manifestPaths, err := DiscoverManifestPaths(options.DataDir)
	if err != nil {
		return ValidationResult{}, err
	}

	candidates := make([]ValidationResult, 0, 1)

	for _, manifestPath := range manifestPaths {
		manifest, err := readManifest(manifestPath)
		if err != nil {
			// Manifest hỏng sẽ được báo bởi dry-run.
			// Khi import một bảng cụ thể, manifest không đọc được
			// cũng không thể xác định có phải bảng được chọn hay không.
			continue
		}

		if !strings.EqualFold(
			strings.TrimSpace(manifest.Database),
			strings.TrimSpace(options.Database),
		) {
			continue
		}

		if !strings.EqualFold(
			strings.TrimSpace(manifest.Table),
			strings.TrimSpace(options.Table),
		) {
			continue
		}

		if options.Snapshot != "" &&
			manifest.SourceSnapshot != options.Snapshot {
			continue
		}

		candidates = append(
			candidates,
			validateDataset(manifestPath),
		)
	}

	if len(candidates) == 0 {
		return ValidationResult{}, fmt.Errorf(
			"dataset not found: database=%q table=%q snapshot=%q",
			options.Database,
			options.Table,
			options.Snapshot,
		)
	}

	for _, candidate := range candidates {
		if candidate.Err != nil {
			return ValidationResult{}, fmt.Errorf(
				"selected dataset is invalid: %w",
				candidate.Err,
			)
		}
	}

	// Khi không truyền --snapshot và có nhiều snapshot,
	// chọn snapshot mới nhất.
	sort.Slice(
		candidates,
		func(i, j int) bool {
			return candidates[i].Manifest.SourceSnapshot >
				candidates[j].Manifest.SourceSnapshot
		},
	)

	return candidates[0], nil
}

func domainForDatabase(databaseName string) (string, error) {
	switch strings.TrimSpace(databaseName) {
	case "Dân số và lao động":
		return "population_labor", nil

	case "Doanh nghiệp":
		return "enterprise", nil

	case "Công nghiệp":
		return "industry", nil

	case "Thương mại":
		return "trade", nil

	case "Tài khoản quốc gia":
		return "economy", nil

	case "Đầu tư", "Đầu tư và xây dựng":
		return "investment_construction", nil

	case "Du lịch":
		return "tourism", nil

	case "PLV12Vận tải và BCVT",
		"Vận tải và Bưu chính viễn thông",
		"Vận tải và Bưu chính, Viễn thông":
		return "transport_logistics", nil

	default:
		return "", fmt.Errorf(
			"unsupported PXWeb database %q",
			databaseName,
		)
	}
}

func upsertSource(
	ctx context.Context,
	tx pgx.Tx,
) (int64, error) {
	const query = `
		INSERT INTO catalog.sources (
			code,
			name,
			publisher,
			base_url,
			metadata
		)
		VALUES (
			$1,
			$2,
			$3,
			$4,
			$5::jsonb
		)
		ON CONFLICT (code)
		DO UPDATE SET
			name = EXCLUDED.name,
			publisher = EXCLUDED.publisher,
			base_url = EXCLUDED.base_url,
			metadata = EXCLUDED.metadata,
			updated_at = now()
		RETURNING id
	`

	metadata := `{
		"language": "vi",
		"format": "PXWeb JSON-stat"
	}`

	var sourceID int64

	err := tx.QueryRow(
		ctx,
		query,
		nsoSourceCode,
		"Tổng cục Thống kê PXWeb",
		"Cục Thống kê",
		"https://pxweb.nso.gov.vn",
		metadata,
	).Scan(&sourceID)
	if err != nil {
		return 0, fmt.Errorf("upsert catalog source: %w", err)
	}

	return sourceID, nil
}

func upsertDataset(
	ctx context.Context,
	tx pgx.Tx,
	sourceID int64,
	domain string,
	dataset ValidationResult,
) (int64, error) {
	const query = `
		INSERT INTO catalog.datasets (
			source_id,
			source_database,
			source_table,
			title,
			domain,
			dimensions,
			metadata
		)
		VALUES (
			$1,
			$2,
			$3,
			$4,
			$5,
			$6::jsonb,
			$7::jsonb
		)
		ON CONFLICT (
			source_id,
			source_database,
			source_table
		)
		DO UPDATE SET
			title = EXCLUDED.title,
			domain = EXCLUDED.domain,
			dimensions = EXCLUDED.dimensions,
			metadata = EXCLUDED.metadata,
			is_active = true,
			updated_at = now()
		RETURNING id
	`

	dimensionsJSON, err := json.Marshal(dataset.Manifest.Dimensions)
	if err != nil {
		return 0, fmt.Errorf("encode dataset dimensions: %w", err)
	}

	metadataJSON, err := json.Marshal(
		map[string]any{
			"batch_count":      dataset.Manifest.BatchCount,
			"decoded_at":       dataset.Manifest.DecodedAt,
			"has_geography":    dataset.HasGeography,
			"reference_period": dataset.Manifest.ReferencePeriod,
		},
	)
	if err != nil {
		return 0, fmt.Errorf("encode dataset metadata: %w", err)
	}

	var datasetID int64

	err = tx.QueryRow(
		ctx,
		query,
		sourceID,
		dataset.Manifest.Database,
		dataset.Manifest.Table,
		dataset.Manifest.Title,
		domain,
		string(dimensionsJSON),
		string(metadataJSON),
	).Scan(&datasetID)
	if err != nil {
		return 0, fmt.Errorf("upsert catalog dataset: %w", err)
	}

	return datasetID, nil
}

func createImportRun(
	ctx context.Context,
	tx pgx.Tx,
	datasetID int64,
	dataset ValidationResult,
) (int64, bool, error) {
	const query = `
		INSERT INTO silver.import_runs (
			dataset_id,
			source_snapshot,
			source_manifest_path,
			source_manifest_sha256,
			source_metadata_sha256,
			output_path,
			output_sha256,
			expected_cells,
			row_count,
			include_nulls,
			status,
			metadata,
			started_at
		)
		VALUES (
			$1,
			$2,
			$3,
			$4,
			$5,
			$6,
			$7,
			$8,
			NULL,
			$9,
			'running',
			$10::jsonb,
			now()
		)
		ON CONFLICT (
			dataset_id,
			source_snapshot,
			output_sha256
		)
		DO NOTHING
		RETURNING id
	`

	metadataJSON, err := json.Marshal(
		map[string]any{
			"silver_manifest_path": dataset.ManifestPath,
			"silver_csv_path":      dataset.CSVPath,
			"decoded_at":           dataset.Manifest.DecodedAt,
			"validated_rows":       dataset.ActualRows,
			"reference_period":     dataset.Manifest.ReferencePeriod,
		},
	)
	if err != nil {
		return 0, false, fmt.Errorf(
			"encode import run metadata: %w",
			err,
		)
	}

	var importRunID int64

	err = tx.QueryRow(
		ctx,
		query,
		datasetID,
		dataset.Manifest.SourceSnapshot,
		dataset.Manifest.SourceManifest,
		dataset.Manifest.SourceManifestSHA,
		dataset.Manifest.SourceMetadataSHA,
		dataset.Manifest.Output,
		dataset.Manifest.OutputSHA256,
		dataset.Manifest.ExpectedCells,
		dataset.Manifest.IncludeNulls,
		string(metadataJSON),
	).Scan(&importRunID)

	if errors.Is(err, pgx.ErrNoRows) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, fmt.Errorf("create import run: %w", err)
	}

	return importRunID, true, nil
}

type existingImportRun struct {
	ID       int64
	Status   string
	RowCount *int64
}

func findExistingImportRun(
	ctx context.Context,
	tx pgx.Tx,
	datasetID int64,
	sourceSnapshot string,
	outputSHA256 string,
) (existingImportRun, error) {
	const query = `
		SELECT
			id,
			status,
			row_count
		FROM silver.import_runs
		WHERE dataset_id = $1
		  AND source_snapshot = $2
		  AND output_sha256 = $3
	`

	var run existingImportRun

	err := tx.QueryRow(
		ctx,
		query,
		datasetID,
		sourceSnapshot,
		outputSHA256,
	).Scan(
		&run.ID,
		&run.Status,
		&run.RowCount,
	)
	if err != nil {
		return existingImportRun{}, fmt.Errorf(
			"find existing import run: %w",
			err,
		)
	}

	return run, nil
}

func copyObservations(
	ctx context.Context,
	tx pgx.Tx,
	importRunID int64,
	datasetID int64,
	dataset ValidationResult,
) (int64, error) {
	file, err := os.Open(dataset.CSVPath)
	if err != nil {
		return 0, fmt.Errorf(
			"open observations CSV %q: %w",
			dataset.CSVPath,
			err,
		)
	}
	defer file.Close()

	reader := csv.NewReader(file)
	reader.ReuseRecord = true

	header, err := reader.Read()
	if err != nil {
		return 0, fmt.Errorf("read observations header: %w", err)
	}

	columns, err := buildColumnIndex(header)
	if err != nil {
		return 0, fmt.Errorf("index observations columns: %w", err)
	}

	csvLine := 1

	source := pgx.CopyFromFunc(
		func() ([]any, error) {
			record, readErr := reader.Read()
			if errors.Is(readErr, io.EOF) {
				return nil, nil
			}
			if readErr != nil {
				return nil, fmt.Errorf(
					"read CSV line %d: %w",
					csvLine+1,
					readErr,
				)
			}

			csvLine++

			row, err := observationCopyRow(
				record,
				columns,
				dataset.Manifest,
				importRunID,
				datasetID,
			)
			if err != nil {
				return nil, fmt.Errorf(
					"convert CSV line %d: %w",
					csvLine,
					err,
				)
			}

			return row, nil
		},
	)

	insertedRows, err := tx.CopyFrom(
		ctx,
		pgx.Identifier{"silver", "observations"},
		[]string{
			"import_run_id",
			"dataset_id",
			"indicator_id",
			"admin_area_id",
			"source_batch",
			"source_row_index",
			"period_code",
			"period_label",
			"period_year",
			"geo_code",
			"geo_name",
			"geo_level",
			"value",
			"status",
			"dimensions",
		},
		source,
	)
	if err != nil {
		return 0, fmt.Errorf("copy observations into PostgreSQL: %w", err)
	}

	return insertedRows, nil
}

func observationCopyRow(
	record []string,
	columns map[string]int,
	manifest Manifest,
	importRunID int64,
	datasetID int64,
) ([]any, error) {
	valueAt := func(column string) string {
		index, exists := columns[column]
		if !exists {
			return ""
		}

		return strings.TrimSpace(record[index])
	}

	sourceBatch, err := strconv.Atoi(valueAt("source_batch"))
	if err != nil {
		return nil, fmt.Errorf("parse source_batch: %w", err)
	}

	sourceRowIndex, err := strconv.ParseInt(
		valueAt("__index"),
		10,
		64,
	)
	if err != nil {
		return nil, fmt.Errorf("parse __index: %w", err)
	}

	dimensions := make(
		map[string]dimensionValue,
		len(manifest.Dimensions),
	)

	for _, dimension := range manifest.Dimensions {
		dimensions[dimension] = dimensionValue{
			Code:  valueAt(dimension + "__code"),
			Label: valueAt(dimension),
		}
	}

	dimensionsJSON, err := json.Marshal(dimensions)
	if err != nil {
		return nil, fmt.Errorf("encode dimensions: %w", err)
	}

	var periodCode any
	var periodLabel any
	var periodYear any

	if year, exists := dimensions["Năm"]; exists {
		periodCode = nullableText(year.Code)
		periodLabel = nullableText(year.Label)

		parsedYear, err := parsePeriodYear(year.Label)
		if err != nil {
			return nil, err
		}

		periodYear = parsedYear
	} else if manifest.ReferencePeriod != nil {
		reference := manifest.ReferencePeriod
		periodCode = strconv.Itoa(int(reference.Year))
		periodLabel = reference.Label
		periodYear = reference.Year
	}

	var geoCode any
	var geoName any

	for _, dimensionName := range manifest.Dimensions {
		if _, isGeography := geographyDimensionNames[dimensionName]; !isGeography {
			continue
		}

		geography := dimensions[dimensionName]
		geoCode = nullableText(geography.Code)
		geoName = nullableText(geography.Label)
		break
	}

	var numericValue any
	rawValue := valueAt("value")

	if rawValue != "" {
		var value pgtype.Numeric

		if err := value.ScanScientific(rawValue); err != nil {
			return nil, fmt.Errorf(
				"parse numeric value %q: %w",
				rawValue,
				err,
			)
		}

		numericValue = value
	}

	return []any{
		importRunID,
		datasetID,

		// Milestone 3 chưa seed indicator mapping.
		nil,

		// Milestone 3 chưa map địa danh thống kê cũ với GIS.
		nil,

		sourceBatch,
		sourceRowIndex,
		periodCode,
		periodLabel,
		periodYear,
		geoCode,
		geoName,

		// Có CẢ NƯỚC, vùng và tỉnh trong cùng dimension,
		// vì vậy chưa gán cứng geo_level = 1.
		nil,

		numericValue,
		nullableText(valueAt("status")),
		string(dimensionsJSON),
	}, nil
}

func parsePeriodYear(value string) (any, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil, nil
	}

	yearText := value
	if matches := qualifiedYearPattern.FindStringSubmatch(value); matches != nil {
		yearText = matches[1]
	}

	year, err := strconv.Atoi(yearText)
	if err != nil {
		// Dạng kỳ khác năm, ví dụ quý/tháng, không được ép thành năm.
		return nil, nil
	}

	if year < 1800 || year > 2200 {
		return nil, fmt.Errorf(
			"period year is outside supported range: %d",
			year,
		)
	}

	return int16(year), nil
}

func nullableText(value string) any {
	value = strings.TrimSpace(value)
	if value == "" {
		return nil
	}

	return value
}

func completeImportRun(
	ctx context.Context,
	tx pgx.Tx,
	importRunID int64,
	insertedRows int64,
) error {
	const query = `
		UPDATE silver.import_runs
		SET
			status = 'completed',
			row_count = $2,
			completed_at = now(),
			error_message = NULL
		WHERE id = $1
		  AND status = 'running'
	`

	commandTag, err := tx.Exec(
		ctx,
		query,
		importRunID,
		insertedRows,
	)
	if err != nil {
		return fmt.Errorf("complete import run: %w", err)
	}

	if commandTag.RowsAffected() != 1 {
		return fmt.Errorf(
			"complete import run affected %d rows, expected 1",
			commandTag.RowsAffected(),
		)
	}

	return nil
}
