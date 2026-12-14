# Kiểm tra hiệu lực bốn văn bản RAG (14/12/2026)

Đối chiếu bản chính thức và metadata PostgreSQL. Đủ 581 vector không chứng minh mọi điều khoản đang áp dụng. Lần kiểm tra này chỉ đọc DB; không thay dữ liệu hiệu lực.

| Văn bản | Mốc đã xác minh | Metadata hiện có và cách xử lý |
| --- | --- | --- |
| 198/2025/QH15 | Điều 16: hiệu lực chung 17/05/2025. Điều 13 khoản 1 chấm dứt thu lệ phí môn bài từ 01/01/2026; đó không phải ngày hết hiệu lực toàn Nghị quyết. [Bản chính thức](https://datafiles.chinhphu.vn/cpp/files/vbpq/2025/5/198_nq.pdf#page=10) | DB có ngày 17/05/2025, trạng thái effective và một dòng phạm vi. Giữ nguyên. |
| 20/2026/NĐ-CP | Điều 16: hiệu lực chung 15/01/2026; khoản 1, 3 Điều 7 và Điều 9 từ 17/05/2025, áp dụng từ kỳ tính thuế 2025; khoản 4 Điều 7 và Điều 8 áp dụng từ kỳ tính thuế 2026. [Bản chính thức, Điều 16](https://datafiles.chinhphu.vn/cpp/files/vbpq/2026/01/20nd.signed.pdf#page=19) | DB có trạng thái partially_effective, effective_from trống, chưa có scope. Không đặt một ngày để mở lọc đồng loạt; kỳ tính thuế là điều kiện riêng, không thay bằng một ngày. |
| 142/2026/VBHN-LQ-VPQH | 23/09/2026 là ngày ban hành bản hợp nhất, không phải ngày hiệu lực chung. [Công báo](https://congbao.chinhphu.vn/van-ban/van-ban-hop-nhat-so-142-2026-vbhn-lq-vpqh-470555.htm) | DB có ngày ban hành, effective_from trống, trạng thái unknown và chưa có scope. Giữ khóa áp dụng mặc định với bản chứa cả nội dung tương lai. |
| 18/2026/QH16 | Điều 63: hiệu lực chung 01/10/2026, trừ điểm a khoản 3 Điều 5, khoản 6 Điều 5 và điểm d khoản 2 Điều 38 từ 01/07/2027. Điều 63–64 còn có bãi bỏ và chuyển tiếp riêng. [Bản chính thức, Điều 63](https://datafiles.chinhphu.vn/cpp/files/vbpq/2026/9/18-qh16.signed.pdf#page=76) | DB có trạng thái partially_effective, effective_from trống, chưa có scope. Không mở lọc toàn văn bằng mốc chung. |

## Kiểm tra bản hợp nhất Luật Đầu tư

- [Luật 143/2025/QH15, Điều 51](https://congbaocdn.chinhphu.vn/180507251028987904/2026/4/10/469205-1775705426_v1_1775787500_signed.pdf#page=31): hiệu lực chung 01/03/2026, riêng khoản 3 Điều 50 từ 01/01/2026; Điều 7 và Phụ lục IV gốc từ 01/07/2026.
- [Luật 24/2026/QH16, Điều 2](https://congbaocdn.chinhphu.vn/180507251028987904/2026/9/22/470458-1789728207_v1_1790039272_signed.pdf#page=1): hiệu lực chung 01/03/2027 (gồm Phụ lục IV thay thế). Khoản 1 Điều 1 và khoản 1 Điều 3 hiệu lực 01/01/2027; mốc này bao gồm bổ sung điểm m khoản 1 và khoản 2a Điều 6.
- Ca hồi quy ngày 14/12/2026: đọc được bản hợp nhất theo nguồn, nhưng không viện phần sửa Điều 6 hay Phụ lục IV mới làm quy định đang áp dụng tại mốc đó.

Bước tích hợp sau: lưu phiên bản theo điều/khoản/điểm hoặc phụ lục, với văn bản nguồn, mốc bắt đầu/kết thúc, phạm vi và kỳ áp dụng nếu có. Đoạn không có metadata phù hợp chỉ dùng để đọc nguồn, không được biến thành kết luận hiện hành. Kiểm thử hai phía của từng ngày chuyển tiếp trước khi nới bộ lọc hiện tại.
