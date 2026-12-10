# Quy ước làm việc trong repository

## Triển khai code

Khi người dùng yêu cầu triển khai, sửa hoặc bổ sung tính năng trong repository:

- Chỉ tạo hoặc chỉnh sửa source code và các file cấu hình, migration, tài liệu cần thiết cho tính năng.
- Không tự chạy test, build, lint, formatter, type-check, migration, seed, importer, crawler, pipeline, Docker hoặc khởi động dịch vụ sau khi sửa code, trừ khi người dùng yêu cầu rõ trong lượt hiện tại.
- Không tự chạy lệnh kiểm tra trạng thái database, API hoặc giao diện sau khi triển khai.
- Cuối lượt, cung cấp ngắn gọn các lệnh PowerShell/CMD theo đúng thứ tự để người dùng tự chạy và xác minh.
- Ưu tiên câu trả lời ngắn, chỉ nêu file chính đã sửa, phần đã triển khai, lệnh cần chạy và lưu ý quan trọng nhằm tiết kiệm token.
- Nếu chưa chạy kiểm tra, phải ghi rõ là code chưa được build/test/runtime verify; không được tuyên bố PASS.

Quy ước này áp dụng cho toàn repository và được ưu tiên cho cách thực thi công việc. Các hướng dẫn kỹ thuật, an toàn dữ liệu và kiến trúc trong `backend/AGENTS.md` và `crawl/AGENTS.md` vẫn được giữ nguyên.
