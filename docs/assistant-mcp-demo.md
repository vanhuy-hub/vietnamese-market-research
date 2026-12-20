# Demo: Gemini tự chọn công cụ MCP

Demo độc lập, không dùng router/regex hay Assistant Planner của API đang chạy. Không cần restart backend, chạy migration hoặc nạp lại vector.

1. `cmd/mcp` tạo một pool PostgreSQL, đăng ký các adapter chỉ đọc, chạy MCP **stdio**. Công cụ gọi lại Go services, sqlc và RAG hiện có. `get_economic_indicator` vẫn hỗ trợ client cũ.
2. `cmd/mcp-ask` khởi động executable MCP, thực hiện `tools/list`, gửi system prompt + mô tả/schema tool + câu hỏi cho Gemini. Gemini chọn `functionCall`; CLI gọi `tools/call` trên MCP, chuyển `functionResponse` trở lại, có thể lặp nhiều bước. Không cho model tạo SQL hay tự truy cập PostgreSQL.
3. Lượt Gemini cuối không có tools và không nhận nháp chưa xác minh: chỉ nhận câu hỏi + bằng chứng `E1`, `E2`... Composer phải gắn nguồn cho từng nhận định; Go loại nguồn không tồn tại, tự in metadata nguồn và URL có trong kết quả. `-evidence` in JSON nguồn để so lại số liệu. Kiểm tra ID nguồn không đồng nghĩa kiểm chứng tự động mọi câu chữ/số trong diễn giải.
4. Các tính toán chuyên biệt không được tạo giả: intent/router, Composer cũ và điểm sàng lọc dự án không phải công cụ dữ liệu. Khi so sánh dự án, model có thể gọi nguồn định lượng, GIS/OSM và pháp lý; thiếu giá đất, quy hoạch vị trí hoặc dữ liệu khác thì phải nói thiếu.

## PowerShell (từ backend)

```powershell
cd 'D:\Code\AI_Project\MarketResearchingWebsite\backend'
[Console]::OutputEncoding = [Text.UTF8Encoding]::new()

# Chỉ cần nếu DATABASE_URL hiện tại trỏ tới hostname Docker (ví dụ db:5432).
# Dùng cùng user/password/tên DB đã cấu hình trên máy; Compose mặc định publish 5433.
# $env:DATABASE_URL = 'postgresql://USER:PASSWORD@127.0.0.1:5433/DBNAME?sslmode=disable'

# Key: GOOGLE_API_KEY hoặc GEMINI_API_KEY. Model: -model / MCP_ASK_MODEL /
# ASSISTANT_ANSWER_MODEL / ASSISTANT_PLANNER_MODEL. Chọn model sinh văn bản hỗ trợ function calling.
# Biến môi trường PowerShell ưu tiên hơn backend/.env rồi mới đến .env ở root.
$McpExe = Join-Path $env:TEMP 'market-research-mcp.exe'

go test ./cmd/mcp ./cmd/mcp-ask
go build -o $McpExe ./cmd/mcp
go run ./cmd/mcp-ask -server $McpExe -list-tools

go run ./cmd/mcp-ask -server $McpExe -trace -q "Dân số Hà Nội năm 2025 là bao nhiêu? Cho biết nguồn."
go run ./cmd/mcp-ask -server $McpExe -trace -evidence -q "So sánh Hà Nội và Bắc Ninh để mở khu công nghiệp."
```

Để chẩn đoán request chờ lâu, thêm -no-timeout vào lệnh hỏi; cờ này bỏ giới hạn 30 giây mỗi request Gemini và 150 giây tổng của CLI, không bỏ giới hạn truy vấn của server MCP. Dừng bằng Ctrl+C.

Mỗi lệnh là một lượt độc lập, không ghi lịch sử chat. `-trace` in tên tool và mã evidence lên stderr. Lỗi Gemini 429 báo riêng và không tự trả lời từ kiến thức model. Nếu Composer lỗi sau khi đã tra được, in evidence để đối chiếu. SQL và nghiệp vụ gốc không đổi; dùng tài khoản PostgreSQL quyền đọc riêng nếu đưa MCP ra ngoài máy dev.

