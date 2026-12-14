# LLM Planner cho chatbot pháp lý (MVP)

Bật thử riêng backend. Chạy Docker thì sửa **`.env` ở gốc repo**; chạy Go trực tiếp thì sửa **`backend/.env`**:

```dotenv
ASSISTANT_PLANNER_ENABLED=true
# Không điền thì dùng ASSISTANT_ANSWER_MODEL hiện có.
ASSISTANT_PLANNER_MODEL=
```

Planner dùng `GOOGLE_API_KEY` đã cấu hình. Chọn model sinh nội dung có hỗ trợ structured output; không dùng model embedding. Sau khi đổi env của Docker, tạo lại riêng dịch vụ backend (không đụng DB):

```powershell
docker compose up -d --no-deps --force-recreate backend
```

Mặc định tắt để dễ so sánh và rollback; đặt lại `ASSISTANT_PLANNER_ENABLED=false` để dùng luồng cũ. Không cần migration/sqlc generate/nạp lại vector.

## Luồng và quyền hạn

1. **Request guard** xử lý reset, lựa chọn văn bản đang chờ, intent API chỉ định và fast path Điều/Khoản/số hiệu. Tra cứu rõ ràng không tốn một lượt Planner.
2. **Context** gửi câu hỏi, tên/số hiệu Điều/Khoản đã chọn, ngày pháp lý rõ ràng và tối đa hai câu gần nhất, đã giới hạn độ dài. Không gửi DB ID, nội dung trả lời cũ, evidence hoặc snapshot của bản đồ.
3. **Gemini Planner** trả JSON schema version 1 với một đề xuất thao tác pháp lý. Không đăng ký Gemini function-calling. Nếu kết quả bị cắt hoặc JSON hỏng, thử lại một lần với lịch sử rút gọn. Không retry mù khi 429. Hết hạn hoặc schema sai: có thể đọc đúng một văn bản được chỉ rõ nếu đây chỉ là câu hỏi nội dung; nếu còn mơ hồ hoặc hỏi áp dụng thì làm rõ, không đoán căn cứ. So sánh có hai đối tượng xác định vẫn phải qua tra danh mục và bộ lọc hiệu lực.
4. **Validator / compiler** chỉ chấp nhận operation và tool hợp lệ, tối đa một đề xuất; không có SQL hoặc ID do model cấp. Tham chiếu `current_document` được backend lấy từ state rồi đối chiếu lại bằng danh mục. Số hiệu do người dùng nói rõ ưu tiên hơn suy luận. Model không tự chọn ngày hiệu lực, không được chuyển câu hỏi xét áp dụng sang nhánh đọc nguồn.
5. **Thực thi** dùng Toolset/RAG Go đang có. “Tìm trong văn bản” chạy hybrid trong đúng văn bản đã chọn và trả dẫn chứng theo nguồn, không kết luận hiện hành. “Xét áp dụng” vẫn lọc ngày, phạm vi và trích dẫn. So sánh pháp lý vẫn yêu cầu hai số hiệu nếu chưa xác định được. Backend giữ chính sách trả lời, không thực thi tùy ý theo trường `answer_policy`. Câu gốc được giữ nguyên; câu đã chuẩn hóa dùng cho keyword và embedding, còn câu gốc bổ sung một lượt tìm từ khóa; hợp nhất theo hạng và loại trùng mà không gọi embedding lần hai.

Tài liệu giao thức: [Gemini GenerateContent](https://ai.google.dev/api/generate-content). Đây là MVP **pháp lý**; chưa chuyển market/OSM sang LLM, chưa có DAG nhiều bước hoặc khuyến nghị/scoring đầu tư.

## Kiểm tra sau khi bật

- Gửi “Điều 1 Luật Bảo vệ môi trường” và chọn đúng văn bản nếu được hỏi.
- Gửi “trách nghiệm doanh nghiệp trong luật bảo vệ môi trường”, cả khi đang chờ chọn địa bàn: nhận ra chủ đề mới và tra trong đúng văn bản.
- Hỏi “Điều nào quy định trách nhiệm của doanh nghiệp?”: giữ đúng 72/2020/QH14, bỏ bộ lọc Điều 1 cũ.
- Hỏi “Tôi có phải lập ĐTM không?”: giữ nhánh áp dụng và không trả lời từ văn bản chưa xác minh hiệu lực.
- Thử lỗi Planner bằng fake provider: JSON cắt/sai version, tool ngoài danh sách, ngày tự tạo hoặc 429 đều không được phát sinh tool call ngoài luồng. UI trả các lựa chọn làm rõ.
- Từ `backend`: `go test ./internal/assistant/... ./internal/rag/search`.
