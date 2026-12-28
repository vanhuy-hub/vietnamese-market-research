// Command import-danang-ward-income imports the published annual ward income
// figures into Catalog and Silver. build-gold materializes them separately.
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
	"strings"

	dbplatform "app/internal/platform/database"

	"github.com/jackc/pgx/v5"
	"github.com/joho/godotenv"
)

const (
	sourceCode = "danang_ubnd"
	sourceDB = "official_decisions"
	tableCode = "ward_income_6019_2026"
	boundary = "vn_admin_2025_34"
	indicatorCode = "income_per_capita_annual"
	indicatorName = "Thu nhập bình quân đầu người"
	unit = "triệu đồng/người/năm"
	document = "6019/QĐ-UBND"
	sourceURL = "https://danang.gov.vn/web/dng/-/cong-bo-ket-qua-thu-nhap-binh-quan-dau-nguoi-nam-2026-cua-93-xa-phuong"
	periodYear = 2026
	rowCount = 93
)

var wardCodePattern = regexp.MustCompile(`^[0-9]{5}$`)
var hashPattern = regexp.MustCompile(`^[a-f0-9]{64}$`)

type observation struct {
	WardCode string `json:"ward_code"`
	WardName string `json:"ward_name"`
	IndicatorCode string `json:"indicator_code"`
	PeriodYear int16 `json:"period_year"`
	Value *json.Number `json:"value"`
	Unit string `json:"unit"`
	SourceDocument string `json:"source_document"`
}

type manifest struct {
	ObservationsFile string `json:"observations_file"`
	SHA256 string `json:"sha256"`
	SourceDocument string `json:"source_document"`
	SourceURL string `json:"source_url"`
	PeriodYear int16 `json:"period_year"`
	RowCount int `json:"row_count"`
	SourceSHA256 string `json:"source_sha256"`
	BoundaryCode string `json:"boundary_code"`
	SourceDate string `json:"source_date"`
}

func sha(data []byte) string { return fmt.Sprintf("%x", sha256.Sum256(data)) }

func main() {
	in := flag.String("input-dir", filepath.Join("data", "danang-ward-income"), "thư mục chứa observations.json và manifest.json")
	apply := flag.Bool("apply", false, "ghi dữ liệu Catalog/Silver; mặc định chỉ kiểm tra")
	flag.Parse()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	if err := run(ctx, *in, *apply); err != nil {
		fmt.Fprintln(os.Stderr, "Import thất bại:", err)
		os.Exit(1)
	}
}

func readArtifact(in string) (manifest, []observation, []byte, []byte, error) {
	var m manifest
	var items []observation
	mb,err:=os.ReadFile(filepath.Join(in,"manifest.json"))
	if err!=nil {return m,nil,nil,nil,err}
	if err=json.Unmarshal(mb,&m);err!=nil{return m,nil,nil,nil,fmt.Errorf("manifest: %w",err)}
	if m.ObservationsFile!="observations.json" || m.SourceDocument!=document || m.SourceURL!=sourceURL || m.PeriodYear!=periodYear || m.RowCount!=rowCount || !hashPattern.MatchString(m.SHA256) {
		return m,nil,nil,nil,errors.New("manifest không khớp hồ sơ Quyết định 6019/QĐ-UBND")
	}
	if m.SourceSHA256!="" && !hashPattern.MatchString(m.SourceSHA256) {return m,nil,nil,nil,errors.New("SHA256 PDF không hợp lệ")}
	if m.BoundaryCode!="" && m.BoundaryCode!=boundary {return m,nil,nil,nil,errors.New("sai bộ địa giới")}
	if m.SourceDate!="" && m.SourceDate!="2026-12-23" {return m,nil,nil,nil,errors.New("sai ngày quyết định")}
	db,err:=os.ReadFile(filepath.Join(in,m.ObservationsFile))
	if err!=nil{return m,nil,nil,nil,err}
	if sha(db)!=m.SHA256{return m,nil,nil,nil,errors.New("SHA256 observations.json không khớp manifest")}
	if err=json.Unmarshal(db,&items);err!=nil{return m,nil,nil,nil,fmt.Errorf("observations: %w",err)}
	if len(items)!=rowCount{return m,nil,nil,nil,fmt.Errorf("cần %d bản ghi; nhận %d",rowCount,len(items))}
	seen:=make(map[string]bool,len(items))
	for _,r:=range items {
		if !wardCodePattern.MatchString(r.WardCode) || r.WardCode=="20333" || strings.TrimSpace(r.WardName)=="" || r.IndicatorCode!=indicatorCode || r.PeriodYear!=periodYear || r.Unit!=unit || r.SourceDocument!=document || r.Value==nil {
			return m,nil,nil,nil,fmt.Errorf("bản ghi không đúng hợp đồng: %q",r.WardCode)
		}
		if seen[r.WardCode]{return m,nil,nil,nil,fmt.Errorf("trùng mã %s",r.WardCode)}
		seen[r.WardCode]=true
		n,e:=r.Value.Float64()
		if e!=nil || n<=0 || math.IsNaN(n) || math.IsInf(n,0){return m,nil,nil,nil,fmt.Errorf("giá trị không hợp lệ tại %s",r.WardCode)}
	}
	return m,items,mb,db,nil
}

