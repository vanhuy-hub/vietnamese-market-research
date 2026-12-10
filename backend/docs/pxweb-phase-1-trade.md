# PXWeb GĐ1 — Thương mại và sức mua

GĐ1 nạp bốn bảng `V08.02`, `V08.04`, `V08.05`, `V08.06` từ database
`Thương mại`. Database này có trên giao diện PXWeb nhưng không có trong REST
catalog, nên metadata và observation đều phải lấy qua WebForms.

## Luồng dữ liệu

```text
PXWeb WebForms
  -> Raw JSON-stat + manifest
  -> Silver observations
  -> geography mapping pre-2025
  -> Catalog indicator mapping
  -> Gold indicator values
```

## Bước chạy phía crawler

```powershell
cd crawl

.\.venv\Scripts\python.exe scripts\crawl_full.py `
  --target-file config\pxweb_trade_targets.json `
  --metadata-transport webform `
  --transport webform `
  --format json-stat `
  --dry-run

.\.venv\Scripts\python.exe scripts\crawl_full.py `
  --target-file config\pxweb_trade_targets.json `
  --metadata-transport webform `
  --transport webform `
  --format json-stat

.\.venv\Scripts\python.exe scripts\decode_all.py `
  --raw-root data\raw\pxweb\data `
  --silver-root data\silver\pxweb `
  --database "Thương mại"
```

Raw/Silver dự kiến có 4 bảng và 5.701 observation khi giữ cả ô null.

## Bước chạy phía backend

```powershell
cd backend

go run ./cmd/import-statistics `
  --data-dir ../crawl/data/silver/pxweb `
  --dry-run
```

Sau khi dry-run hợp lệ, import từng bảng bằng cách thay `V08.02.px` lần lượt
thành `V08.04.px`, `V08.05.px`, `V08.06.px`:

```powershell
go run ./cmd/import-statistics `
  --data-dir ../crawl/data/silver/pxweb `
  --database "Thương mại" `
  --table "V08.02.px"
```

Phân loại boundary set và seed geography mapping:

```powershell
go run ./cmd/seed-geography-mappings
go run ./cmd/seed-geography-mappings --apply
```

Seed indicator và build bốn dataset Gold:

```powershell
go run ./cmd/seed-indicators `
  --config ./config/indicator_mappings.json `
  --validate-only

go run ./cmd/seed-indicators `
  --config ./config/indicator_mappings.json

go run ./cmd/build-gold `
  --source nso_pxweb `
  --database "Thương mại" `
  --table "V08.02.px"
```

Lặp lệnh `build-gold` cho ba bảng còn lại.

## Gộp địa giới 63 tỉnh sang 34 tỉnh

Sau khi toàn bộ Gold trực tiếp của GĐ0 và GĐ1 đã được build, chạy script tổng
hợp. Lần đầu không truyền `-Apply`, transformer sẽ chạy trong transaction rồi
rollback để in báo cáo:

```powershell
.\scripts\build_harmonized_full.ps1 `
  -FromYear 2010 `
  -ToYear 2025
```

Nếu báo cáo đúng, chạy lại để commit:

```powershell
.\scripts\build_harmonized_full.ps1 `
  -FromYear 2010 `
  -ToYear 2025 `
  -Apply
```

Script mặc định dùng crosswalk:

```text
vn_admin_pre_2025_63_to_2025_34
```

Các chỉ tiêu cộng được như doanh thu, số doanh nghiệp, dân số, chợ, siêu thị và
trung tâm thương mại dùng `sum`. Chỉ tiêu tỷ lệ được cộng tử số/mẫu số trước khi
chia. Chỉ tiêu không đủ thành phần tính lại được giữ trạng thái
`unsupported/blocked`, không lấy trung bình đơn giản.

## Quy tắc đặc biệt

- `Sơ bộ 2025` được lưu `period_year = 2025`, còn `period_label` vẫn giữ nguyên
  để FE hiển thị trạng thái sơ bộ.
- Dimension `Hạng và địa phương` được coi là geography của `V08.04`.
- `Hạng 1`, `Hạng 2`, `Hạng 3` là thống kê toàn quốc và được đánh dấu
  `not_applicable`, không map vào tỉnh.
- `Hà Tây` tiếp tục là `unresolved`; không tự động gán vào Hà Nội.
- `retail_and_service_revenue` là giá hiện hành, chưa loại ảnh hưởng lạm phát.

## Checkpoint sau khi hoàn thành

```yaml
pxweb_tables: 131
pxweb_silver_observations: 107506
indicator_definitions: 40
configured_datasets: 34
dataset_indicator_mappings: 40
gold_values: 30386
```

Các số Gold chỉ đạt checkpoint khi cả bốn bảng có đúng 5.701 observation và
không có snapshot cũ/trùng ngoài manifest đã chọn.
