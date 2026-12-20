// Command import-danang-population nạp dân số và mật độ cấp xã Đà Nẵng.
//
// Input: ward_population.json + manifest.json do extractor tạo, DATABASE_URL
// từ môi trường hoặc backend/.env. Output: Catalog + Silver; build-gold chạy riêng.
// Kiểm tra 94 mã cùng bộ địa giới rồi ghi trong một transaction. Cùng bản chụp
// và cùng nội dung không sinh dòng trùng. Năm trích xuất không phải kỳ thống kê.
// Dùng thư viện chuẩn, pgx/godotenv và gói database hiện có của backend.
package main

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"math"
	"os"
	"os/signal"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	dbplatform "app/internal/platform/database"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

const (
	sourceCode = "danang_public_map"
	sourceDB   = "public_map"
	tableCode  = "ward_population_snapshot"
	boundary   = "vn_admin_2025_34"
	sourcePage = "https://bando.danang.gov.vn/"
)

var (
	codePattern = regexp.MustCompile(`^[0-9]{5}$`)
	hashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)
)

type record struct {
	Code          string       `json:"ward_code"`
	City          string       `json:"city_code"`
	Name          string       `json:"ward_name"`
	Status        string       `json:"status"`
	Population    *json.Number `json:"population"`
	PopulationRaw *json.Number `json:"population_raw"`
	Density       *json.Number `json:"density_people_per_km2"`
	DensityRaw    *json.Number `json:"density_raw"`
}

type SourceManifest struct {
	Page        string `json:"source_page"`
	BundleURL   string `json:"bundle_url"`
	Hash        string `json:"source_sha256"`
	ProcessedAt string `json:"processed_at_utc"`
}

type metric struct {
	code, name, unit, field string
	value, raw              *json.Number
}

func (r record) metrics() []metric {
	return []metric{
		{"danang_map_ward_population", "Dân số cấp xã theo bản đồ Đà Nẵng", "người", "population", r.Population, r.PopulationRaw},
		{"danang_map_ward_population_density", "Mật độ dân số cấp xã theo bản đồ Đà Nẵng", "người/km²", "density_people_per_km2", r.Density, r.DensityRaw},
	}
}

func (r record) validate() error {
	switch {
	case r.City != "48" || !codePattern.MatchString(r.Code) || strings.TrimSpace(r.Name) == "":
		return fmt.Errorf("mã, tên hoặc mã thành phố không hợp lệ: %q", r.Code)
	case r.Code == "20333":
		if r.Population != nil || r.Density != nil || r.Status != "zero_unverified" {
			return errors.New("Hoàng Sa phải giữ giá trị sử dụng NULL và cờ chưa xác minh")
		}
		return nil
	case r.Population == nil || r.Density == nil || r.Status != "as_reported":
		return fmt.Errorf("thiếu giá trị hoặc sai trạng thái tại %s", r.Code)
	}
	n, errN := r.Population.Int64()
	d, errD := r.Density.Float64()
	if errN != nil || errD != nil || n <= 0 || d <= 0 || math.IsNaN(d) || math.IsInf(d, 0) {
		return fmt.Errorf("dân số hoặc mật độ không hợp lệ tại %s", r.Code)
	}
	return nil
}

func numberText(n *json.Number) any {
	if n == nil {
		return nil
	}
	return n.String()
}

func sha(b []byte) string { return fmt.Sprintf("%x", sha256.Sum256(b)) }

