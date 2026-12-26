# Quy ước lưu trữ dữ liệu

Tách pipeline thu thập và dữ liệu đầu vào cho Go importer:

- `crawl/data/`: workbook đầu vào, file raw, cache request, checkpoint đang xử lý và dữ liệu silver trung gian. Cache không được chuyển theo mỗi lần đổi thư mục output.
- `backend/data/`: bộ artifacts đã chuẩn hóa, được công bố để Go importer đọc (JSON, GeoJSON, PBF đã chọn nếu importer cần, manifest và báo cáo QA). Giữ các file của một snapshot cùng thư mục; không mất checksum hay metadata nguồn.
- PostgreSQL/PostGIS: dữ liệu đã import. Crawler không ghi trực tiếp vào DB trong luồng này.

## Doanh nghiệp Đà Nẵng

| Vai trò | Đường dẫn |
| --- | --- |
| Workbook nguồn | `crawl/data/enterpries/` (giữ tên thư mục hiện có) |
| Cache Nominatim | `crawl/data/danang-enterprises-staging/cache/` |
| Cache VIETMAP | `crawl/data/danang-enterprises-vietmap-staging/cache/` |
| Artifacts Nominatim danh mục công nghiệp | `backend/data/danang-enterprises-nominatim-staging/` |
| Artifacts VIETMAP danh mục công nghiệp | `backend/data/danang-enterprises-vietmap-staging/` |
| Danh mục công nghiệp hỗ trợ cũ | `backend/data/danang-enterprises-staging/` |
| Danh mục nông nghiệp và dịch vụ | `backend/data/danang-enterprises-agri-services-staging/` |

Go importer đọc `manifest.json` và `enterprises_geocoded.json` ở thư mục được chỉ định bằng `-input-dir`. Không chuyển Excel hoặc cache vào thư mục artifact. Từ migration 000035, Go importer đọc registry `backend/config/enterprise_catalogs.json`. Hai alias ban đầu: `-source supporting` (danh mục công nghiệp hỗ trợ) và `-source industrial` (danh mục công nghiệp). Registry định nghĩa mã nguồn, nhãn, tên workbook hợp lệ và thư mục đầu vào mặc định. Đường dẫn output không tự đổi định danh nguồn.

### Thêm danh mục mới

Thêm phần tử vào mảng `catalogs` của registry, ví dụ danh mục du lịch (chỉ là mẫu, không phải nguồn dữ liệu có sẵn):

```json
{
  "alias": "tourism",
  "source": "danang_tourism_enterprises",
  "label": "Doanh nghiệp du lịch Đà Nẵng",
  "description": "Danh mục hồ sơ theo nguồn, không phải tổng doanh nghiệp thực tế.",
  "allowed_manifest_filenames": ["doanh_nghiep_du_lich.xlsx"],
  "default_input_dir": "data/danang-tourism-enterprises-staging"
}
```

Chuẩn hóa dữ liệu mới theo contract manifest + enterprises_geocoded.json, rồi chạy `go run ./cmd/import-danang-enterprises -source tourism` từ backend để dry-run. Nếu chấp nhận kết quả, chạy thêm `-apply`. Importer đăng ký catalog vào `business.enterprise_catalogs` trong cùng transaction; không cần migration riêng cho mỗi danh mục mới. MCP khám phá các mã nguồn bằng tool `list_enterprise_catalogs`. Chỉ phải viết adapter xử lý dữ liệu khi nguồn gốc khác định dạng staging chung.

### Chế độ bản đồ MVP

Khi cần tăng độ phủ bản đồ thử nghiệm, truyền `-include-candidates`. Chế độ này ưu tiên tọa độ đã qua đối chiếu; nếu chưa đạt, thử các ứng viên từ nhà cung cấp và chỉ gắn điểm nằm trong đúng một xã/phường Đà Nẵng. Điểm fallback có `location_accuracy=mvp_unverified_candidate`, chưa chứng minh được địa chỉ doanh nghiệp; không dùng cho thống kê vị trí hoặc khoảng cách MCP, không ghi đè điểm tốt hơn. Mặc định vẫn là import chặt. Phải áp dụng migration 000037 trước khi dùng chế độ MVP.

Nguồn `agri_services` đã được đăng ký từ file `doanh_nghiep_nong_nghiep_dich_vu-2026.xlsx`. Dùng `-source agri_services` và output riêng theo bảng trên; cache VIETMAP vẫn dùng chung.

## Nhập danh mục công nghiệp (VIETMAP)

Chạy từ thư mục gốc dự án khi PostgreSQL đang hoạt động. Sao lưu DB trước khi áp dụng migration.

```powershell
docker compose run --rm --no-deps migrate
cd backend
sqlc generate
go run ./cmd/import-danang-enterprises -source industrial -input-dir data/danang-enterprises-vietmap-staging
# Chỉ apply sau khi rà soát dry-run và quyền lưu dữ liệu VIETMAP.
go run ./cmd/import-danang-enterprises -source industrial -input-dir data/danang-enterprises-vietmap-staging -apply
```

Importer giữ một định danh doanh nghiệp từ mã số thuế đầy đủ hoặc khóa tên + địa chỉ chuẩn hóa khi thiếu mã số thuế. Bảng `business.enterprise_sources` lưu provenance, thuộc tính, raw data theo từng danh mục. Điểm ứng viên cần phủ đúng một xã/phường; không ghi đè điểm xác minh, điểm tốt hơn hoặc điểm của địa chỉ khác chỉ vì trùng mã số thuế. Không dùng rollback để xóa membership của nguồn đã nhập.

Các bộ Đà Nẵng quy hoạch, địa giới, dân số và POI đã theo quy ước output backend/data. CHIRPS, SoilGrids và PXWeb vẫn có silver trung gian trong crawl/data; khi công bố bộ mới cho Go, giữ nguyên cả snapshot và manifest, đối chiếu với dữ liệu backend hiện có trước khi sao chép. Không đổi hoặc xóa những đường dẫn đang được pipeline khác dùng.
