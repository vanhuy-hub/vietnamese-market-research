# craweb

`craweb` là pipeline lấy dữ liệu PXWeb cho nền tảng nghiên cứu thị trường Việt Nam.

Phiên bản đầu tập trung vào:

- khám phá danh sách database và table;
- tải metadata và dimensions;
- lập kế hoạch POST theo giới hạn số ô;
- tải raw response có manifest và checksum để kiểm tra phiên bản;
- chưa đưa dữ liệu định lượng vào vector database.

## Cấu trúc

```text
src/craweb/
├── client.py          # PXWeb HTTP client, retry và rate limit
├── config.py          # cấu hình qua environment variables
├── discovery.py       # crawl database/table/metadata catalog
├── models.py          # data contracts
├── query_planner.py   # chia request dưới giới hạn cells
├── storage.py         # atomic raw snapshot storage
└── cli.py             # command-line interface
```

## Cài đặt

PowerShell:

```powershell
py -3.14 -m venv .venv
.\.venv\Scripts\Activate.ps1
python -m pip install -e .
```

Các lệnh PXWeb chủ yếu dùng Python standard library. Pipeline raster CHIRPS cài
thêm `rasterio`, `exactextract`, `numpy` và `psycopg` từ `pyproject.toml`.

## Lệnh chính

Khám phá database và table:

```powershell
craweb catalog
```

Chỉ lấy một database:

```powershell
craweb catalog --database "Dân số và lao động"
```

Lấy cả metadata của từng table:

```powershell
craweb catalog --database "Dân số và lao động" --with-metadata
```

Xem metadata một bảng:

```powershell
craweb metadata "Dân số và lao động" "V02.01.px"
```

Lập kế hoạch batch mà chưa tải dữ liệu:

```powershell
craweb plan "Dân số và lao động" "V02.01.px" --max-cells 50000
```

Tải toàn bộ table qua form export của giao diện PXWeb:

```powershell
craweb fetch "Dân số và lao động" "V02.01.px" --transport webform --format json-stat
```

`webform` là transport mặc định. Nó giữ session cookie, đọc các trường ASP.NET
`__VIEWSTATE`/`__EVENTVALIDATION`, chọn dimension và tải JSON-stat giống thao tác
trên giao diện. Có thể dùng `--transport api` nếu NSO mở lại API POST.

> PXWeb NSO có thể áp dụng WAF/rate-limit cho POST. Hãy xác minh payload và headers qua DevTools trước khi chạy tải hàng loạt. Không tăng concurrency trước khi có sự cho phép của nguồn.

## Trạng thái kiểm tra endpoint

Ngày 13/11/2026, smoke test trực tiếp cho thấy:

- `GET /api/v1/vi` hoạt động;
- GET danh sách bảng và metadata của `Dân số và lao động/V02.01.px` hoạt động;
- metadata bảng mẫu có 3.150 ô và được planner xếp thành một batch;
- `POST` API cùng endpoint trả `404 Not Found` từ IIS, kể cả truy vấn tối giản một ô và `Content-Type: application/json`;
- export qua WebForms đã tải thành công bảng `V02.01.px` gồm 3.150 giá trị JSON-stat.

Vì vậy `catalog`, `metadata`, `plan` và `fetch --transport webform` đã được xác
minh với server thật. Crawler ghi lỗi từng database vào `manifest.json` và tiếp
tục với database khác; hãy luôn đọc trường `errors` sau mỗi lần chạy catalog.

## Chạy test

```powershell
python -m unittest discover -s tests -v
```

## Dữ liệu đầu ra

```text
data/raw/pxweb/
├── catalog/
├── metadata/
└── data/
```

Mỗi lần fetch tạo thư mục snapshot mới có `manifest.json`, query payload và raw response. Raw snapshot không bị ghi đè.

## Pipeline lượng mưa năm CHIRPS

Đặt đúng 6 file annual Final vào `data/chirps/`:

