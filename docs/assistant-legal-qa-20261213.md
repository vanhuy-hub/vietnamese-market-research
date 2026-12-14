# Rà soát chatbot pháp lý sau khi nạp vector — 13/12/2026

Kiểm thử 15 lượt qua API chatbot cục bộ, giữ conversation_state giữa các lượt của cùng một chuỗi. Đối chứng DB trong giao dịch chỉ đọc. Không thay code, không đổi metadata và không nạp lại vector. Đây là QA phần mềm, không phải xác nhận nội dung/hiệu lực văn bản ngoài thực tế.

| ID | Địa giới gửi từ UI | Câu hỏi/lượt | Kết quả |
|---|---|---|---|
| A1 | 63 tỉnh | nội dung luật đất đai | Chọn giữa 31/2024/QH15 và 90/2025/VBHN-BNNMT, không tóm tắt |
| A2 | 63 tỉnh | 1 | Nhớ đúng 31/2024/QH15, hỏi số điều |
| A3 | 63 tỉnh | điều 1 | Hỏi ngày trước sáp nhập; chặn trước truy xuất |
| A4 | 34 tỉnh | Điều 1 Luật Đất đai nói gì? | Vẫn hỏi chọn giữa luật và bản hợp nhất nghị định |
| A5 | 34 tỉnh | Điều 4 của 31/2024/QH15 nói gì? | Bắt chọn lại dù đã nhập đúng số hiệu; chỉ có một ứng viên |
| A6 | 34 tỉnh | Luật Đất đai 31/2024/QH15 có hiệu lực từ ngày nào? | Bắt chọn lại một ứng viên rồi mới có thể xét căn cứ |
| A7 | 34 tỉnh | Khi nào được điều chỉnh cục bộ quy hoạch tỉnh? | Keyword-only: chưa đủ căn cứ, 0 trích dẫn |
| A8 | 34 tỉnh | Tổ chức kinh tế có được nhận chuyển nhượng quyền sử dụng đất không? | Auto router hỏi loại tra cứu; chưa vào nhánh pháp lý dù gửi keyword_only=false |
| A9 | 34 tỉnh | Trích nguyên văn Điều 1 của 72/2020/QH14 | Bắt chọn lại dù đã chọn chính xác số hiệu |
| B1 | 34 tỉnh | nội dung luật đất đai | Vẫn bắt chọn văn bản |
| B2 | 34 tỉnh | 1 | Nhớ đúng số hiệu, hỏi số điều |
| B3 | 34 tỉnh | điều 1 | Không còn hỏi mốc sáp nhập, nhưng báo chưa đủ căn cứ |
| C1 | 34 tỉnh | Trích nguyên văn Điều 5 của 112/2025/QH15 | Trả 4 đoạn có dẫn chứng đúng văn bản/điều |
| C2 | 34 tỉnh | Khi nào được điều chỉnh cục bộ quy hoạch tỉnh? | Mặc định hybrid (keyword_only=false): chưa đủ căn cứ, 0 trích dẫn |
| C3 | 34 tỉnh | Luật Quy hoạch 112/2025/QH15 có hiệu lực khi nào? | Trả 1 dẫn chứng metadata trong kho |

## Nguyên nhân và việc nên sửa theo thứ tự

1. **Không dùng bộ địa giới đang xem làm yêu cầu lịch sử cho câu hỏi toàn quốc.** Widget chuyển scope từ URL sang chatbot, còn guard trong `scopeDatedLegalRequest` chặn mọi câu mang mã 63 tỉnh khi thiếu ngày. Cần phân biệt scope giao diện với ý định pháp lý địa phương/thời điểm mà người hỏi nói rõ. Địa danh hoặc câu hỏi lịch sử rõ ràng vẫn phải kiểm tra đúng ngày và phạm vi.
2. **Tách nhận diện văn bản khỏi đánh giá hiệu lực.** `pickCurrentDocument` hiện yêu cầu `EffectiveOnDate` ngay cả với đúng số hiệu/tên luật. Số hiệu/tựa khớp duy nhất nên được nhận diện trước; câu trả lời về áp dụng vẫn phải qua gate. “Nội dung luật” nên vào nhánh tổng quan từ mục lục/đề mục có dẫn chứng, không chỉ hỏi “Điều nào?”.
3. **Bổ sung metadata đã đối chiếu nguồn chính thức.** 10/11 văn bản trong đợt import có dữ liệu vector nhưng DB đang ghi `validity_status=unknown`, thiếu `effective_from` và chưa có scope. Riêng 31/2024/QH15 có đủ 872/872 vector; Điều 1 và Điều 4 mỗi điều có chunk + vector cùng hash. 72/2020/QH14 có 549/549; Điều 1 cũng có vector. 157/2026/VBHN-LQ-VPQH có phạm vi national nhưng thiếu ngày hiệu lực cấp văn bản; không tự gán ngày hợp nhất cho mọi điều khoản. Có thể hỗ trợ chế độ “đọc nguyên văn từ nguồn” với nhãn chưa xác minh hiệu lực, tách khỏi chế độ “quy định đang áp dụng”. Không gỡ các ràng buộc một cách đại trà.
4. **Mở auto routing theo câu hỏi nghiệp vụ.** Thử nhận diện cụm có ý nghĩa pháp lý như “nhận chuyển nhượng quyền sử dụng đất”, “có được… không” khi có chủ thể/lĩnh vực rõ; không mặc định coi mọi câu có “đất” là pháp lý.
5. **Đo retrieval theo từng bước.** Câu hỏi điều chỉnh cục bộ không có trích dẫn cả hai chế độ. Tổ hợp từ khóa chính xác sẵn trong AssistantService không khớp trong 3 văn bản quy hoạch đối chiếu. Cần log số ứng viên keyword/vector, số bị loại theo ngày/phạm vi, và số evidence gửi sang composer trước khi chỉnh trọng số hay kết luận vector/Gemini có lỗi.