// All 93 wards must match the post-merger Đà Nẵng geography. The special
// administrative unit Hoàng Sa is outside the published table, not zero.
func getAreas(ctx context.Context,tx pgx.Tx)(map[string]int64,int64,error){
	rows,err:=tx.Query(ctx,`
		SELECT a.code,a.id,b.id
		FROM gis.admin_areas a
		JOIN gis.admin_areas p ON p.id=a.parent_id AND p.boundary_set_id=a.boundary_set_id
		JOIN gis.boundary_sets b ON b.id=a.boundary_set_id
		WHERE a.admin_level=3 AND p.admin_level=1 AND p.code='48' AND b.code=$1
		ORDER BY a.code
	`,boundary)
	if err!=nil{return nil,0,err}
	defer rows.Close()
	areas:=make(map[string]int64)
	var boundaryID int64
	for rows.Next(){
		var code string
		var id,bid int64
		if err:=rows.Scan(&code,&id,&bid);err!=nil{return nil,0,err}
		if boundaryID!=0 && boundaryID!=bid{return nil,0,errors.New("địa bàn không cùng bộ địa giới")}
		boundaryID=bid
		if _,ok:=areas[code];ok{return nil,0,fmt.Errorf("DB trùng mã %s",code)}
		areas[code]=id
	}
	if err:=rows.Err();err!=nil{return nil,0,err}
	if len(areas)!=rowCount+1 || areas["20333"]==0{return nil,0,fmt.Errorf("DB phải có 94 địa bàn gồm Hoàng Sa, hiện có %d",len(areas))}
	delete(areas,"20333")
	return areas,boundaryID,nil
}

func run(ctx context.Context,in string,apply bool)error{
	m,items,mb,db,err:=readArtifact(in)
	if err!=nil{return err}
	if err:=godotenv.Load();err!=nil&&!errors.Is(err,os.ErrNotExist){return errors.New("không đọc được .env")}
	dsn:=strings.TrimSpace(os.Getenv("DATABASE_URL"))
	if dsn==""{return errors.New("thiếu DATABASE_URL; chạy từ backend")}
	pool,err:=dbplatform.NewPostgrePool(ctx,dsn)
	if err!=nil{return errors.New("không kết nối được PostgreSQL; kiểm tra DATABASE_URL")}
	defer pool.Close()
	opts:=pgx.TxOptions{}
	if !apply{opts.AccessMode=pgx.ReadOnly}
	tx,err:=pool.BeginTx(ctx,opts)
	if err!=nil{return err}
	defer tx.Rollback(context.Background())
	areas,boundaryID,err:=getAreas(ctx,tx)
	if err!=nil{return err}
	for _,r:=range items{if areas[r.WardCode]==0{return fmt.Errorf("DB thiếu mã xã/phường %s",r.WardCode)}}
	if !apply{
		fmt.Printf("Dry-run: %d mã khớp; %d observations năm %d, đơn vị %s. Hoàng Sa không có số liệu. Không ghi DB.\n",len(areas),len(items),periodYear,unit)
		return nil
	}
	datasetID,err:=ensureCatalog(ctx,tx,boundaryID)
	if err!=nil{return err}
	// The catalog dataset upsert takes a row lock. Only one version of this
	// exact published decision is admitted, preventing two annual facts from
	// competing when a file is unexpectedly regenerated/modified.
	var existingHash,existingStatus string
	var existingRows int64
	err=tx.QueryRow(ctx,`
		SELECT output_sha256,status,COALESCE(row_count,0)
		FROM silver.import_runs WHERE dataset_id=$1
		ORDER BY id LIMIT 1
	`,datasetID).Scan(&existingHash,&existingStatus,&existingRows)
	if err==nil{
		if existingHash!=m.SHA256 || existingStatus!="completed" || existingRows!=rowCount{
			return errors.New("đã có phiên bản khác/chưa hoàn tất của quyết định; cần kiểm tra và xử lý điều chỉnh riêng, không tạo số liệu trùng")
		}
		fmt.Println("Bản công bố với cùng nội dung đã có trong Silver. Không ghi thêm. Có thể chạy lại build-gold.")
		return nil
	}
	if !errors.Is(err,pgx.ErrNoRows){return err}
	metadata,err:=json.Marshal(map[string]any{
		"source_document":document,"source_date":"2026-12-23","source_url":sourceURL,
		"source_sha256":m.SourceSHA256,"period_year":periodYear,"period_basis":"annual_statistical",
		"boundary_code":boundary,"excluded_unit":"20333","publication_note":"Số liệu công bố tại Quyết định 6019/QĐ-UBND",
	})
	if err!=nil{return err}
	var runID int64
	err=tx.QueryRow(ctx,`
		INSERT INTO silver.import_runs (dataset_id,source_snapshot,source_manifest_path,source_manifest_sha256,output_path,output_sha256,expected_cells,row_count,status,metadata,started_at,completed_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$7,'completed',$8::jsonb,now(),now()) RETURNING id
	`,datasetID,document+":2026",filepath.Join(in,"manifest.json"),sha(mb),filepath.Join(in,m.ObservationsFile),sha(db),len(items),string(metadata)).Scan(&runID)
	if err!=nil{return fmt.Errorf("tạo import run: %w",err)}
	batch:=&pgx.Batch{}
	for i,r:=range items{
		batch.Queue(`
			INSERT INTO silver.observations
				(import_run_id,dataset_id,admin_area_id,source_batch,source_row_index,period_code,period_label,period_year,geo_code,geo_name,geo_level,value,dimensions)
			VALUES ($1,$2,$3,1,$4,'2026','2026',2026,$5,$6,3,$7::text::numeric,jsonb_build_object('metric',$8::text))
		`,runID,datasetID,areas[r.WardCode],i,r.WardCode,r.WardName,r.Value.String(),indicatorCode)
	}
	if err=tx.SendBatch(ctx,batch).Close();err!=nil{return fmt.Errorf("ghi Silver: %w",err)}
	if err=tx.Commit(ctx);err!=nil{return err}
	fmt.Printf("Đã nạp %d observations năm %d, run=%d. Chạy build-gold để công bố Gold.\n",len(items),periodYear,runID)
	return nil
}

