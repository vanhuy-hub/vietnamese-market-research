# Provisioning MCP dataset reader via Docker Compose

Luồng khởi động:

```text
db (healthy)
  -> db-init-roles (one-shot: tạo/kiểm tra mcp_reader)
  -> db-restore (one-shot: khôi phục custom dump nếu cần)
  -> migrate (one-shot: schema + views)
  -> db-grant-mcp (one-shot: USAGE + SELECT đúng allowlist)
  -> backend (cùng yêu cầu redis healthy)
```

Hai script chỉ chạy khi cấu hình MCP dataset. Nếu cả `MCP_READER_PASSWORD`
và `MCP_DATASET_DATABASE_URL` đều rỗng, hai service kết thúc thành công và
backend vẫn có thể chạy không có tool dataset. Nếu DSN được cấu hình mà thiếu
mật khẩu riêng, provisioning dừng an toàn. Nếu chỉ đặt mật khẩu, role và quyền
được chuẩn bị trước nhưng backend chưa kích hoạt dataset.

## Cấu hình .env ở thư mục gốc

Dùng mật khẩu riêng của role, không dùng lại mật khẩu quản trị PostgreSQL.
Ví dụ cấu trúc (thay phần giữ chỗ bằng mật khẩu/DB thật, không commit):

```dotenv
MCP_READER_PASSWORD=<dedicated-password>
MCP_DATASET_DATABASE_URL=postgresql://mcp_reader:<url-encoded-password>@db:5432/<POSTGRES_DB>?sslmode=disable
```

Mật khẩu trong DSN phải là dạng percent-encoded nếu có ký tự đặc biệt.
Trong Docker, host là `db`, port 5432; không dùng localhost. Đây là pool
dataset riêng, không thay `DATABASE_URL` của app hoặc `MCP_DATABASE_URL`
của các tool khác. Backend hiện kiểm tra current_user và session_user đều
là mcp_reader.

Role được tạo LOGIN với thuộc tính hạn chế chỉ nếu chưa tồn tại. Nếu đã tồn tại,
script kiểm tra thuộc tính, membership và ownership; không tự thay mật khẩu,
không tự nâng/hạ quyền của role khác. Cuối provisioning, script thử đăng nhập
bằng mật khẩu từ môi trường và đọc view; thiếu quyền CONNECT, sai mật khẩu
hoặc role không an toàn sẽ khiến startup dừng với thông báo chung (không in
mật khẩu). Nếu cần đổi mật khẩu role hiện hữu, quản trị viên có thể dùng
`\password mcp_reader` trong psql tương tác, rồi cập nhật **cả hai** biến
trong .env. Không đưa mật khẩu trực tiếp vào lệnh shell hay commit .env.

## Chạy

Từ thư mục gốc, với database mới hoặc quy trình bình thường:

```powershell
docker compose up -d --build
```

`db-restore` vẫn dùng `pg_restore --no-owner --no-privileges`, vì vậy ACL từ
dump không được khôi phục; các quyền được cấp lại sau migration. Giữ nguyên
cơ chế bảo vệ hash/restore marker, không xóa volume chỉ để cấp quyền.

Nếu database đã tồn tại, đang healthy và đã chạy đầy đủ migration, cần chạy
lại hai one-shot sau khi sửa cấu hình (không chạy lại restore):

```powershell
docker compose up -d --no-deps --force-recreate db-init-roles
docker compose wait db-init-roles
docker compose up -d --no-deps --force-recreate db-grant-mcp
docker compose wait db-grant-mcp
docker compose up -d --no-deps --force-recreate backend
```

Chỉ tiếp tục lệnh sau nếu lệnh `wait` thành công. Nếu chưa migration đầy đủ,
chạy luồng Compose bình thường với dump đã đúng hash (hoặc cấu hình
`SKIP_DB_RESTORE=true` cho database đã có dữ liệu mà chủ dự án muốn giữ).
Xem trạng thái và log:

```powershell
docker compose ps -a
docker compose logs db-init-roles db-grant-mcp
```

## Ranh giới quyền

Script cấp USAGE schema mcp_public và SELECT đúng tám view:
enterprise_directory, ward_indicators, planning_layers, planning_coverage,
planning_projects, enterprise_catalogs, enterprise_wards,
enterprise_memberships. Không cấp SELECT ON ALL TABLES, không cấp INSERT/UPDATE/
DELETE và không dùng ALTER DEFAULT PRIVILEGES. Một view mới cần duyệt và thêm
vào allowlist. Thiếu view, role có quyền CREATE, membership/ownership,
default ACL trực tiếp, grant option hoặc quyền ngoài allowlist sẽ dừng an toàn;
không tự REVOKE quyền có sẵn của role khác hoặc PUBLIC. PostgreSQL vẫn có
quyền mặc định PUBLIC đối với metadata hệ thống, CONNECT/TEMP/function EXECUTE,
và chỉ chấp nhận quyền SELECT do PUBLIC cấp sẵn trên các đối tượng PostGIS
sau, khi đúng schema/tên/loại relation và membership của extension:
- `postgis`: `public.geography_columns`, `public.geometry_columns`, `public.spatial_ref_sys`.
- `postgis_topology`: `topology.layer`, `topology.topology`, `topology.topology_id_seq` (sequence chỉ SELECT, không USAGE/UPDATE).
- `postgis_tiger_geocoder`: `tiger.geocode_settings`, `tiger.geocode_settings_default`,
  `tiger.loader_lookuptables`, `tiger.loader_platform`, `tiger.loader_variables`,
  `tiger.pagc_gaz`, `tiger.pagc_lex`, `tiger.pagc_rules`, **chỉ khi role chưa có USAGE schema tiger**.

Không mở quyền riêng cho các đối tượng extension này và không bỏ qua toàn bộ
schema public/topology/tiger. Quyền ghi, cấp quyền tiếp, quyền sequence ngoài
SELECT đã nêu hoặc GRANT trực tiếp cho role trên đối tượng ngoại lệ vẫn bị chặn;
khi phát hiện quyền không hợp lệ, log chỉ ra tên đối tượng và loại quyền.
Không coi quyền mặc định nói trên là quyền truy cập bảng nghiệp vụ.
Giới hạn truy vấn và pool read-only của backend vẫn áp dụng.
Đây không phải cơ chế chạy SQL do LLM sinh tự do.