func main() {
	in := flag.String("input-dir", filepath.Join("data", "danang-population-staging"), "thư mục chứa JSON")
	apply := flag.Bool("apply", false, "ghi Catalog và Silver; mặc định chỉ kiểm tra")
	flag.Parse()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *in, *apply); err != nil {
		fmt.Fprintln(os.Stderr, "Import thất bại:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, in string, apply bool) error {
	mp := filepath.Join(in, "manifest.json")
	dp := filepath.Join(in, "ward_population.json")
	mb, err := os.ReadFile(mp)
	if err != nil {
		return err
	}
	db, err := os.ReadFile(dp)
	if err != nil {
		return err
	}

	var mf SourceManifest
	var wards []record
	if err := json.Unmarshal(mb, &mf); err != nil {
		return fmt.Errorf("manifest: %w", err)
	}
	if err := json.Unmarshal(db, &wards); err != nil {
		return fmt.Errorf("dữ liệu: %w", err)
	}
	captured, err := time.Parse(time.RFC3339Nano, mf.ProcessedAt)
	if err != nil || mf.Page != sourcePage || !hashPattern.MatchString(mf.Hash) {
		return errors.New("manifest sai URL nguồn, hash hoặc ngày trích xuất")
	}
	year := captured.UTC().Year()
	if len(wards) != 94 {
		return fmt.Errorf("cần đúng 94 dòng, thấy %d", len(wards))
	}
	sort.Slice(wards, func(i, j int) bool { return wards[i].Code < wards[j].Code })
	for i, r := range wards {
		if err := r.validate(); err != nil {
			return err
		}
		if i > 0 && wards[i-1].Code == r.Code {
			return fmt.Errorf("trùng mã %s", r.Code)
		}
	}

	if err := godotenv.Load(); err != nil && !errors.Is(err, os.ErrNotExist) {
		return errors.New("không đọc được .env")
	}
	dsn := strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn == "" {
		return errors.New("thiếu DATABASE_URL; hãy chạy từ thư mục backend")
	}
	pool, err := dbplatform.NewPostgrePool(ctx, dsn)
	if err != nil {
		return errors.New("không kết nối được PostgreSQL; kiểm tra DATABASE_URL")
	}
	defer pool.Close()

	opts := pgx.TxOptions{}
	if !apply {
		opts.AccessMode = pgx.ReadOnly
	}
	tx, err := pool.BeginTx(ctx, opts)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.Background())

	areas, err := getAreas(ctx, tx)
	if err != nil {
		return err
	}
	if len(areas) != len(wards) {
		return fmt.Errorf("DB có %d địa bàn Đà Nẵng trong %s, file có %d", len(areas), boundary, len(wards))
	}
	for _, r := range wards {
		if _, ok := areas[r.Code]; !ok {
			return fmt.Errorf("DB không có mã %s trong Đà Nẵng / %s", r.Code, boundary)
		}
	}
	if !apply {
		fmt.Printf("Dry-run: %d mã khớp; %d observation dự kiến; snapshot_year=%d. Không ghi DB.\n", len(areas), len(wards)*2, year)
		return nil
	}

	datasetID, err := ensureCatalog(ctx, tx)
	if err != nil {
		return err
	}
	metadata, err := json.Marshal(map[string]any{
		"snapshot_year": year, "period_basis": "capture_date", "reference_date": nil,
		"processed_at_utc": mf.ProcessedAt, "source_page": mf.Page,
		"bundle_url": mf.BundleURL, "source_sha256": mf.Hash, "boundary_code": boundary,
	})
	if err != nil {
		return err
	}
	var runID int64
	err = tx.QueryRow(ctx, `
        INSERT INTO silver.import_runs (
            dataset_id, source_snapshot, source_manifest_path, source_manifest_sha256,
            output_path, output_sha256, expected_cells, row_count, status, metadata,
            started_at, completed_at
        )
        VALUES ($1,$2,$3,$4,$5,$6,$7,$7,'completed',$8::jsonb,now(),now())
        ON CONFLICT (dataset_id, source_snapshot, output_sha256) DO NOTHING
        RETURNING id
    `, datasetID, fmt.Sprintf("%d:%s", year, mf.Hash), mp, sha(mb), dp, sha(db), len(wards)*2, string(metadata)).Scan(&runID)
	if errors.Is(err, pgx.ErrNoRows) {
		fmt.Println("Cùng bản chụp và nội dung đã có trong Silver. Không ghi thêm.")
		return nil
	}
	if err != nil {
		return fmt.Errorf("tạo import run: %w", err)
	}

	label := captured.UTC().Format("Bản chụp 02/01/2006; chưa rõ kỳ thống kê")
	batch := &pgx.Batch{}
	for i, r := range wards {
		for j, m := range r.metrics() {
			dims, err := json.Marshal(map[string]any{
				"metric": m.field, "snapshot_year": year, "period_basis": "capture_date",
				"quality_status": r.Status, "raw_value": numberText(m.raw),
			})
			if err != nil {
				return err
			}
			var status any
			if m.value == nil {
				status = "missing"
			}
			batch.Queue(`
                INSERT INTO silver.observations (
                    import_run_id,dataset_id,admin_area_id,source_batch,source_row_index,
                    period_label,geo_code,geo_name,geo_level,value,status,dimensions
                )
                VALUES ($1,$2,$3,1,$4,$5,$6,$7,3,$8::text::numeric,$9,$10::jsonb)
            `, runID, datasetID, areas[r.Code], i*2+j, label, r.Code, r.Name, numberText(m.value), status, string(dims))
		}
	}
	if err := tx.SendBatch(ctx, batch).Close(); err != nil {
		return fmt.Errorf("ghi Silver: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	fmt.Printf("Đã ghi Silver: run=%d; observations=%d; snapshot_year=%d.\n", runID, len(wards)*2, year)
	return nil
}

func getAreas(ctx context.Context, tx pgx.Tx) (map[string]int64, error) {
	rows, err := tx.Query(ctx, `
        SELECT a.code, a.id
        FROM gis.admin_areas a
        JOIN gis.admin_areas p ON p.id = a.parent_id AND p.boundary_set_id = a.boundary_set_id
        JOIN gis.boundary_sets b ON b.id = a.boundary_set_id
        WHERE a.admin_level = 3 AND p.admin_level = 1 AND p.code = '48' AND b.code = $1
    `, boundary)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	areas := make(map[string]int64)
	for rows.Next() {
		var code string
		var id int64
		if err := rows.Scan(&code, &id); err != nil {
			return nil, err
		}
		areas[code] = id
	}
	return areas, rows.Err()
}

func ensureCatalog(ctx context.Context, tx pgx.Tx) (int64, error) {
	var sourceID, datasetID int64
	err := tx.QueryRow(ctx, `
        INSERT INTO catalog.sources (code,name,publisher,base_url)
        VALUES ($1,'Bản đồ Đà Nẵng','Cổng bản đồ Đà Nẵng',$2)
        ON CONFLICT (code) DO UPDATE SET code=EXCLUDED.code
        RETURNING id
    `, sourceCode, sourcePage).Scan(&sourceID)
	if err != nil {
		return 0, fmt.Errorf("đăng ký nguồn: %w", err)
	}

	err = tx.QueryRow(ctx, `
        INSERT INTO catalog.datasets (source_id,source_database,source_table,title,domain,dimensions)
        VALUES ($1,$2,$3,'Dân số cấp xã theo bản đồ Đà Nẵng','population_labor','["metric","snapshot_year"]'::jsonb)
        ON CONFLICT (source_id,source_database,source_table)
        DO UPDATE SET source_table=EXCLUDED.source_table
        RETURNING id
    `, sourceID, sourceDB, tableCode).Scan(&datasetID)
	if err != nil {
		return 0, fmt.Errorf("đăng ký dataset: %w", err)
	}

	for _, m := range (record{}).metrics() {
		var indicatorID int64
		err := tx.QueryRow(ctx, `
            INSERT INTO catalog.indicators (code,name,domain,default_unit,description)
            VALUES ($1,$2,'population_labor',$3,'Số liệu từ bản chụp, chưa rõ kỳ thống kê')
            ON CONFLICT (code) DO UPDATE SET code=EXCLUDED.code
            RETURNING id
        `, m.code, m.name, m.unit).Scan(&indicatorID)
		if err != nil {
			return 0, fmt.Errorf("đăng ký chỉ tiêu %s: %w", m.code, err)
		}
		_, err = tx.Exec(ctx, `
            INSERT INTO catalog.dataset_indicators (dataset_id,indicator_id,selector,source_unit)
            VALUES ($1,$2,jsonb_build_object('metric',$3::text),$4)
            ON CONFLICT (dataset_id,indicator_id) DO NOTHING
        `, datasetID, indicatorID, m.field, m.unit)
		if err != nil {
			return 0, fmt.Errorf("mapping chỉ tiêu %s: %w", m.code, err)
		}
	}
	return datasetID, nil
}
