# Composer theo mục tiêu đầu tư

- Planner/nhánh dự phòng xác định operation; bộ tra cứu, scoring và các điều
  kiện cứng vẫn do backend kiểm soát.
- `investment_decision.go` tạo các phương án nhận định, đánh đổi và bước tiếp
  theo. So sánh khối lượng hàng chỉ dùng cùng chỉ tiêu, đơn vị, năm, nguồn
  và bộ địa giới. Chỉ gợi ý nơi khảo sát theo tiêu chí đó; không kết luận
  nơi tốt nhất. Tiêu chí bắt buộc hoặc ưu tiên cụ thể không bị thay bằng KPI.
- `advisory/composer/decision.go` dùng Gemini hiện có để chọn ba khối phù hợp
  theo mục tiêu/operation. JSON chỉ nhận ID thuộc danh sách server tạo; model
  không đặt số, điểm, nguồn, câu kết luận hoặc tự gọi tool. Một lỗi schema,
  429 hay timeout thì dùng bản dựng sẵn bằng đúng các khối dữ liệu đó.
- API giữ nguyên kiểu dữ liệu; phần tóm tắt lên trước bảng và giữ liên kết
  evidence của các khối có số liệu. Không đổi luồng tra trực tiếp, migration
  hay cách tính điểm. Chưa bổ sung catalog đất/thổ nhưỡng/nước cho nông nghiệp.

Từ `backend`: `go test ./internal/assistant/... ./internal/modules`.
Sau khi kiểm thử, cập nhật backend dev rồi kiểm tra hai câu so sánh trung
tâm phân phối (bình thường và thêm “ưu tiên giá thuê kho”).