```text
chirps-v3.0.2020.tif
chirps-v3.0.2021.tif
...
chirps-v3.0.2025.tif
```

File tháng như `chirps-v3.0.2025.01.cog` được chủ động bỏ qua. Pipeline lấy
polygon từ boundary set `vn_admin_2025_34`, cắt raster về Việt Nam, tính lượng
mưa trung bình có trọng số diện tích cho từng tỉnh và tạo Silver artifact có
checksum.

```powershell
$env:DATABASE_URL = "postgres://..."
python scripts/process_chirps_annual.py --validate-only
python scripts/process_chirps_annual.py
```

Lệnh thứ hai in ra thư mục snapshot, ví dụ
`data/silver/chirps/20261206T120000Z`. Kiểm tra rồi nạp vào PostgreSQL:

```powershell
Set-Location ..\backend
go run ./cmd/import-chirps --artifact ..\crawl\data\silver\chirps\20261206T120000Z --dry-run
go run ./cmd/import-chirps --artifact ..\crawl\data\silver\chirps\20261206T120000Z
go run ./cmd/seed-indicators
go run ./cmd/build-gold --source chc_chirps_v3 --database "CHIRPS v3" --table annual_global_final
```

Kết quả dự kiến là 204 observation Silver và 204 indicator value Gold cho
6 năm × 34 tỉnh. Mỗi lần nhập kiểm tra lại checksum, ID/mã/tên tỉnh và số dòng
theo từng năm trước khi ghi database.

## Pipeline đất SoilGrids tầng 0–5 cm

Với năm raster `phh2o`, `cec`, `sand`, `silt`, `soc`, chạy pipeline từ thư mục
`crawl` để tạo Silver artifact 170 dòng (5 thuộc tính × 34 tỉnh):

```powershell
$env:PYTHONPATH = "src"
python scripts\process_soilgrids_topsoil.py `
  --input-dir data\soilgrids\raw `
  --boundary-file data\silver\chirps\20261206T163209Z\boundaries.geojson `
  --properties phh2o,cec,sand,silt,soc `
  --depths 0-5cm
```

Lệnh Python chỉ tạo file Silver, không cần kết nối PostgreSQL. Sau khi lệnh in
ra thư mục snapshot, kiểm tra và nhập từ thư mục `backend`:

```powershell
Set-Location ..\backend
$artifact = "..\crawl\data\silver\soilgrids\<snapshot>"

go run ./cmd/import-soilgrids --artifact $artifact --dry-run
go run ./cmd/import-soilgrids --artifact $artifact
go run ./cmd/seed-indicators
go run ./cmd/build-gold `
  --source isric_soilgrids `
  --database "SoilGrids 2.0" `
  --table soil_0_5cm_mean_1000m
```

`import-soilgrids` xác minh checksum, đủ 34 tỉnh cho từng thuộc tính và resolve
`geo_code` sang `gis.admin_areas` trước khi ghi `silver.observations`. Chạy lại
cùng snapshot là idempotent và sẽ báo `skipped`. Dữ liệu đất là snapshot tĩnh
nên các trường kỳ/năm được để `NULL`; độ sâu `0-5cm` được giữ trong dimensions.

## Giải mã JSON-stat

Chuyển raw JSON-stat thành các hàng phẳng để nạp database hoặc xuất CSV:

```python
from craweb.jsonstat_decoder import decode_file, write_csv

input_path = "data/raw/pxweb/data/dan-so-va-lao-dong/v02-01-px/20261113T213302+0700/batch_00001.json"

for row in decode_file(input_path):
    print(row)
    break

write_csv(input_path, "data/silver/v02-01.csv")
```

Một hàng kết quả có dạng:

```python
{
    "Địa phương__code": "0",
    "Địa phương": "CẢ NƯỚC",
    "Năm__code": "0",
    "Năm": "2011",
    "Chỉ tiêu__code": "0",
    "Chỉ tiêu": "Diện tích(Km2)(*)",
    "value": 330957.6,
}
```

