# Theo dõi hội thoại pháp lý và kiểm tra metadata — 13/12/2026

## Kết quả audit PostgreSQL (chỉ đọc, trước sửa)

Trong 14 văn bản đã nhập xong:

- 14/14 không có `effective_to`. Ô trống không chứng minh “còn hiệu lực vô thời hạn”.
- 10/14 mang `validity_status=unknown`, cùng thiếu `effective_from`, `status_verified_at` và scope. Có trong nhóm này: **72/2020/QH14**, **31/2024/QH15**, **28/2023/QH15**.
- 4/14 có scope `national` và `applies_to_descendants=true`; chưa có scope hành chính địa phương trong tập này. Trong 4 văn bản, **157/2026/VBHN-LQ-VPQH** có trạng thái `effective` nhưng thiếu `effective_from`. Chỉ 3 văn bản có đồng thời ngày bắt đầu đã nhập, trạng thái hiệu lực và phạm vi toàn quốc: 112/2025/QH15, 18/VBHN-BXD, 70/2026/NĐ-CP. Đây là trạng thái DB, không xác nhận mọi điều khoản hiện còn hiệu lực.
- Tại thời điểm kiểm tra chỉ 112/2025/QH15 có alias (3 alias đã biên tập).
- Không sửa hoặc đoán `effective_from`, `effective_to`, `status_verified_at` hay phạm vi áp dụng. Xem [nguồn chính thức và các ngoại lệ](rag-legal-metadata-verification.md) trước khi cập nhật từng điều khoản.

## Luồng cần giữ sau thay đổi

1. “Điều 1 nói gì?” → hỏi văn bản.
2. “72/2020/QH14” hoặc “Luật Bảo vệ môi trường” → tiếp tục câu Điều 1 đã treo, không mở chủ đề mới.
3. “Điều nào quy định trách nhiệm của doanh nghiệp?” → tìm các đoạn liên quan trong đúng 72/2020/QH14, không giữ lọc Điều 1 cũ. Chỉ dẫn đến đoạn nguồn; không kết luận nghĩa vụ áp dụng.
4. “Doanh nghiệp tôi hiện phải làm gì?” → luồng xét áp dụng vẫn kiểm tra thời điểm và phạm vi; không dùng citation ở bước 3 để vượt bộ lọc.
5. “Quy hoạch Bắc Ninh có những khu công nghiệp nào?” → dữ liệu địa bàn/OSM. “Quyết định phê duyệt quy hoạch Bắc Ninh quy định gì?” → pháp lý.
6. Số hiệu/tên/alias trùng giữa nhiều bản → tiếp tục làm rõ; không tự gán năm hoặc coi văn bản khớp mơ hồ là đúng.
7. Nút Dừng vẫn hủy ngay. Nếu Gemini tổng hợp quá hạn nhưng đã lấy được căn cứ đủ điều kiện, trả danh sách nguồn, không đưa ra kết luận.

## Ngân sách thời gian

| Bước | Giới hạn |
|---|---:|
| Toàn lượt pháp lý | 60 giây |
| DB / phân giải (mỗi bước) | 5 giây |
| Embedding | 14 giây |
| Gemini tổng hợp | 34 giây |
| Trả HTTP backend / proxy Nginx | 65 giây |
| Widget | 70 giây |

Các giới hạn tác vụ con không cộng dồn vượt deadline của lượt. Tra dữ liệu thị trường vẫn có ngân sách 25 giây ở bước xử lý câu trả lời. Không cần migration mới hay nạp lại embedding.

## Kiểm tra thủ công

Từ thư mục backend:

```powershell
go test ./internal/assistant/... ./internal/rag/... ./cmd/rag-embed
```

Sau khi backend nạp mã mới, thử các câu ở trên trên UI và xem citations/intent. Không chạy cập nhật metadata tự động. Alias cho văn bản đã nạp cần chạy backfill riêng theo ghi chú của importer.
