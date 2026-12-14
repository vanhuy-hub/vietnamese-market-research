# Planner V2 và Tool Registry nội bộ

## Lát cắt tích hợp

- Global Planner đề xuất operation và data needs. Server kiểm tra tên, phạm vi,
  giới hạn và danh sách capability. Kế hoạch V1 vẫn được chấp nhận trong các
  adapter/test cũ; kế hoạch V2 có đối chiếu các địa danh được đề xuất.
- Chỉ thử lại lỗi timeout hoặc phản hồi không hợp lệ, tối đa hai lần, không
  thử lại 429, bị chặn hoặc hủy. Khi mục đích rõ, Go khôi phục luồng đúng
  thay vì hỏi lại một chỉ tiêu. Không dùng fallback đó cho yêu cầu pháp lý
  về trường hợp đang áp dụng hoặc ngày hiệu lực.
- Tool Registry và executor chạy công việc do Go lập: tối đa 2 resolver,
  8 data call, 4 song song. Không nhận tên tool, URL, SQL hay ID từ LLM.
  Mỗi tool có timeout riêng. Tool thiếu không làm mất dữ liệu tool khác.
- So sánh logistics có bảng riêng theo năm chung của nhóm chỉ tiêu: khối
  lượng hàng, bình quân đầu người, chỉ số hoạt động. Nhóm này không thay
  đổi trọng số sàng lọc. OSM ở mục khác, không chứng minh khả năng tiếp cận
  một lô đất. Hồ sơ logistics không chấm điểm.
- Ưu đãi dùng luồng kiểm tra nguồn, hiệu lực và phạm vi hiện có. Tra nội
  dung trách nhiệm nhà đầu tư dùng đúng văn bản nguồn, kể cả có lỗi gõ
  phổ biến; không biến trích dẫn thành kết luận áp dụng.
- Các luồng pháp lý, chỉ tiêu, địa giới và handler hiện có giữ hợp đồng HTTP.
  Không cần schema DB mới, migration, hay re-embed.

## Chưa chuyển sang kiến trúc mới

Registry/executor mới phục vụ nhóm logistics và ưu đãi; các tool còn lại vẫn được gọi
qua Toolset cũ. Chưa expose Registry ra MCP, chưa có Domain Planner riêng
cho mọi domain, chưa có EvidenceBundle chung trên toàn hệ thống. Đất, điện/
nước, quy hoạch và môi trường ở cấp dự án không được suy ra từ OSM hoặc
chỉ tiêu thống kê. Các operation rủi ro/kịch bản hiện chỉ trả sàng lọc và
khoảng trống dữ liệu, chưa phải mô phỏng. Giữ gateway cấu hình Planner-first
hiện có để triển khai theo từng bước.

## Kiểm tra

Từ thư mục backend: `go test ./internal/assistant/... ./internal/modules`.
Khi chủ động cập nhật dịch vụ, thử một lượt không mang state cũ với “Nên đầu
tư kho logistics tại Bắc Ninh hay Hải Phòng?” và kiểm tra hai địa bàn trong
kết quả; thử tiếp hồ sơ logistics Hải Phòng (không chấm điểm), một địa bàn
với câu chính sách đầu tư, và câu trách nhiệm nhà đầu tư có lỗi gõ.
