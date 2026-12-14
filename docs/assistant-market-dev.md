# Kiểm tra luồng chatbot nghiên cứu thị trường

Từ thư mục gốc, với PostgreSQL dev đang chạy và danh mục chỉ tiêu đã được seed:

```powershell
docker compose run --rm --no-deps migrate
Set-Location backend
go test ./internal/assistant/... ./internal/services ./internal/repositories ./internal/app
Set-Location ../frontend
npm run build
```

Sau đó chạy lại backend/frontend như quy trình dev của dự án. Widget khách dùng
`/api/v1/assistant/messages` với `ASSISTANT_DEV_ROUTE=true`. API chat đăng nhập
vẫn dùng JWT và `client_message_id`; không cần gửi state từ trình duyệt.

| Hỏi thử | Kiểm tra |
| --- | --- |
| Điểm hoạt động logistics → Bắc Ninh | Chỉ hỏi tỉnh ở lượt đầu, sau đó dùng chỉ tiêu đã nhớ. |
| Khối lượng hàng hóa vận chuyển tỉnh Bắc Ninh | Chọn năm mới nhất thực sự có dữ liệu của chỉ tiêu. |
| Dân số Hà Nội từ 2020 đến 2024 | Các mốc có dữ liệu; không bịa năm thiếu, không gộp phân tổ. |
| So sánh dân số Hà Nội và TP.HCM | Lấy năm chung, kiểm tra đơn vị và phân tổ, tính chênh lệch bằng Go. |
| Có bao nhiêu trường đại học ở Hà Nội? | Dùng OpenStreetMap; ghi là số đối tượng trên bản đồ, không phải tổng chính thức. |
| Hạ tầng kết nối Hà Nội / Sông hồ tại Bắc Ninh | Có citation OpenStreetMap cho từng nhóm có dữ liệu. |
| Đặc điểm kinh tế Hà Nội / Điều kiện tự nhiên Bắc Ninh | Năm riêng theo chỉ tiêu; chỉ hiện nguồn và dữ liệu thực có. |
| Thế năm 2023? / Còn TP.HCM? / So với Hà Nội? | Tái dùng ngữ cảnh thị trường của lượt trước. |

Các trường hợp âm: không có năm chung; đơn vị/phân tổ không khớp; OSM không trả
bản ghi (không suy ra 0); chỉ tiêu có trong catalog nhưng không có ở địa bàn;
khách mở lại widget với state cũ không có schema_version.

Giữ nguyên luồng luật và quyền sở hữu chat. Kiểm tra riêng JWT: retry cùng UUID
không ghi hai câu trả lời; hai lượt tranh cùng version kết thúc đúng một lần mỗi
lượt hoàn tất, lượt xung đột có thể retry; tài khoản khác không đọc được hội thoại.

Phần mở rộng dữ liệu (DEM, thêm nhóm tiện ích, nhập quy hoạch tỉnh/RAG và nguồn
hành chính chính thức) không nằm trong thay đổi này; không lấy suy luận thay cho
dữ liệu bị thiếu. Migration 000026 chỉ tạo và seed bí danh từ catalog hiện có.
