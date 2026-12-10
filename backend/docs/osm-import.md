# Pipeline OpenStreetMap chọn lọc

Pipeline chỉ giữ các feature phục vụ bản đồ, hồ sơ địa phương và phân tích
khả năng tiếp cận:

- hạ tầng và tiện ích: đường chính tới `tertiary`, đường sắt và ga, sân bay,
  cảng/bến, bệnh viện, mẫu giáo, trường học, cao đẳng và đại học;
- tài nguyên nước: sông, suối, kênh, hồ, hồ chứa và đất ngập nước;
- điểm tự nhiên: nguồn nước, thác nước, hang động, đỉnh núi và bãi biển;
- khu bảo tồn, khu mỏ, mỏ đá, cửa hầm và loại khoáng sản trong `resource=*`.

File PBF là Bronze bất biến. `osm2pgsql` Flex ghi bốn bảng tạm trong
`osm_stage`; lệnh Go sau đó upsert vào `gis.osm_features`, vô hiệu hóa feature
không còn trong snapshot và xây `gis.osm_feature_admin_areas` cho cả 34 tỉnh và
3.321 xã/phường thuộc bộ địa giới 2025.

## 1. Chạy migration

```powershell
Set-Location D:\Code\AI_Project\MarketResearchingWebsite\backend
migrate -path db/migration -database "$env:DATABASE_URL" up
```

## 2. Lọc PBF vào staging

Tên file hiện tại là `vietnam-261201.osm.pbf` và đã được mount read-only vào
container công cụ:

```powershell
docker compose --profile tools run --rm osm2pgsql `
  -O flex `
  -S /config/selected_features.lua `
  --create `
  --slim `
  --drop `
  /data/vietnam-261201.osm.pbf
```

Flex output là cơ chế lọc hiện đại của osm2pgsql; schema staging có thể được tạo
lại ở lần nhập tiếp theo và không được API frontend truy vấn trực tiếp.

## 3. Kiểm tra và hợp nhất vào GIS

```powershell
go run ./cmd/import-osm `
  --pbf ..\crawl\data\osm\vietnam-261201.osm.pbf `
  --boundary-set vn_admin_2025_34 `
  --dry-run

go run ./cmd/import-osm `
  --pbf ..\crawl\data\osm\vietnam-261201.osm.pbf `
  --boundary-set vn_admin_2025_34 `
  --admin-levels 1,3
```

`--dry-run` in số feature theo từng `feature_type` ngoài tổng số point, line và
polygon. Dùng báo cáo này để phát hiện lớp nào trong snapshot PBF quá ít hoặc
không có dữ liệu trước khi bật mặc định trên frontend.

Lệnh dùng checksum PBF cùng `processor_version` để chống nhập lặp. Chạy lại cùng
file và cùng phiên bản xử lý sẽ trả `skipped`; khi logic Flex thay đổi, tăng
`ProcessorVersion` để cùng PBF tạo run mới, cập nhật feature và giữ lịch sử run cũ.
Mặc định `--admin-levels` là `1,3`.

Nếu feature OSM đã có trong `gis.osm_features` và chỉ cần bổ sung hoặc dựng lại
liên kết địa giới, không cần chạy lại `osm2pgsql` và không cần file PBF:

```powershell
go run ./cmd/import-osm `
  --boundary-set vn_admin_2025_34 `
  --admin-levels 1,3 `
  --rebuild-links
```

Việc xóa liên kết cũ và tạo liên kết mới nằm trong cùng một transaction; nếu
phép giao hình học lỗi thì dữ liệu liên kết trước đó được giữ nguyên.

## Truy vấn kiểm tra

```sql
SELECT feature_type, count(*)
FROM gis.osm_features
WHERE is_active
GROUP BY feature_type
ORDER BY feature_type;

SELECT
    area.admin_level,
    area.code,
    area.name,
    feature.feature_type,
    count(*) AS feature_count
FROM gis.osm_feature_admin_areas link
JOIN gis.admin_areas area ON area.id = link.admin_area_id
JOIN gis.osm_features feature ON feature.id = link.feature_id
WHERE feature.is_active
GROUP BY area.admin_level, area.code, area.name, feature.feature_type
ORDER BY area.admin_level, area.code, feature.feature_type;
```

Frontend/API phải ghi attribution `© OpenStreetMap contributors`. Không đưa
toàn bộ PBF hoặc bảng staging ra API; chỉ đọc feature đang active và lọc theo
địa giới được chọn, loại feature, bbox và mức zoom.

## API lớp phủ bản đồ

Sau khi import, backend cung cấp bốn endpoint chỉ đọc:

```text
GET /api/v1/osm/layers
GET /api/v1/osm/features?bbox=minLng,minLat,maxLng,maxLat&zoom=8&types=airport,port&area_id=49
GET /api/v1/osm/features/:featureID
GET /api/v1/osm/summary?area_id=49&boundary_code=vn_admin_2025_34
```

Ví dụ kiểm tra viewport Hà Nội:

```powershell
$url = "http://localhost:8080/api/v1/osm/features" +
  "?bbox=105.287,20.565,106.018,21.384" +
  "&zoom=10&types=airport,hospital,education,waterway,mineral_site" +
  "&area_id=49&boundary_code=vn_admin_2025_34"
Invoke-RestMethod -Uri $url
```

Có thể lấy `area_id` để thử API bằng truy vấn:

```sql
SELECT id, code, name, admin_level
FROM gis.admin_areas
WHERE boundary_set_id = (
    SELECT id FROM gis.boundary_sets WHERE code = 'vn_admin_2025_34'
)
  AND code = '00592'
  AND admin_level = 3;
```

`area_id` là khóa chính của `gis.admin_areas`; API chấp nhận cả tỉnh/thành
(`admin_level=1`) và xã/phường (`admin_level=3`). Frontend lấy chính ID này từ
hồ sơ địa giới đang được chọn, vì vậy không cần suy diễn cấp hành chính từ độ
dài mã địa giới.

API giới hạn tối đa 2.500 feature, trả `meta.truncated=true` nếu còn dữ liệu và
ẩn các lớp chưa đạt mức zoom tối thiểu. Truy vấn PostGIS lọc bbox bằng GiST
trước, kiểm tra liên kết địa giới sau, rồi mới cắt và đơn giản hóa geometry.
Response bản đồ không mang toàn bộ `tags`; endpoint detail chỉ công bố một
whitelist như địa chỉ, website, điện thoại, đơn vị vận hành, loại tài nguyên,
độ cao, phân hạng bảo vệ và trạng thái sử dụng. OSM không phải nguồn giấy phép
hay trữ lượng khoáng sản chính thức; frontend phải mô tả lớp khoáng sản là dữ
liệu tham khảo theo snapshot OpenStreetMap.
