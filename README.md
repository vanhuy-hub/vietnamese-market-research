# Market Atlas Việt Nam

**Hệ thống hỗ trợ nghiên cứu thị trường tại thành phố Đà Nẵng**

Market Atlas là nền tảng web tích hợp dữ liệu thống kê, dữ liệu địa không gian, danh mục doanh nghiệp, thông tin quy hoạch và văn bản pháp luật nhằm hỗ trợ nghiên cứu thị trường và khảo sát địa điểm kinh doanh.

Hệ thống kế thừa nền tảng nghiên cứu thị trường trên phạm vi Việt Nam do nhóm phát triển trước đó, đồng thời mở rộng dữ liệu và chức năng chuyên sâu cho thành phố Đà Nẵng. Phạm vi triển khai cấp xã theo bộ địa giới sau sắp xếp năm 2025 gồm 94 đơn vị hành chính: 23 phường, 70 xã và 1 đặc khu.

**Thông tin đồ án**

- Học phần: Các hệ thống thương mại điện tử
- Đề tài: Xây dựng hệ thống hỗ trợ nghiên cứu thị trường tại thành phố Đà Nẵng
- Giảng viên hướng dẫn: TS. Bùi Quang Hưng
- Trường Đại học Công nghệ, Đại học Quốc gia Hà Nội (UET – VNU)
- Thời gian: Tháng 12/2026

## 1. Chức năng chính

| Chức năng | Mô tả |
| --- | --- |
| Hồ sơ địa phương | Tra cứu địa giới, diện tích, dân số, mật độ dân số và các chỉ tiêu kinh tế – xã hội. |
| Bản đồ tương tác | Hiển thị ranh giới hành chính, mạng lưới đường phố, ngõ hẻm, các điểm quan tâm (POI), tài nguyên và tiện ích công cộng trên WeMap. |
| Bản đồ quy hoạch | Tra cứu các lớp quy hoạch xây dựng và thuộc tính đối tượng theo dữ liệu thu thập. |
| Danh mục doanh nghiệp | Tra cứu theo tên, mã số thuế, nhóm ngành, địa bàn; trực quan hóa các vị trí có dữ liệu tọa độ. |
| Phân tích thị trường | Theo dõi xu hướng theo thời gian, so sánh và xếp hạng địa phương cùng cấp; sàng lọc địa bàn theo các chỉ tiêu có dữ liệu. |
| Trợ lý thị trường AI | Truy vấn dữ liệu thông qua MCP, tổng hợp kết quả kèm nguồn tham chiếu và tìm kiếm nội dung văn bản pháp luật bằng RAG. |

Ở cấp tỉnh/thành phố, chức năng so sánh sử dụng các địa phương cùng cấp. Ở cấp xã/phường, chức năng so sánh sử dụng các đơn vị trực thuộc cùng tỉnh/thành phố. Dữ liệu chuyên sâu về doanh nghiệp, dân số cấp xã và quy hoạch tập trung vào Đà Nẵng.

## 2. Kiến trúc hệ thống

```mermaid
flowchart TD
    A["Nguồn dữ liệu: GeoJSON, OSM, PXWeb, XLSX, PDF"] --> B["Thu thập và ETL (Python)"]
    B --> C["Dữ liệu staging và kiểm tra chất lượng"]
    C --> D["Nhập dữ liệu bằng Go"]
    D --> E[(PostgreSQL / PostGIS / pgvector)]
    E --> F[Go REST API]
    G[(Redis)] <--> F
    F <--> H[React / TypeScript / WeMap]
    F <--> I[MCP Agent and MCP Server]
    I --> J["Công cụ đọc dữ liệu và RAG"]
    J --> E
    I <--> K[Gemini API]
```

### Công nghệ sử dụng

| Thành phần | Công nghệ |
| --- | --- |
| Frontend | React, TypeScript, Vite, React Router, WeMap Web SDK |
| Backend | Go, Gin, sqlc, REST API |
| Cơ sở dữ liệu | PostgreSQL 16, PostGIS, pgvector |
| Cache và hỗ trợ phiên | Redis 7 |
| Thu thập và xử lý dữ liệu | Python, osm2pgsql, Go importers, OCR/Tesseract |
| Trợ lý AI | Google Gemini, Model Context Protocol (MCP), Retrieval-Augmented Generation (RAG) |
| Môi trường phát triển | Docker, Docker Compose |

## 3. Nguồn dữ liệu

