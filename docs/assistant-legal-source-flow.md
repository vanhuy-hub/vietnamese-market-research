# Luồng đọc nguồn và tra quy định áp dụng

- **Đọc nguồn**: câu hỏi yêu cầu đọc Điều/Khoản hoặc tổng quan một văn bản đã xác định. Truy vấn sqlc theo đúng `document_id`; chỉ dùng đoạn đã nhập xong và giữ citation. Trả trích đoạn hoặc tổng quan dạng đề mục + đoạn phạm vi, không gọi Gemini và không suy diễn hiệu lực.
- **Xét áp dụng**: yêu cầu về hiệu lực, phạm vi, điều kiện, quyền/nghĩa vụ hoặc trường hợp thực tế tiếp tục đi qua truy xuất và bộ lọc hiệu lực/phạm vi. Trích đoạn ở luồng đọc nguồn không đủ điều kiện đi vào luồng này.
- **Địa giới**: bộ địa giới đang hiển thị trên bản đồ không đại diện cho ý định áp dụng lịch sử. Khi người dùng nêu địa bàn/phạm vi pháp lý lịch sử hoặc ngày xét hiệu lực, vẫn phân giải theo mốc pháp lý.
- **Chọn văn bản**: khớp duy nhất bằng số hiệu hoặc tên chính xác được nhận diện trước khi đánh giá hiệu lực. Không dùng bản hợp nhất nghị định khớp chuỗi một phần để thay luật khớp tên chính xác. Tên mơ hồ vẫn cần chọn.

## Chạy kiểm tra

Từ thư mục backend:

```powershell
go test ./internal/assistant/... ./internal/rag/search
```

Sau khi backend nạp mã mới, thử cùng một chuỗi khi mở bản đồ 63 tỉnh và 34 tỉnh:

1. “Nội dung Luật Đất đai” → đúng **31/2024/QH15**, hiện đề mục/citation, không bắt chọn lại hoặc hỏi mốc sáp nhập.
2. “Điều 1” → đọc đúng Điều 1 cùng văn bản. Có nhãn chưa xác minh đầy đủ hiệu lực nếu metadata còn thiếu.
3. “Trích nguyên văn Điều 4 của 31/2024/QH15” → không yêu cầu chọn lại số hiệu; có citation Điều 4. Một lượt chỉ hiển thị tối đa 8 đoạn; mở văn bản gốc để đọc đủ.
4. “Điều 1 của văn bản nào đang áp dụng ở Bắc Giang trước sáp nhập?” → không dùng trích đoạn chưa xác minh để kết luận; có thể hỏi ngày hoặc văn bản cho đủ ngữ cảnh.
5. “Luật Đất đai có hiệu lực từ ngày nào?” → chọn đúng văn bản; nếu kho thiếu metadata đã xác minh, không tự suy ngày từ nội dung trích.
6. Với truy vấn tên mơ hồ hoặc nhiều bản cùng khớp số hiệu, giữ bước làm rõ thay vì tự chọn.

Không cần migration hay nạp lại vector cho thay đổi truy xuất này. Không tự backfill `effective` dựa trên ngày hiệu lực chung nếu văn bản có ngoại lệ, đính chính hay điều khoản bị thay thế. Cần đối chiếu phiên bản có hiệu lực của điều khoản trước khi dùng làm căn cứ áp dụng.

Đối chiếu chính thức của 10 văn bản còn thiếu metadata: [biên bản kiểm chứng](rag-legal-metadata-verification.md). Chưa đưa các mốc chung vào DB để mở khóa nhánh áp dụng; trước hết cần ghép đúng phiên bản theo Điều/Khoản.