Tham khảo: [Gemini function calling](https://ai.google.dev/gemini-api/docs/function-calling) và [Go MCP SDK](https://github.com/modelcontextprotocol/go-sdk).

## Catalog và query có cấu trúc

- `search_data_catalog` tìm mã có thật bằng tên, từ đồng nghĩa hoặc mã. Thêm `areas` để xem năm có quan sát cho từng cặp địa bàn–chỉ tiêu; `include_definitions` lấy thêm nguồn và quy tắc tổng hợp cho tối đa 5 kết quả đầu.
- `query_indicators` gộp `lookup`, `compare`, `series` và `rank` (xếp hạng tỉnh/thành). Khi hỏi số liệu, CLI ưu tiên tool này. Luật, GIS và OSM vẫn dùng các tool riêng.
- Go phân giải địa bàn và chỉ tiêu qua catalog, tái dùng service và truy vấn sqlc hiện có. Không có tham số SQL. Với một năm cụ thể, không tự lùi sang năm trước khi thiếu số. Nếu không chỉ định năm, phép so sánh chỉ chọn năm có dữ liệu cho mọi cặp; không có năm chung thì báo rõ. Trạng thái `partial` trả lại phần dùng được cùng các ô thiếu.
- Mỗi quan sát giữ nguồn, đơn vị và lát dữ liệu riêng. Trong trả lời chỉ so các dòng tương thích; không gộp lát dữ liệu khác nhau hoặc đánh đồng số liệu đã quy đổi với thống kê gốc.

Ví dụ tham số cho tool `query_indicators` (LLM tạo, người dùng chỉ cần nhập câu hỏi):

```json
{"operation":"compare","indicators":["freight_volume","active_enterprises"],"areas":["Bắc Ninh","Hải Phòng"],"year":2025,"boundary_code":"vn_admin_2025_34"}
```

```powershell
go test ./internal/assistant/mcpquery ./cmd/mcp ./cmd/mcp-ask
go build -o $McpExe ./cmd/mcp
go run ./cmd/mcp-ask -server $McpExe -model gemini-3.5-flash-lite -trace -evidence -q "So sánh khối lượng hàng vận chuyển và số doanh nghiệp đang hoạt động của Bắc Ninh và Hải Phòng năm 2025, theo địa giới sau sáp nhập. Ghi rõ phần thiếu."
```

Không cần thêm migration hay chạy sqlc generate vì không sửa query SQL.


## Dùng MCP trong API thật (opt-in)

- `internal/mcpserver` chia sẻ tool giữa CLI stdio và API. API dùng MCP in-memory với pool PostgreSQL chỉ đọc riêng; không cần chạy `mcp.exe`.
- `ASSISTANT_CHAT_ENGINE=mcp` bật engine cho `POST /api/v1/chat/conversations/:conversationID/messages` (Bearer token). Chưa bật thì vẫn dùng assistant cũ. State giới hạn ba câu gần nhất và một câu chờ làm rõ được lưu qua ChatService như trước.
- Widget hiện gửi qua route dành cho môi trường dev. Để thử ngay trên widget, chỉ ở máy dev đặt thêm `ASSISTANT_DEV_ROUTE=true` và `ASSISTANT_MCP_DEV_CHAT=true`. Tra cứu gắn tài liệu, keyword-only hoặc scope thời điểm tường minh vẫn đi engine cũ. Không bật route dev công khai.
- API MCP hiện cấp nguồn riêng từng dòng chỉ tiêu, từng đoạn luật. Cho phép nhóm query chỉ tiêu, resolver địa bàn/văn bản và RAG pháp lý. CLI vẫn giữ toàn bộ catalog; chưa đưa output mọi tool OSM/phân tích đầu tư lên API.
- Nếu chạy Docker, đặt biến trong `.env` ở thư mục gốc mà `compose.yaml` nạp. Chọn `MCP_ASK_MODEL` hoặc dùng sẵn `ASSISTANT_ANSWER_MODEL`. Không thay khóa hay chạy migration/import để bật engine.

Từ thư mục `backend`, kiểm tra riêng bước truy xuất trước khi thử Gemini:

```powershell
go test ./internal/mcpagent ./internal/mcpbridge ./internal/assistant/mcpquery ./internal/modules ./cmd/mcp ./cmd/mcp-ask
$McpExe = Join-Path $env:TEMP 'market-research-mcp.exe'
go build -o $McpExe ./cmd/mcp
go run ./cmd/mcp-ask -server $McpExe -smoke-legal
```

`-smoke-legal` kiểm tra trực tiếp số hiệu 72/2020/QH14 và yêu cầu đoạn có Điều, trang, URL nguồn. Nó dùng keyword-only, không gọi Gemini sinh câu trả lời hoặc embedding. Nếu dùng CLI với `-evidence`, JSON hiện gồm cả kết quả không được Composer trích để phân biệt tool trả JSON với tool có bằng chứng.

Từ thư mục gốc sau khi cấu hình:

```powershell
docker compose up -d --no-deps --build backend
```

Thử trong một cuộc chat: hỏi dân số Hà Nội và Bắc Ninh năm 2025, tiếp theo “Còn năm 2024?”, rồi đổi chủ đề sang trách nhiệm của doanh nghiệp trong Luật Bảo vệ môi trường. Yêu cầu đúng địa bàn/năm, nguồn mở được và không kế thừa địa bàn sang câu hỏi luật mới. Nhãn `lookup_only` nghĩa là đã lấy được nguồn nhưng chưa tổng hợp được.


## MCP v2: catalog giới hạn, đăng nhập thật và sàng lọc đầu tư

- Đặt `VITE_CHAT_ENGINE=mcp`, `ASSISTANT_CHAT_ENGINE=mcp` và `MCP_ASK_MODEL` trong `.env` gốc. Bản production dùng route chat đăng nhập; không bật `ASSISTANT_DEV_ROUTE` hay `ASSISTANT_MCP_DEV_CHAT`. Origin của frontend phải nằm trong `CORS_ALLOWED_ORIGINS`; localhost và 127.0.0.1 không được trộn cho cookie. Bật cookie Secure khi triển khai HTTPS.
- Widget dùng cookie HttpOnly của auth hiện có và tạo/lấy lịch sử từng conversation. Route chat vẫn nhận Bearer cho script; yêu cầu ghi bằng cookie phải có Origin nằm trong danh sách cấu hình. Không để access token trong VITE/localStorage.
- MCP mở một pool riêng, đặt PostgreSQL ở chế độ giao dịch chỉ đọc. Prod nên cấp role có quyền SELECT tối thiểu qua `MCP_DATABASE_URL`. Việc lưu chat và archive dùng pool ghi hiện có.
- Catalog theo nhóm lấy từ các tool thực sự đăng ký, tối đa 15 mục; nếu chưa rõ nhóm thì đưa bộ tool chung để Gemini chọn. Dữ liệu luật đọc trực tiếp có nhãn không xác nhận hiệu lực; OSM không thay thế nguồn quy hoạch/thống kê.
- Lượt sàng lọc và từng ứng viên được lưu cùng transaction với câu trả lời. Phải áp dụng migration **000029** trước khi thử sàng lọc trên chat đăng nhập. Lượt nối tiếp đọc phạm vi đã lưu của đúng chủ hội thoại và gọi lại tool, không dùng số liệu cũ làm nguồn mới. Chỉ **logistics-v1** có mô hình chấm điểm đã xác minh; ngành khác dùng hồ sơ dữ liệu nền, không coi là có bộ trọng số. Kho thiếu bảng giá đất/lớp chính thức thì trả chưa xác minh, không suy ra từ RAG/OSM.
- Phản hồi Gemini 429 không retry. Lỗi tạm thời hoặc JSON tổng hợp lỗi có tối đa một lần thử lại trong ngân sách lượt. Giữ nguồn qua `lookup_only` khi không tổng hợp/kiểm tra được. Không tự chuyển một lỗi Gemini thành lời gọi cùng provider qua legacy.
- Bộ 100 câu `backend/internal/mcpbridge/testdata/investment_questions.tsv` được dùng cho hồi quy **offline phạm vi catalog và state**, không đo độ chính xác câu trả lời Gemini. Chạy `go test -count=1 ./internal/mcpbridge ./internal/mcpagent ./internal/middlewares` từ backend.
- Shadow end-to-end: chạy **hai API test local** (một legacy, một MCP), đã migrate và dùng tài khoản test riêng. Từ repo chạy `powershell -File .\docs\mcp-shadow.ps1 -RunPair` sau khi cấp hai biến token test được nêu trong script. Mặc định thử 8 ca; chỉ dùng `-MaxCases 100` sau khi ca đầu ổn và đủ quota. Hai ca chỉ thị SQL/xóa dữ liệu không replay live; fixture offline vẫn bao gồm. Script lưu trạng thái, số nguồn và thời gian, không in token. Cần chấm đúng/sai dựa trên nguồn riêng; không dùng HTTP 200 để tuyên bố thành công.