| Nhóm dữ liệu | Nguồn chính |
| --- | --- |
| Địa giới hành chính, dân số cấp xã | [Cổng bản đồ Đà Nẵng](https://bando.danang.gov.vn/) |
| Kinh tế – xã hội | [Cục Thống kê](https://www.nso.gov.vn/) – PXWeb |
| Giao thông, hạ tầng và POI | [OpenStreetMap](https://www.openstreetmap.org/), [Geofabrik](https://download.geofabrik.de/) |
| Khí hậu và tài nguyên | CHIRPS, SoilGrids và các nguồn dữ liệu địa không gian được tích hợp |
| Quy hoạch | Cổng thông tin quy hoạch xây dựng Đà Nẵng (các lớp dữ liệu ArcGIS) |
| Doanh nghiệp | Các danh mục doanh nghiệp Đà Nẵng đã thu thập và chuẩn hóa; Nominatim/VIETMAP hỗ trợ xác định tọa độ |
| Pháp luật | Văn bản pháp luật từ các nguồn công bố được lưu trong kho dữ liệu của hệ thống |

Quy trình ETL tách dữ liệu gốc, dữ liệu trung gian, dữ liệu đã chuẩn hóa và dữ liệu phục vụ phân tích (Raw → Staging → Silver → Gold). Các bộ dữ liệu được quản lý theo mã địa giới, nguồn, thời điểm ghi nhận, đơn vị đo và thông tin kiểm tra chất lượng.

## 4. Cấu trúc repository

```text
vietnamese-market-research/
├── backend/                  # Go API, importer, MCP và RAG
│   ├── cmd/                  # Các chương trình thực thi và nhập dữ liệu
│   ├── config/               # Cấu hình danh mục dữ liệu
│   ├── data/                 # Artifacts đã chuẩn hóa cho importer
│   ├── db/                   # SQL queries, migrations và backup
│   └── internal/             # Services, repositories và các module nghiệp vụ
├── crawl/                    # Thu thập, chuyển đổi và kiểm tra dữ liệu
│   ├── scripts/              # Các script xử lý dữ liệu
│   └── data/                 # Dữ liệu nguồn và dữ liệu trung gian
├── docker/postgres/          # PostgreSQL, restore và thiết lập quyền MCP
├── docs/                     # Tài liệu kỹ thuật
├── frontend/                 # Giao diện React/TypeScript
│   └── src/
├── .env.example              # Mẫu cấu hình môi trường
├── compose.yaml              # Môi trường Docker Compose
└── README.md
```

## 5. Hướng dẫn cài đặt và chạy

### Yêu cầu

- Git, Docker Desktop (hoặc Docker Engine và Docker Compose v2).
- File backup PostgreSQL tương thích với phiên bản dữ liệu của nhóm để chạy đầy đủ chức năng.
- WeMap client token để hiển thị bản đồ; Google Gemini API key và model hỗ trợ function calling nếu sử dụng trợ lý AI.
- Kết nối Internet khi tải image, dependency và sử dụng các dịch vụ bên ngoài.

### Bước 1. Clone repository

```bash
git clone https://github.com/vanhuy-hub/vietnamese-market-research.git
cd vietnamese-market-research
```

Nếu đã có repository trên máy, chuyển sang nhánh `main` và cập nhật bằng `git pull --ff-only` sau khi xử lý các thay đổi cục bộ.

### Bước 2. Cấu hình môi trường

Windows CMD:

```cmd
copy .env.example .env
```

Linux/macOS:

```bash
cp .env.example .env
```

Chỉ tạo `.env` nếu chưa có file cấu hình. Mở `.env` để cập nhật các biến phù hợp với môi trường chạy:

| Biến | Mục đích |
| --- | --- |
| `POSTGRES_USER`, `POSTGRES_PASSWORD`, `POSTGRES_DB` | Thông tin kết nối PostgreSQL |
| `DATABASE_URL` | DSN ứng dụng; trong Compose sử dụng host `db:5432` |
| `POSTGRES_DUMP_PATH` | Đường dẫn tới file backup PostgreSQL |
| `POSTGRES_DUMP_SHA256` | Checksum của bản backup nếu được cung cấp |
| `WEMAP_ACCESS_TOKEN` | Client token của WeMap |
| `VITE_API_URL` | Địa chỉ API mà trình duyệt truy cập (mặc định `http://localhost:8080`) |
| `CORS_ALLOWED_ORIGINS` | Origin frontend được phép sử dụng API |
| `GOOGLE_API_KEY` (hoặc `GEMINI_API_KEY`) | API key cho Gemini khi bật trợ lý AI |
| `MCP_ASK_MODEL` | Tên model Gemini hỗ trợ function calling |

Để sử dụng xác thực tài khoản, cấu hình thêm các khóa JWT, OTP và thông tin Mailtrap theo `.env.example`. Không sử dụng mật khẩu hoặc khóa bí mật mẫu trong môi trường công khai.

### Bước 3. Chuẩn bị cơ sở dữ liệu

Đặt file `postgres-backup.dump` được nhóm cung cấp tại vị trí mặc định:

```text
backend/db/backup/postgres-backup.dump
```

Nếu file nằm ở đường dẫn khác, cập nhật `POSTGRES_DUMP_PATH` trong `.env`. Bản backup và các artifact dữ liệu cần được cung cấp riêng nếu không có trong bản clone. Chỉ sử dụng backup được phép truy cập và tương thích với migrations của repository.

Đối với môi trường đã có dữ liệu cần giữ nguyên, xem cơ chế restore marker và tùy chọn `SKIP_DB_RESTORE` trong tài liệu triển khai. Không xóa volume PostgreSQL để thử khởi động lại một cách tùy tiện.

### Bước 4. Khởi động hệ thống

Từ thư mục gốc:

```bash
docker compose up -d --build
docker compose ps -a
```

Cấu hình Compose trong repository phục vụ môi trường phát triển và demo cục bộ. Docker Compose thực hiện khởi tạo PostgreSQL, chuẩn bị role MCP nếu được cấu hình, phục hồi dữ liệu, chạy migrations, cấp quyền MCP, sau đó khởi động backend và frontend. Redis được khởi động cùng hệ thống.

| Dịch vụ | Địa chỉ mặc định |
| --- | --- |
| Website | http://localhost:5173 |
| Hồ sơ Đà Nẵng | http://localhost:5173/dia-phuong/48-da-nang |
| Backend API health check | http://localhost:8080/api/v1/ping |
| PostgreSQL (từ máy host) | `localhost:5433` |
| Redis (từ máy host) | `localhost:6379` |

Kiểm tra log khi khởi động gặp lỗi:

```bash
docker compose logs --tail=100 backend frontend
docker compose logs db-init-roles db-restore migrate db-grant-mcp
```

Dừng hệ thống và giữ dữ liệu trong volume:

```bash
docker compose down
```

### Bước 5. Bật trợ lý MCP (tùy chọn)

Trong `.env` ở thư mục gốc, cấu hình engine và model:

```dotenv
ASSISTANT_CHAT_ENGINE=mcp
VITE_CHAT_ENGINE=mcp
GOOGLE_API_KEY=replace_with_your_api_key
MCP_ASK_MODEL=replace_with_supported_model
```

Để bật các công cụ dataset có cấu trúc, cấu hình thêm cặp biến dành riêng cho role `mcp_reader`:

```dotenv
MCP_READER_PASSWORD=replace_with_dedicated_password
MCP_DATASET_DATABASE_URL=postgresql://mcp_reader:replace_with_url_encoded_password@db:5432/market_research?sslmode=disable
```

Thay tên database và mật khẩu bằng cấu hình thực tế. Hai biến phải tương ứng cùng một mật khẩu riêng; ký tự đặc biệt trong DSN cần được URL-encode. Không tái sử dụng mật khẩu quản trị PostgreSQL. Có thể cấu hình `MCP_DATABASE_URL` riêng cho các tool đọc khác theo tài liệu.

Chạy lại `docker compose up -d --build` sau khi cấu hình. Nếu database đã tồn tại, làm theo quy trình cấp quyền lại trong [MCP reader bootstrap](docs/mcp-reader-bootstrap.md) thay vì xóa volume.

Chế độ chat đăng nhập sử dụng xác thực của ứng dụng. Chỉ khi demo cục bộ qua route dev mới bật `ASSISTANT_DEV_ROUTE=true` và `ASSISTANT_MCP_DEV_CHAT=true` theo [hướng dẫn MCP demo](docs/assistant-mcp-demo.md); khi triển khai công khai, tắt cả hai biến này và cấu hình bảo mật phù hợp.

## 6. Khai thác trợ lý thị trường AI

Trợ lý sử dụng Gemini để phân tích yêu cầu và lựa chọn công cụ MCP. MCP Server gọi các dịch vụ truy xuất dữ liệu đã đăng ký thay vì cho mô hình thực thi SQL tùy ý. Kết quả truy xuất được tổ chức thành bằng chứng; hệ thống kiểm tra và tổng hợp câu trả lời kèm trích dẫn, đồng thời có thể trả dữ liệu tra cứu hoặc thông báo thiếu căn cứ nếu chưa tổng hợp được.

Với văn bản pháp luật, pipeline RAG trích xuất nội dung PDF, phân đoạn theo cấu trúc văn bản và tạo embedding. Truy xuất kết hợp từ khóa và tìm kiếm ngữ nghĩa, giữ thông tin điều khoản và nguồn văn bản để đối chiếu.

Ví dụ câu hỏi:

- Phường Hải Châu thuộc Đà Nẵng có dân số, mật độ dân số và diện tích là bao nhiêu? Ghi rõ nguồn.
- Liệt kê 5 xã, phường có mật độ dân số cao nhất tại Đà Nẵng trong bộ dữ liệu đang có.
- Thống kê hồ sơ doanh nghiệp tại phường Thanh Khê theo nhóm ngành.
- Tra cứu Điều 1 của Luật Quy hoạch số 112/2025/QH15 từ kho văn bản của hệ thống, kèm nguồn.

Kết quả phụ thuộc vào dữ liệu đã nhập, phiên bản địa giới, cấu hình công cụ và khả năng truy xuất của mô hình.

## 7. Tài liệu kỹ thuật

- [Quy ước lưu trữ và nhập dữ liệu](docs/data-layout.md)
- [Hướng dẫn trợ lý MCP và demo CLI](docs/assistant-mcp-demo.md)
- [Thiết lập quyền đọc riêng cho MCP](docs/mcp-reader-bootstrap.md)
- [Luồng truy xuất văn bản pháp luật](docs/assistant-legal-source-flow.md)
- [Tài liệu WeMap SDK](docs/WeMap_SDK_Location_Based_Applications.docx)
- [Báo cáo hệ thống nghiên cứu thị trường Đà Nẵng](docs/Bao_cao_he_thong_nghien_cuu_thi_truong_Da_Nang.docx)

## 8. Giới hạn và hướng phát triển

- Dữ liệu dân số theo bản chụp không mặc nhiên là số liệu thống kê chính thức của năm thu thập; một số chỉ tiêu cấp xã còn thiếu.
- Danh mục doanh nghiệp không đại diện cho toàn bộ doanh nghiệp đang hoạt động. Tọa độ gần đúng và điểm chưa xác minh chỉ phục vụ tham khảo, không xác nhận địa chỉ thực tế.
- Dữ liệu OSM phụ thuộc độ phủ cộng đồng; bản đồ quy hoạch theo bản chụp không thay thế hồ sơ quy hoạch có hiệu lực.
- Trợ lý AI có thể trả kết quả chưa đầy đủ với các câu hỏi kết hợp nhiều nhóm dữ liệu; cần đối chiếu nguồn trước khi sử dụng.

Hướng phát triển tiếp theo là mở rộng độ phủ dữ liệu kinh tế cấp xã, xác minh vị trí doanh nghiệp, cập nhật dữ liệu theo định kỳ, bổ sung dữ liệu phục vụ khảo sát địa điểm kinh doanh và nâng cao chất lượng truy xuất, kiểm chứng của trợ lý AI.

## 9. An toàn dữ liệu

Không commit `.env`, API key, token, mật khẩu hoặc file backup chứa thông tin nhạy cảm lên repository công khai. Giữ nguyên thông tin nguồn và tuân thủ điều kiện sử dụng, giấy phép của từng bộ dữ liệu và dịch vụ bản đồ.

Market Atlas phục vụ nghiên cứu và hỗ trợ ra quyết định sơ bộ; không thay thế khảo sát thực địa, nguồn thống kê chính thức hoặc việc kiểm tra hồ sơ pháp lý có thẩm quyền.

## 10. Contributors

| Thành viên | Mã sinh viên | Đóng góp |
| --- | --- | --- |
| Nguyễn Minh Đức | 24022628 | Thu thập, chuẩn hóa dữ liệu, xây dựng cơ sở dữ liệu và viết báo cáo. |
| Phan Thị Hương Giang | 24022644 | Thu thập, chuẩn hóa dữ liệu, xây dựng cơ sở dữ liệu và viết báo cáo. |
| Nguyễn Văn Huy | 24022664 | Thiết kế kiến trúc, phát triển và tích hợp hệ thống chính. |
| Trần Lê Quân | 24022716 | Thu thập, chuẩn hóa dữ liệu, xây dựng cơ sở dữ liệu và thiết kế slide thuyết trình. |
| Nguyễn Thái Sơn | 24022728 | Thu thập, chuẩn hóa dữ liệu, xây dựng cơ sở dữ liệu và viết báo cáo. |
