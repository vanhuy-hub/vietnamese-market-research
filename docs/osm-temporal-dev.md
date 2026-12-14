# OSM: ngày dữ liệu và phiên bản địa giới

Hai mốc độc lập:

- **Bộ địa giới** quyết định polygon dùng để cắt/đếm dữ liệu (`vn_admin_2025_34` hoặc `vn_admin_pre_2025_63`).
- **Ngày snapshot OSM** là ngày nguồn của tệp PBF, không phải ngày chạy lệnh. Chiếu OSM hiện tại lên địa giới cũ không tạo ra OSM lịch sử.

Migration 000027 tạo kho bản chụp rỗng và bảng theo dõi các phép giao đã xây. Không phục hồi được trạng thái quá khứ từ bảng hiện tại. SQL lịch sử nhận riêng `snapshot_id` và `boundary_set_id`; không có snapshot trước ngày hỏi thì không có dữ liệu lịch sử. Chatbot hỗ trợ liệt kê nhóm đối tượng trong bản chụp đã lưu, với ngày quan sát thực tế. Chưa hỗ trợ phép đo không gian và thống kê tổng hợp lịch sử. API bản đồ vẫn chỉ vẽ lớp hiện tại. Khi URL yêu cầu snapshot lịch sử, UI không vẽ dữ liệu mới thay cho dữ liệu cũ.

## Chiếu dữ liệu OSM đang có lên bộ địa giới cũ

Sau khi áp dụng migration 000027 và 000028, từ thư mục `backend` chạy thủ công:

```powershell
go run ./cmd/import-osm -boundary-set vn_admin_2025_34 -admin-levels "1,3" -rebuild-links
go run ./cmd/import-osm -boundary-set vn_admin_pre_2025_63 -admin-levels "1,3" -rebuild-links
```

Nếu bộ cũ chỉ nạp polygon tỉnh, dùng `-admin-levels "1"` ở lệnh bộ cũ. Mỗi lệnh lấy import run hoàn tất đang sở hữu tập feature hoạt động, không phụ thuộc bộ địa giới ban đầu của run. Khi vừa dùng phép giao tỉnh vừa dùng phép giao xã, xã của bộ cũ được truy về tỉnh tổ tiên qua huyện. Không cần chạy lại osm2pgsql cho thao tác này. Import OSM mới làm mới trong cùng giao dịch mọi bộ địa giới đã có liên kết; có thể lâu hơn khi bật thêm cấp xã cũ.

## Nạp lịch sử khi có trích xuất PBF thực

1. Lấy nguồn PBF đúng ngày và xác nhận ngày nguồn theo metadata của nhà cung cấp.
2. Dùng pipeline osm2pgsql Flex hiện có nạp **chính PBF đó** vào `osm_stage`. Không chạy song song pipeline staging khác hoặc trỏ lệnh dưới đây vào PBF khác với staging.
3. Chạy riêng archive-only, ví dụ sau khi điền đường dẫn/ngày nguồn thật:

```powershell
go run ./cmd/import-osm -archive-only -snapshot-date $verifiedSourceDate -pbf $verifiedPbfPath
```

Archival import không thay thế lớp OSM hiện tại hoặc dựng lại bảng membership. Trùng checksum + bản xử lý thì tái sử dụng bản chụp cũ và không đổi ngày. Để vừa nạp OSM hiện tại vừa lưu bản chụp, dùng lệnh import bình thường và thêm `-snapshot-date`. Nếu bỏ ngày thì không tạo bản chụp có ngày suy đoán. Khi đã biết ngày snapshot hiện tại, bản cũ hơn được từ chối ở chế độ current; dùng `-archive-only`.

Mỗi bản đầy đủ lưu riêng hình học và thuộc tính; dự trù dung lượng, sao lưu trước migration/nhập lịch sử. Không chạy down migration nếu cần giữ archive.

## Đọc metadata và xác minh thủ công

```sql
SELECT id,source_snapshot,observed_on,feature_count
FROM gis.osm_snapshots ORDER BY observed_on DESC,id DESC;
SELECT b.code,p.import_run_id,p.linked_admin_levels,p.province_link_count,p.ward_link_count,p.rebuilt_at
FROM gis.osm_current_boundary_links p JOIN gis.boundary_sets b ON b.id=p.boundary_set_id;
```

