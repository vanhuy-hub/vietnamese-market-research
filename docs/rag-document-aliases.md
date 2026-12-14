# Biệt danh tìm văn bản RAG

Khi `rag-embed` hoàn tất kiểm tra toàn bộ chunks và vectors, nó thêm biệt danh tên cùng giao dịch chuyển tài liệu sang `ready`. Tên có dấu và không dấu, dấu gạch/dấu câu, và khoảng trắng được chuẩn hóa khi dò tên. So khớp số hiệu không đánh đồng dấu gạch chéo với tên văn bản.

- Chỉ tạo biến thể có đủ định danh: tên pháp lý đầy đủ, tên và số hiệu, hoặc năm trong số hiệu của luật (ví dụ “Luật Đất đai 2024”). Không thêm tên chủ đề trần như “đất đai”, số rút gọn như “Luật 31”, hoặc tên luật gốc làm bí danh của luật sửa đổi. Văn bản hợp nhất giữ tên loại hoặc dấu VBHN; không tự suy một năm khi số hiệu không chứa năm.
- Nếu nhiều tài liệu có cùng biệt danh, giữ từng liên kết. Không có ràng buộc duy nhất trên tên toàn kho và không dùng hiệu lực để chọn danh tính tài liệu. Tên quá chung hoặc không khớp chính xác vẫn chỉ là gợi ý. Biệt danh có sẵn do người quản trị đặt không bị ghi đè hoặc xóa.
- Với cùng dữ liệu, lần sau chỉ thêm phần còn thiếu. Không thay đổi hiệu lực, phạm vi địa lý, chunks hoặc vectors và không gọi Gemini khi backfill.

Từ thư mục `backend`, với `DATABASE_URL` đúng và migration tạo bảng alias (000025) đã áp dụng:

```powershell
go run ./cmd/rag-embed -backfill-aliases
```

Lệnh trên chỉ quét các văn bản `ready`; không cần file chunks hoặc API key. Đọc số lượng `name aliases inserted`; lần thứ hai nếu kho không đổi phải thêm 0. Khi thay đúng tên/số hiệu của một ID đã có, kiểm tra riêng những alias cũ trước khi xóa để không làm mất alias do người quản trị thêm. Thử truy vấn “Luật Tài nguyên nước” và “Luật Tài nguyên nước năm 2023”; nếu cố ý thêm cùng một tên cho hai tài liệu, chatbot phải yêu cầu chọn văn bản trước khi trích.