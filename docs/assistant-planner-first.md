# Planner-first cho trợ lý thị trường

- `AnswerTurn` cho Planner tổng quát đọc các câu gõ tự do trước router cũ. Yêu cầu đã ghim văn bản, reset và trả lời lựa chọn xác định được xử lý trực tiếp.
- `planner/turn.go` giới hạn bộ thao tác, tham số và kích thước JSON. Phản hồi model không chứa SQL, DB ID, trọng số hoặc kết luận. Model quá hạn tối đa 7 giây; không tự retry. Log chỉ có mã lỗi.
- `turn_planner.go` xác minh ứng viên bằng danh mục GIS; địa phương tự sinh không được đưa vào truy vấn. Khâu pháp lý vẫn qua bộ lọc địa bàn và ngày hiệu lực. Lookup ưu đãi hiển thị trích đoạn có nguồn, không kết luận quyền hưởng.
- `investment_project.go` giữ danh sách tỉnh, ngành, ưu tiên, năm, quy mô dự án trong state. Câu thêm/bớt tỉnh chỉ sửa danh sách; Go xác minh lại state ở mỗi lượt. Dữ liệu khách đi qua state hiện có, không thêm bảng hay migration.
- `investment_screen.go` có danh sách khảo sát logistics toàn quốc theo sản lượng hàng vận chuyển nếu người dùng yêu cầu rõ phạm vi toàn quốc. Đây là một chỉ tiêu tham khảo, không chấm độ phù hợp của từng dự án. Chưa phủ sàng lọc theo vùng hoặc theo lô đất.
- Không dùng điểm logistics cho ngành khác. Ưu tiên bổ sung có thể đưa thêm chỉ tiêu đã có (lao động qua đào tạo), nhưng không tự thay trọng số hoặc đánh dấu đạt các điều kiện bắt buộc. Không suy từ số đối tượng OSM ra kết nối đường vào dự án.

## Bật và kiểm tra

Planner-first mặc định bật khi có khóa và model sinh văn bản. Dùng `ASSISTANT_PLANNER_MODEL` để chỉ định model nếu không dùng model trả lời hiện có. Đặt `ASSISTANT_PLANNER_FIRST_ENABLED=false` để quay về router cũ; cờ `ASSISTANT_PLANNER_ENABLED=true` có thể giữ riêng Planner pháp lý cũ. Không cần thay khóa hoặc nạp lại embedding cho tính năng này.

Chạy `go test ./internal/assistant/... ./internal/modules` từ thư mục `backend`. Khi dịch vụ chạy mã mới, kiểm tra lại các câu 1–3, 5, 23, 51–60, 61 và 70; luồng nhiều lượt phải gửi lại `conversation_state` ở mỗi bước (widget khách thực hiện tương tự). Đánh giá riêng intent, ứng viên/nguồn và kết quả thực tế; HTTP 200 không đồng nghĩa trả lời đúng.
