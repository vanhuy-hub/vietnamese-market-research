# Vietnamese Market Research

**Nền tảng nghiên cứu thị trường đa nguồn với bản đồ số và trợ lý AI** — tập trung phân tích **thành phố Đà Nẵng**.

> **Lưu ý về số liệu:** Nội dung `README.md` mô tả kiến trúc, luồng dữ liệu và cấu trúc theo mã nguồn, migration và artifact hiện có trong repository. Các số đếm từ artifact là số liệu ở tệp nguồn/staging; không khẳng định đã được nhập đầy đủ vào cơ sở dữ liệu hoặc đã được kiểm thử trên môi trường chạy thực tế.

---

## Mục lục

1. [Giới thiệu & Phạm vi nghiên cứu](#1-giới-thiệu--phạm-vi-nghiên-cứu)
2. [Kiến trúc hệ thống & Công nghệ](#2-kiến-trúc-hệ-thống--công-nghệ)
3. [Nguồn dữ liệu & Pipeline xử lý](#3-nguồn-dữ-liệu--pipeline-xử-lý)
4. [Cơ sở dữ liệu & Quy mô artifact hiện có](#4-cơ-sở-dữ-liệu--quy-mô-artifact-hiện-có)
5. [API & Trợ lý AI (MCP + Hybrid RAG)](#5-api--trợ-lý-ai-mcp--hybrid-rag)
6. [Cấu trúc thư mục chính](#6-cấu-trúc-thư-mục-chính)
7. [Cài đặt & Chạy dự án](#7-cài-đặt--chạy-dự-án)
8. [Hạn chế hiện tại & Hướng phát triển](#8-hạn-chế-hiện-tại--hướng-phát-triển)
9. [Nguồn dữ liệu tham khảo](#9-nguồn-dữ-liệu-tham-khảo)
10. [Thành viên nhóm & Phân công](#10-thành-viên-nhóm--phân-công)

---

## 1. Giới thiệu & Phạm vi nghiên cứu

Hệ thống hỗ trợ nghiên cứu thị trường bằng cách đặt các dữ kiện về dân cư, chỉ tiêu kinh tế - xã hội, hạ tầng, doanh nghiệp, quy hoạch xây dựng và bối cảnh pháp lý trên **cùng địa bàn, cùng kỳ và cùng nguồn**. Trọng tâm của đề tài là:

- **Truy xuất nguồn gốc (provenance)** rõ ràng cho từng số liệu và trích dẫn.
- **Khả năng so sánh theo địa giới** được chuẩn hóa bằng mã hành chính chính thức thay vì ghép theo tên.
- **Trung thực khi dữ liệu còn thiếu** hoặc tọa độ chỉ là ứng viên chưa xác minh thực địa.

### Phạm vi triển khai

- **Sản phẩm:** Giữ trang khám phá thị trường trên phạm vi cả nước và triển khai dữ liệu sâu hơn ở cấp thành phố / xã, phường khi người dùng chọn **TP. Đà Nẵng**.
- **Địa giới 2025:** Liên kết **94 đơn vị cấp xã** gồm **23 phường, 70 xã và 1 đặc khu** theo artifact địa giới.
- **Chức năng hiện có:** Thống kê thị trường, bản đồ hành chính, dữ liệu OSM, danh bạ doanh nghiệp, bản đồ quy hoạch xây dựng, danh mục văn bản pháp luật và chatbot trợ lý AI.
- **Lưu ý nghiệp vụ:** Quy hoạch xây dựng ArcGIS được nhập thành lớp riêng, không đồng nhất với quy hoạch sử dụng đất hay giá đất giao dịch. Dữ liệu dân số cấp xã phục vụ bản đồ không được trình bày như điều tra dân số năm hiện tại; đặc khu Hoàng Sa để trống khi nguồn không có giá trị xác thực.

---

## 2. Kiến trúc hệ thống & Công nghệ

Hệ thống triển khai theo hai hướng: **(1) Xây dựng, chuẩn hóa và liên kết dữ liệu đa nguồn** và **(2) Khai thác qua giao diện bản đồ số và truy vấn ngôn ngữ tự nhiên**.

```text
Nguồn dữ liệu (PXWeb, OSM, hồ sơ ĐN, PDF, doanh nghiệp)
  -> Xử lý dữ liệu (Raw -> Staging -> Silver -> Gold; QA & provenance)
  -> Nền tảng (PostgreSQL, PostGIS, pgvector, Redis; Go API)
  -> Khai thác (React + WeMap, thống kê, chatbot MCP)
```

| Tầng | Công nghệ / Thành phần chính |
| --- | --- |
| **Frontend** | React, TypeScript, React Router (loader theo URL), WeMap GL JS |
| **Backend API** | Go + Gin (`router -> handler -> service -> repository/sqlc -> PostgreSQL`) |
| **Cơ sở dữ liệu** | PostgreSQL với PostGIS (không gian) và pgvector (tìm kiếm vector) |
| **Cache / Phụ trợ** | Redis (phục vụ một số thành phần phiên đăng nhập / giới hạn lưu lượng) |
| **Thu thập & ETL** | Python (`crawl/scripts`, `crawl/src/craweb`), `osm2pgsql Flex` + Lua, Go importers |
| **RAG / OCR** | `rag-extract` (`pdftoppm` + Tesseract tùy chọn), `rag-chunk`, `rag-embed` |
| **Trợ lý AI** | MCP (`cmd/mcp` qua `stdio` CLI và `mcpbridge` in-memory cho web chat), Gemini function calling |

---

## 3. Nguồn dữ liệu & Pipeline xử lý

### Các nhóm dữ liệu đầu vào

| Nhóm dữ liệu | Nguồn / Artifact chính | Định dạng | Cách thu thập |
| --- | --- | --- | --- |
| Địa giới hành chính | `bando.danang.gov.vn`; `backend/data/danang-boundary-staging` | GeoJSON, manifest | Trích xuất, đối chiếu mã |
| Dân số cấp xã | `backend/data/danang-population-staging` | JSON, QA report | Trích trường, kiểm mã |
| Kinh tế - xã hội | PXWeb / NSO (`nso.gov.vn`) và `crawl/config` | JSON-stat, JSON | Crawler, giải mã đa chiều |
| Giao thông, POI, tài nguyên | OSM PBF và Lua chọn feature | PBF -> PostGIS | `osm2pgsql Flex`, Go importer |
| Quy hoạch xây dựng | ArcGIS Sở Xây dựng; `backend/data/danang-planning-staging` | JSON geometry, metadata | Crawler theo ID, checksum |
| Doanh nghiệp | Workbook, Nominatim / VIETMAP staging | XLSX -> JSON | Chuẩn hóa, geocode ứng viên |
| Văn bản pháp luật | PDF và metadata nguồn | PDF -> text/chunk/vector | Trích xuất, OCR chọn lọc |

### Quy trình ETL phân tầng

- **Raw -> Staging -> Silver -> Gold** là mô hình logic (`crawl/data` và `backend/data` giữ tệp; PostgreSQL dùng các schema `catalog`, `silver`, `gold` cùng các schema chuyên biệt `gis`, `business`, `planning`, `rag`, `chat`).
- **Extract:** Thu thập tệp gốc kèm manifest, checksum và thời điểm lấy (crawler không ghi trực tiếp vào DB trong luồng artifact).
- **Transform:** Giải mã JSON-stat, chuẩn hóa mã hành chính, kỳ thống kê, đơn vị đo và hệ tọa độ (WGS84 cho frontend).
- **Validate:** Kiểm mã, số dòng, trùng khóa, hình học, độ phủ và sai khác giữa địa giới nguồn với địa giới hiển thị.
- **Load:** Importer Go ghi vào schema đích trong transaction; API chỉ đọc từ bảng phục vụ.

### Đặc điểm xử lý theo từng luồng

- **Địa không gian (Địa giới, OSM, Quy hoạch):** Liên kết địa giới theo mã chính thức và phiên bản `boundary_set`; lọc OSM qua `selected_features.lua` + `osm2pgsql Flex`; nhập quy hoạch ArcGIS kèm checksum và liên kết xã qua giao không gian.
- **Thống kê & Hài hòa địa giới:** Chuyển đổi qua `gis.admin_area_crosswalk_entries` và `catalog.indicator_aggregation_rules`. Nếu thiếu ánh xạ hợp lệ sang địa giới 2025, hệ thống giữ nhãn *chưa hài hòa* thay vì tự chia đều.
- **Doanh nghiệp & Định vị:** Khóa nhận diện ưu tiên mã số thuế (nếu thiếu dùng cặp tên + địa chỉ chuẩn hóa). Tách riêng doanh nghiệp, nguồn danh mục và địa điểm (trụ sở khác nhà máy/kho). Điểm geocode Nominatim/VIETMAP chưa xác minh được gắn nhãn độ tin cậy `location_accuracy`.
- **Văn bản pháp luật (RAG):** Trích text từng trang PDF (có tùy chọn OCR `pdftoppm + Tesseract`), phân đoạn giữ cấu trúc Điều/Khoản/Điểm kèm số trang và metadata, sau đó tạo vector 1536 chiều lưu trong `rag.chunk_embeddings`.

---

## 4. Cơ sở dữ liệu & Quy mô artifact hiện có

### Các nhóm schema chính (xoay quanh trục `admin_area_id`)

| Schema / Bảng tiêu biểu | Vai trò | Khóa liên kết chính |
| --- | --- | --- |
| `gis.boundary_sets`, `gis.admin_areas` | Phiên bản địa giới, đơn vị hành chính và polygon | `boundary_set_id`, `admin_area_id` |
| `catalog.sources`, `datasets`, `indicators` | Nguồn dữ liệu và định nghĩa chỉ tiêu | `source_id`, `dataset_id`, `indicator_id` |
| `silver.observations`; `gold.indicator_values` | Quan sát chuẩn và dữ liệu phục vụ API | `indicator_id`, `area_id`, `period` |
| `gis.osm_features`, `osm_feature_admin_areas` | Đối tượng OSM và địa bàn giao cắt | `feature_id`, `admin_area_id` |
| `business.enterprises`, `enterprise_locations`, `enterprise_sources` | Hồ sơ, địa điểm và nguồn doanh nghiệp | `enterprise_id`, `admin_area_id` |
| `planning.layers`, `import_runs`, `features`, `feature_admin_areas` | Lớp quy hoạch, đối tượng và độ phủ | `layer_id`, `run_id`, `admin_area_id` |
| `rag.legal_documents`, `document_scopes`, `chunk_embeddings` | Văn bản pháp luật, phạm vi và vector | `document_id`, `chunk_id` |
| `chat.conversations`, `messages`, `conversation_states` | Lịch sử và ngữ cảnh hội thoại | `conversation_id`, `owner_id` |

### Quy mô xác nhận được từ artifact / staging

| Chỉ số | Giá trị trong artifact | Giới hạn diễn giải |
| --- | --- | --- |
| Đơn vị cấp xã Đà Nẵng | `94` (23 phường, 70 xã, 1 đặc khu) | Từ manifest/QA, chưa phải truy vấn DB |
| Dân số cấp xã | `93` đơn vị có số dân | Hoàng Sa để trống; không phải điều tra mới |
| Quy hoạch chung lớp 5 | `771` feature trong staging | QA chưa xác nhận topology / độ phủ mới |
| Ranh giới phân khu lớp 8 | `7` feature trong staging | Không đồng nghĩa chỉ có 7 đồ án hiệu lực |
| Một staging DN VIETMAP | `1.242` dòng (`verified_count = 0`) | Dòng ứng viên, chưa phải DN đã xác minh |
| OSM, chỉ tiêu, văn bản, embedding | Chưa chốt số | Cần đối soát trực tiếp snapshot DB triển khai |

---

## 5. API & Trợ lý AI (MCP + Hybrid RAG)

### Các nhóm endpoint chính

- `/api/v1/market/*` — chỉ tiêu thống kê thị trường.
- `/api/v1/planning/layers`, `/coverage`, `/features` — dữ liệu lớp quy hoạch, độ phủ và truy vấn theo `bbox`/zoom.
- `/api/v1/enterprises` — tra cứu danh bạ doanh nghiệp.
- `/api/v1/chat/conversations/:id/messages` — hội thoại trợ lý AI cho người dùng đã đăng nhập.

### Cơ chế MCP & Kiểm chứng nguồn

Đặt `ASSISTANT_CHAT_ENGINE=mcp` để bật tuyến chat MCP in-memory trong `backend/internal/app/application.go`:

1. `ChatService` (`services/chat.send.go: SendMessage`) kiểm chủ hội thoại, idempotency, tải state và gọi `mcpbridge`.
2. `mcpbridge` (`mcpbridge/answerer.go`) nối in-memory với `mcpserver` (dùng chung bộ tool với `cmd/mcp` CLI), giới hạn đồng thời/thời gian, chiếu kết quả thành `Evidence` và kiểm claim.
3. `mcpagent` (`mcpagent/engine.go`, `ask.go`) nạp catalog qua `tools/list`, gửi schema cho Gemini và lặp `functionCall` -> `tools/call` trên read-only pool.
4. Một lượt Gemini riêng (không còn tool definitions) sinh `claims` gắn mã nguồn; `mcpbridge/claim_validation.go` kiểm số, năm, đơn vị và trả `lookup_only` nếu không đủ căn cứ.

**Các nhóm tool MCP tiêu biểu:**
- Chỉ tiêu: `search_data_catalog` -> `query_indicators`
- Địa giới & lân cận: `resolve_admin_area` -> `list_locality_neighbors`
- Quy hoạch: `search_planning_location` -> `resolve_planning_location` -> `get_planning_at_point`; `search_planning_projects`
- Doanh nghiệp: `list_enterprise_catalogs` -> `search_enterprises`
- Pháp luật: `resolve_legal_document` -> `search_legal_evidence`

**Hybrid Retrieval cho văn bản pháp luật:** Kết hợp tìm chính xác (số hiệu/Điều/Khoản), full-text keyword và tìm kiếm vector trên `pgvector`, hợp nhất thứ hạng theo công thức Reciprocal Rank Fusion ($\frac{1}{60 + \text{thứ hạng}}$) trong `retrieval.go`, sau đó ưu tiên theo metadata (phạm vi, ngày, loại bản ghi).

**Ví dụ luồng xuyên hệ thống:** Với câu hỏi *"Khu vực Sơn Trà có những phân khu nào và quyết định gì?"*, hệ thống gọi `resolve_admin_area` -> `search_planning_projects` (read-only pool) -> chiếu `Evidence` -> tổng hợp `claims` gắn `evidence_id` -> kiểm nguồn qua `claim_validation.go` -> lưu transaction và hiển thị kèm nguồn trích dẫn.

---

## 6. Cấu trúc thư mục chính

```text
.
├── backend/
│   ├── cmd/
│   │   ├── mcp/                              # MCP server chế độ CLI (stdio)
│   │   └── import-danang-population/         # Importer dân số cấp xã Đà Nẵng
│   ├── config/osm/selected_features.lua      # Luật lọc đối tượng OSM
│   ├── data/                                 # Staging artifacts (boundary, population, planning, enterprises)
│   ├── db/migration/                         # Migrations (000003..000039)
│   └── internal/
│       ├── app/application.go                # Gắn route & chọn engine chat theo cấu hình
│       ├── importers/{osm,planning,enterprises}/
│       ├── services/{planning.service.go,chat.send.go}
│       ├── rag/{extractor,chunker,embed,search}/
│       ├── mcpbridge/{answerer.go,claim_validation.go}
│       ├── mcpagent/{engine.go,ask.go}
│       └── mcpserver/tools.go                # Đăng ký tool chỉ đọc & giới hạn payload
├── crawl/
│   ├── config/                               # Cấu hình thu thập PXWeb/NSO
│   ├── data/                                 # Dữ liệu thô tải về
│   ├── scripts/                              # Scripts trích xuất địa giới, dân số, quy hoạch, doanh nghiệp
│   └── src/craweb/
└── frontend/
    └── src/
        ├── router/index.tsx
        ├── pages/{ProvinceDetailPage.tsx,WardDetailPage.tsx}
        └── components/PlanningMapSection.tsx # Bản đồ quy hoạch theo bbox trên WeMap
```

---

## 7. Cài đặt & Chạy dự án

> Phần này nhóm cần bổ sung đúng lệnh chạy, phiên bản công cụ và biến môi trường theo cấu hình thực tế trong repository.

### Yêu cầu môi trường
- `[Bổ sung phiên bản Go]`
- `[Bổ sung phiên bản Node.js / trình quản lý gói]`
- `[Bổ sung phiên bản Python cho crawl/scripts]`
- PostgreSQL (kèm extension `PostGIS` và `pgvector`) & Redis
- `pdftoppm` và `Tesseract` *(tùy chọn nếu chạy OCR PDF)*

### Biến môi trường chính
- `ASSISTANT_CHAT_ENGINE=mcp` *(bật MCP answerer cho tuyến chat web)*
- `[Bổ sung DATABASE_URL, REDIS_URL, Gemini API key, WeMap API key, embedding model...]`

### Các bước chạy cơ bản
```bash
# 1. Clone repository
git clone https://github.com/vanhuy-hub/vietnamese-market-research.git
cd vietnamese-market-research

# 2. Thiết lập biến môi trường & migration cơ sở dữ liệu
# [Bổ sung lệnh tạo .env và chạy migration]

# 3. Chạy Backend API
# [Bổ sung lệnh chạy Go API]

# 4. Chạy Frontend
# [Bổ sung lệnh cài dependencies & chạy dev server]

# 5. Chạy pipeline RAG (nếu cần)
# Các lệnh có trong tài liệu: rag-extract, rag-chunk, rag-embed
```

---

## 8. Hạn chế hiện tại & Hướng phát triển

### Hạn chế cần lưu ý
- **Quy hoạch ArcGIS staging:** Cần đối chiếu độ phủ với địa giới Đà Nẵng sau sáp nhập; staging chưa kiểm topology validity, hiệu lực pháp lý từng đồ án và quyền tái phân phối.
- **Doanh nghiệp:** Tọa độ hiện là ứng viên cần xác minh (staging VIETMAP có `verified_count = 0`), không dùng số dòng danh mục làm tổng số doanh nghiệp đang hoạt động.
- **Dân số cấp xã:** Là dữ liệu tổng hợp phục vụ bản đồ, không tự quy đổi thành điều tra 2026; Hoàng Sa để thiếu dữ liệu, không phải bằng 0.
- **OSM:** Độ phủ không đồng đều; không thay thế khảo sát thực địa hay hồ sơ quy hoạch chính thức.
- **Trợ lý AI:** `claim_validation.go` giúp giảm rủi ro nhưng không chứng minh mọi diễn giải đều đúng; cần kiểm lại văn bản gốc với câu hỏi pháp lý, quy hoạch và đầu tư.

### Hướng phát triển
- Đối soát dữ liệu đã import trên một snapshot cố định (số lượng theo bảng, địa bàn, nguồn, kỳ, tỷ lệ thiếu) và bổ sung QA topology/độ phủ quy hoạch.
- Ưu tiên xác minh mẫu doanh nghiệp tại khu vực Đà Nẵng cũ và Chu Lai; tách rõ trụ sở, nhà máy, kho và công bố độ chính xác tọa độ.
- Bổ sung dữ liệu **quy hoạch sử dụng đất** và **bảng giá đất** từ nguồn pháp lý phù hợp, tách biệt khỏi quy hoạch xây dựng và giá giao dịch.
- Đánh giá chatbot bằng bộ câu hỏi thực tế về chọn tool, độ chính xác nguồn, xử lý mơ hồ, dữ liệu thiếu và tính nhất quán qua nhiều lượt hội thoại.

---

## 9. Nguồn dữ liệu tham khảo

- Cổng thông tin bản đồ Đà Nẵng: https://bando.danang.gov.vn/
- Cổng thông tin quy hoạch xây dựng Đà Nẵng: https://thongtinquyhoachxaydung.danang.gov.vn/
- Dữ liệu OpenStreetMap (Geofabrik Vietnam): https://download.geofabrik.de/asia/vietnam.html
- Cục Thống kê (NSO): https://www.nso.gov.vn/so-lieu-thong-ke/


---
