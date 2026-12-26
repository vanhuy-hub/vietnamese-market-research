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

Một số database như `Thương mại` có trên giao diện nhưng không xuất hiện trong
REST catalog. Với nhóm này, dùng target-file và đọc cả metadata qua WebForms:

```powershell
python scripts\crawl_full.py `
  --target-file config\pxweb_trade_targets.json `
  --metadata-transport webform `
  --transport webform `
  --format json-stat `
  --dry-run

python scripts\crawl_full.py `
  --target-file config\pxweb_trade_targets.json `
  --metadata-transport webform `
  --transport webform `
  --format json-stat
```

Target-file là danh sách đã review, không phải kết quả discovery. Crawler vẫn
giữ rate limit, metadata hash, manifest và cơ chế resume như full crawl API.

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
mưa trung bình có trọng số diện tích cho từng địa giới và tạo Silver artifact
có checksum. Pipeline hỗ trợ `admin_level=1` (34 tỉnh) và `admin_level=3`
(3.321 xã/phường sau sáp nhập).

```powershell
$env:DATABASE_URL = "postgres://..."
python scripts/process_chirps_annual.py --validate-only
python scripts/process_chirps_annual.py
```

Các CLI crawl tự nạp `crawl/.env`; vì vậy không cần gán lại `DATABASE_URL` nếu
biến đã có trong file này. Giá trị được gán trực tiếp trong terminal được ưu tiên
hơn `.env`, và `--database-url` vẫn là tùy chọn ghi đè rõ ràng cho riêng lệnh
CHIRPS.

Để tạo dữ liệu cấp xã/phường, thêm `--admin-level 3`. Số khu vực mặc định được
suy ra là 3.321; có thể truyền `--expected-areas` nếu dùng boundary set khác:

```powershell
$env:PYTHONPATH = "src"
python scripts/process_chirps_annual.py `
  --admin-level 3 `
  --years 2020-2025 `
  --validate-only

python scripts/process_chirps_annual.py `
  --admin-level 3 `
  --years 2020-2025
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

Kết quả cấp tỉnh là 204 observation Silver; kết quả cấp xã là 19.926 observation
(6 năm × 3.321 xã/phường). Importer kiểm tra checksum, `admin_level`, ID/mã/tên
địa giới và số dòng theo từng năm trước khi ghi database. Hai cấp dùng chung
indicator `annual_precipitation`, vì vậy lệnh `build-gold` hiện tại không đổi.

CHIRPS có độ phân giải khoảng 0,05 độ. Giá trị cấp xã là ước lượng zonal từ lưới
này; các xã nhỏ liền kề có thể cùng sử dụng một phần các ô raster nguồn. Không
nên diễn giải dữ liệu như số đo trực tiếp tại từng xã. Xã đảo không giao ô hợp
lệ vẫn có observation để giữ đủ ma trận địa giới × năm, nhưng `value` là NULL và
`status=no_coverage`; pipeline không thay giá trị thiếu bằng 0.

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

Để tính cho 3.321 xã/phường, dùng `boundaries.geojson` của artifact CHIRPS cấp
xã và thêm `--admin-level 3`. Với năm thuộc tính 0–5 cm, kết quả là 16.605 dòng:

```powershell
$env:PYTHONPATH = "src"
$wardBoundary = "data\silver\chirps\<ward-snapshot>\boundaries.geojson"

python scripts\process_soilgrids_topsoil.py `
  --input-dir data\soilgrids\raw `
  --boundary-file $wardBoundary `
  --admin-level 3 `
  --properties phh2o,cec,sand,silt,soc `
  --depths 0-5cm `
  --validate-only

python scripts\process_soilgrids_topsoil.py `
  --input-dir data\soilgrids\raw `
  --boundary-file $wardBoundary `
  --admin-level 3 `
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

`import-soilgrids` xác minh checksum, đủ khu vực theo `admin_level` cho từng thuộc
tính và resolve `geo_code` sang `gis.admin_areas` trước khi ghi
`silver.observations`. Chạy lại cùng snapshot là idempotent và sẽ báo `skipped`.
Dữ liệu đất là snapshot tĩnh nên các trường kỳ/năm được để `NULL`; độ sâu
`0-5cm` được giữ trong dimensions.

SoilGrids có độ phân giải 1.000 m, vì vậy giá trị xã là ước lượng zonal. Xã đảo
không giao ô đất hợp lệ vẫn có observation nhưng `value=NULL` và
`status=no_coverage`; pipeline không thay dữ liệu thiếu bằng 0.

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


## Dữ liệu tọa độ doanh nghiệp Đà Nẵng

- Excel gốc: `crawl/data/enterpries/doanh_nghiep_cong_nghiep.xlsx`.
- Nominatim: JSON và manifest mặc định ở `backend/data/danang-enterprises-nominatim-staging/`.
- VIETMAP: JSON, manifest và QA mặc định ở `backend/data/danang-enterprises-vietmap-staging/`.
- Checkpoint giữ nguyên: `crawl/data/danang-enterprises-staging/cache/` (Nominatim) và
  `crawl/data/danang-enterprises-vietmap-staging/cache/vietmap-v4.json` (VIETMAP).
  Không cần reset/move cache khi thay đổi nơi xuất kết quả.
- `backend/data/danang-enterprises-staging/` là dữ liệu công nghiệp hỗ trợ cũ,
  không dùng làm output cho workbook công nghiệp mới.
- `--out` đổi thư mục xuất kết quả, không đổi cache; không sao chép cache vào
  backend hoặc commit vào Git.

Kết quả chỉ chứa ứng viên tọa độ. Kiểm tra QA, nguồn, quyền lưu dữ liệu và
đối chiếu địa bàn trước khi import DB; không coi ứng viên là vị trí đã xác minh.