func ensureCatalog(ctx context.Context,tx pgx.Tx,boundaryID int64)(int64,error){
	var sourceID,datasetID,indicatorID int64
	err:=tx.QueryRow(ctx,`
		INSERT INTO catalog.sources(code,name,publisher,base_url)
		VALUES ($1,'UBND thành phố Đà Nẵng','UBND thành phố Đà Nẵng',$2)
		ON CONFLICT(code) DO UPDATE SET code=EXCLUDED.code RETURNING id
	`,sourceCode,"https://danang.gov.vn/").Scan(&sourceID)
	if err!=nil{return 0,err}
	err=tx.QueryRow(ctx,`
		INSERT INTO catalog.datasets(source_id,source_database,source_table,title,domain,dimensions,metadata,geography_boundary_set_id)
		VALUES ($1,$2,$3,'Quyết định 6019/QĐ-UBND ngày 23/12/2026 - Thu nhập bình quân đầu người','population_labor',
			'["metric"]'::jsonb,jsonb_build_object('source_document',$4::text,'source_url',$5::text),$6)
		ON CONFLICT(source_id,source_database,source_table) DO UPDATE SET source_table=EXCLUDED.source_table RETURNING id
	`,sourceID,sourceDB,tableCode,document,sourceURL,boundaryID).Scan(&datasetID)
	if err!=nil{return 0,err}
	var actualUnit string
	err=tx.QueryRow(ctx,`
		INSERT INTO catalog.indicators(code,name,domain,default_unit,description)
		VALUES ($1,$2,'population_labor',$3,'Thu nhập bình quân đầu người trong một năm; không phải GRDP bình quân đầu người')
		ON CONFLICT(code) DO UPDATE SET code=EXCLUDED.code RETURNING id,COALESCE(default_unit,'')
	`,indicatorCode,indicatorName,unit).Scan(&indicatorID,&actualUnit)
	if err!=nil{return 0,err}
	if actualUnit!=unit{return 0,fmt.Errorf("đơn vị catalog %q không khớp %q",actualUnit,unit)}
	_,err=tx.Exec(ctx,`
		INSERT INTO catalog.indicator_aliases(indicator_id,alias,normalized_alias)
		SELECT $1,term,btrim(regexp_replace(public.unaccent(lower(term)), '[^a-z0-9]+', ' ', 'g'))
		FROM unnest($2::text[]) AS x(term)
		ON CONFLICT(indicator_id,normalized_alias) DO NOTHING
	`,indicatorID,[]string{"thu nhập bình quân đầu người","thu nhập bình quân đầu người/năm","thu nhập đầu người","thu nhập người dân","thu nhập bình quân năm"})
	if err!=nil{return 0,err}
	_,err=tx.Exec(ctx,`
		INSERT INTO catalog.dataset_indicators(dataset_id,indicator_id,selector,source_unit)
		VALUES($1,$2,jsonb_build_object('metric',$3::text),$4)
		ON CONFLICT(dataset_id,indicator_id) DO NOTHING
	`,datasetID,indicatorID,indicatorCode,unit)
	if err!=nil{return 0,err}
	// Verify an existing mapping has not drifted, before admitting any facts.
	var valid bool
	err=tx.QueryRow(ctx,`
		SELECT selector=jsonb_build_object('metric',$3::text) AND source_unit=$4 AND scale_factor=1
		FROM catalog.dataset_indicators WHERE dataset_id=$1 AND indicator_id=$2
	`,datasetID,indicatorID,indicatorCode,unit).Scan(&valid)
	if err!=nil{return 0,err}
	if !valid{return 0,errors.New("mapping chỉ tiêu khác hợp đồng")}
	return datasetID,nil
}