Hai dòng bộ địa giới có thể cùng một `import_run_id`; đó là cùng dữ liệu OSM, hai polygon địa giới khác nhau. Kết quả OSM không phải danh mục hành chính chính thức.

## Thời kỳ địa giới và quy tắc API

- Địa giới cũ và mới dùng mốc lựa chọn trong sản phẩm: bộ 63 tỉnh đến 30/06/2025, bộ 34 tỉnh từ 01/07/2025. Metadata vintage gốc không bị ghi đè; mốc này không dùng làm ngày hiệu lực chung của văn bản.
- `GET /api/v1/areas/search?name=Bắc%20Giang&boundary_as_of=2024-12-31` phân giải bộ địa giới theo ngày, rồi mới tìm tên. Không tự quay về bộ mặc định khi không tìm thấy.
- `GET /api/v1/geography/boundary-coverage?boundary_code=vn_admin_pre_2025_63&admin_level=3` phân biệt số đơn vị trong danh mục, số có polygon, và số có ít nhất một đối tượng OSM đã liên kết. Không phải số xã/phường chính thức. 
- `GET /api/v1/geography/osm-projection?boundary_code=vn_admin_pre_2025_63` trả nguồn của projection hiện hành; không dùng thời điểm chạy lệnh làm ngày snapshot. `/geography/osm-snapshots` chỉ liệt kê bản chụp đã nhập.
- Frontend giữ `?boundary=vn_admin_pre_2025_63&osm_snapshot=2025-06-30` khi điều hướng. Mã xã/phường được tra trong đúng bộ địa giới; nếu chưa có polygon, hồ sơ chữ vẫn mở và không mượn polygon mới.
- Pháp lý: query dùng ID địa bàn và chuỗi tổ tiên cùng boundary. Văn bản cũ tiếp tục có phạm vi ở boundary mới cần một scope mới được xác minh, có `applies_from` và `applicability_source_url`; tùy văn bản thêm `applies_to`. Không dùng quan hệ sáp nhập làm căn cứ chuyển phạm vi pháp lý và không seed bản ghi pháp lý suy đoán.

### Kiểm tra sau khi triển khai

Từ gốc repo, nếu PostgreSQL đang chạy qua Compose:

```powershell
Remove-Item Env:DATABASE_URL -ErrorAction SilentlyContinue
docker compose --env-file .env -f compose.yaml run --rm --no-deps migrate
Set-Location backend
go test ./internal/assistant/... ./internal/services ./internal/repositories ./internal/rag/search ./internal/importers/osm ./cmd/import-osm
go run ./cmd/import-osm -boundary-set vn_admin_2025_34 -admin-levels "1,3" -rebuild-links
go run ./cmd/import-osm -boundary-set vn_admin_pre_2025_63 -admin-levels "1" -rebuild-links
Set-Location ../frontend
npm run build
```

Chỉ dùng `-admin-levels "1,3"` cho bộ cũ khi đã nhập polygon cấp xã. Việc dựng lại liên kết là thao tác ghi DB, có thể nặng; chạy tuần tự và tránh lúc các pipeline nhập dữ liệu khác đang bận. Sau khi backend nạp mã mới, kiểm tra trên giao diện:

1. “Mã tỉnh Bắc Giang trước sáp nhập?” rồi “Hiện nay thì sao?”; không được tái sử dụng ID cũ.
2. “So sánh hạ tầng Bắc Ninh trước và sau sáp nhập”: hai địa bàn độc lập, nhãn địa giới riêng; không được diễn giải chênh lệch hình học là tăng trưởng hạ tầng theo thời gian.
3. “Liệt kê bệnh viện theo OSM ở Bắc Giang năm 2024”: nếu không có snapshot đủ điều kiện, không trả tình trạng hiện tại. Khi có snapshot, phải ghi ngày quan sát thực tế.
4. Mở một xã có danh mục nhưng thiếu polygon: xem được hồ sơ, không có lớp ranh giới thay thế.
