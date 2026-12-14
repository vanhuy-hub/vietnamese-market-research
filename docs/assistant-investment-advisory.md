# Sàng lọc đầu tư trong chatbot: MVP

Dùng API chat hiện tại. Tự nhận ra câu về chọn/so sánh địa bàn, hoặc truyền intent investment_advisory; không đổi Planner pháp lý.

- “Muốn đầu tư kho logistics tại Bắc Ninh có ổn không?”
- “So sánh đầu tư logistics giữa Bắc Ninh và Hải Phòng.”
- “Muốn đầu tư ngành điện tử ở Hà Nội có ổn không?”
- “Còn Hải Phòng?” sau lượt logistics: giữ nhóm ngành, xác minh lại địa bàn theo danh mục.

## Phạm vi

Cấp tỉnh/thành, bộ địa giới 34 đơn vị, một năm dữ liệu và tối đa bốn địa bàn. Ngành logistics có bộ trọng số phiên bản v1. Ngành khác trả dữ liệu nền, không dùng điểm logistics. Câu hỏi lịch sử hoặc tọa độ/lô đất không được suy diễn sang địa giới hiện tại.

- Năm số liệu: dùng năm người dùng chỉ định; nếu không thì lấy năm có độ phủ cao nhất về các chỉ tiêu chung giữa các địa bàn (ưu tiên năm gần hơn khi bằng nhau). Không lấy giá trị từ năm khác để lấp chỗ trống.
- Dữ liệu định lượng: bảng xếp hạng hiện có, cùng địa giới/năm/đơn vị và chỉ dùng dòng không có phân tổ. Không dùng riêng hai tỉnh làm nhóm chuẩn. Dòng dẫn xuất thiếu địa bàn nguồn không được đưa vào điểm. Mỗi giá trị có nguồn và năm.
- OSM là bằng chứng mô tả đường chính/cảng/khu công nghiệp được ghi nhận, không phải thời gian đi, khoảng cách từ lô đất, công suất hoặc danh sách chính thức. Không thấy trên OSM không suy ra bằng 0; các kênh chưa có nhóm so sánh không tính vào điểm.
- Văn bản pháp lý đúng phạm vi/ngày nếu truy được chỉ là gợi ý để thẩm định; không tự tạo trạng thái Đạt/Không đạt từ một đoạn RAG. Đất, quy hoạch, môi trường và hạ tầng đến lô đất giữ trạng thái chưa xác minh.
- Điểm 0–100 lấy bình quân có trọng số của dữ liệu dùng được, kèm độ phủ. Dưới 60% không xuất điểm; nếu còn điều kiện cứng chưa xác minh thì chỉ có điểm tạm, không xếp hạng cuối. Không tính thiếu dữ liệu là 0. Điểm không phải xác suất đầu tư thành công.

## LLM tùy chọn

Mặc định kết quả xác định không cần Gemini. Chỉ bật ASSISTANT_ADVISORY_LLM_ENABLED=true khi muốn thử Planner/Composer riêng, và có thể đặt ASSISTANT_ADVISORY_MODEL. Planner chỉ đề xuất chế độ/tiêu chí đã cho phép, không sinh ID địa bàn, SQL, trọng số hay ngày. Composer chỉ sắp xếp ID nhận xét đã có nguồn; không thêm số liệu hoặc quyết định.

Không cần migration cho MVP. Trạng thái chỉ giữ gọn ngành, tên địa phương, năm và bộ địa giới; chưa lưu advisory runs, chưa hỗ trợ sàng lọc toàn quốc, bảng giá đất, ưu đãi có cấu trúc hoặc thay trọng số theo kịch bản. Trước khi bảng điểm dùng cho quyết định, cần dữ liệu và điều kiện cấp dự án.

Kiểm thử từ backend: go test ./internal/assistant/... ./internal/app. Build giao diện từ thư mục gốc: npm --prefix frontend run build.
