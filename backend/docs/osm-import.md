# Pipeline OpenStreetMap chọn lọc

Pipeline chỉ giữ các feature phục vụ bản đồ và phân tích khả năng tiếp cận:

- đường `motorway`, `trunk`, `primary`, `secondary` và các đường nối;
- đường sắt, ga, sân bay, cảng/bến;
- khu công nghiệp, bệnh viện và trường đại học.

File PBF là Bronze bất biến. `osm2pgsql` Flex ghi bốn bảng tạm trong
`osm_stage`; lệnh Go sau đó upsert vào `gis.osm_features`, vô hiệu hóa feature
không còn trong snapshot và xây `gis.osm_feature_admin_areas` cho 34 tỉnh.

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
  --boundary-set vn_admin_2025_34
```

Lệnh dùng checksum PBF để chống nhập lặp. Chạy lại cùng file sẽ trả trạng thái
`skipped`; file snapshot mới sẽ cập nhật feature hiện tại và giữ lịch sử import.

## Truy vấn kiểm tra

```sql
SELECT feature_type, count(*)
FROM gis.osm_features
WHERE is_active
GROUP BY feature_type
ORDER BY feature_type;

SELECT
    area.code,
    area.name,
    feature.feature_type,
    count(*) AS feature_count
FROM gis.osm_feature_admin_areas link
JOIN gis.admin_areas area ON area.id = link.admin_area_id
JOIN gis.osm_features feature ON feature.id = link.feature_id
WHERE feature.is_active
GROUP BY area.code, area.name, feature.feature_type
ORDER BY area.code, feature.feature_type;
```

Frontend/API phải ghi attribution `© OpenStreetMap contributors`. Không đưa
toàn bộ PBF hoặc bảng staging ra API; chỉ đọc feature đang active và lọc theo
tỉnh, loại feature, bbox và mức zoom.
