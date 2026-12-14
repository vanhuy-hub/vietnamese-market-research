# Thử hội thoại nhiều lượt

Chạy migration trên **DB dev của dự án** từ thư mục gốc, khi PostgreSQL đang chạy:

```powershell
docker compose run --rm --no-deps migrate
cd backend
go test ./internal/assistant/... ./internal/rag/search ./internal/services ./internal/repositories ./internal/handlers ./internal/routes ./internal/modules ./internal/app
$env:ASSISTANT_DEV_ROUTE = "true"
go run ./cmd/api
```

Chạy `npm run dev` trong `frontend` ở terminal khác. Nếu chưa muốn dùng Gemini, dùng `VITE_ASSISTANT_KEYWORD_ONLY=true` cho Vite để bỏ embedding, và bỏ `ASSISTANT_ANSWER_MODEL` trong môi trường backend và file .env để bỏ bước sinh câu. Câu trích nguyên văn không cần model.

## Chat khách

Chat khách không được lưu vào PostgreSQL. Widget lưu tin nhắn và state trong trình duyệt rồi gửi state của lượt trước theo yêu cầu kế tiếp. “Bắt đầu lại” xóa ngữ cảnh nhưng không xóa tin nhắn; “Xóa lịch sử” trong widget xóa cả hai.

1. Hỏi “Điều 5 nói gì?”, tải lại trang rồi trả lời “Luật Quy hoạch”.
2. Hỏi “Điều 5 Luật Quy hoạch nói gì?” ở hội thoại mới. Nếu không sinh được câu, kiểm tra nguồn có Điều 5.
3. Hỏi “Văn bản quy hoạch”, rồi chọn ứng viên bằng nút trong chat.
4. Hỏi “Khi nào được điều chỉnh cục bộ quy hoạch tỉnh?”; kiểm tra nguồn hoặc thông báo thiếu căn cứ.
5. Hỏi “Điều kiện tự nhiên của tỉnh Bắc Ninh”. Chỉ có các chỉ tiêu thật trong kho, không suy đoán địa hình hay thổ nhưỡng.
6. Hỏi “Dân số Hà Nội năm 2025?”, sau đó “Thế năm 2024?” rồi “Chuyển sang Đà Nẵng”.

## Chat có tài khoản qua API

Đặt biến `$token` bằng access token của tài khoản dev trong terminal của bạn. Không chia sẻ token. Hai lệnh sử dụng cùng backend mà frontend đang gọi:

```powershell
$base = 'http://localhost:8080/api/v1'
$headers = @{ Authorization = "Bearer $token" }
$cid = (Invoke-RestMethod -Method Post -Uri "$base/chat/conversations" -Headers $headers).data.id
$id = [guid]::NewGuid().ToString()
$payload = @{ content = 'Điều 5 nói gì?'; client_message_id = $id } | ConvertTo-Json
Invoke-RestMethod -Method Post -Uri "$base/chat/conversations/$cid/messages" -Headers $headers -ContentType 'application/json; charset=utf-8' -Body ([Text.Encoding]::UTF8.GetBytes($payload))
```

Gửi lại đúng payload với cùng UUID phải trả về cùng các ID tin nhắn, không chèn bản sao. Dùng UUID mới để trả lời “Luật Quy hoạch” trong cùng cuộc trò chuyện. Dùng token của tài khoản khác để kiểm tra quyền sở hữu: phải nhận 404, không thấy nội dung. Khi lỗi giữa chừng, tin nhắn người dùng đã ghi vẫn tồn tại; thử lại với cùng UUID. Nếu có hai lượt khác nhau đồng thời, một lượt có thể nhận 409 và cần thử lại. Không giữ lock SQL khi tra cứu hoặc gọi Gemini.

MVP chưa nối widget khách sang phiên đăng nhập frontend, chưa nhập chat khách vào tài khoản và chưa mở nhánh trend/comparison/ranking/screening.
