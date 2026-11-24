# Hướng dẫn làm việc trong repository

## 1. Chế độ mặc định: chỉ cung cấp code

- Mặc định **không tự tạo, sửa, xóa hoặc ghi đè file trong project**.
- Hãy đưa code trong câu trả lời để người dùng tự copy và thêm vào project.
- Chỉ chỉnh sửa trực tiếp workspace khi người dùng nói rõ các ý như:
  - "hãy sửa trực tiếp";
  - "tạo file giúp tôi";
  - "implement vào project";
  - "chạy và kiểm tra giúp tôi".
- Nếu yêu cầu chưa nói rõ có được sửa file hay không, ưu tiên đưa code và hướng dẫn
  vị trí cần đặt code thay vì tự thay đổi repository.
- Không hoàn tác những thay đổi đang có của người dùng.

## 2. Yêu cầu đối với code được cung cấp

Mỗi file code được đề xuất phải có phần mô tả ngay **bên trong file**, ưu tiên dùng
module docstring ở đầu file. Phần mô tả phải nêu được:

1. Mục đích và trách nhiệm của file.
2. Input nhận vào và output trả ra.
3. Luồng xử lý tổng quát.
4. Logic lõi hoặc thuật toán quan trọng.
5. Thư viện chuẩn và thư viện bên thứ ba được sử dụng.
6. Các giới hạn, lỗi có thể gặp và điểm cần chú ý.

Mẫu module docstring:

```python
"""
Mục đích:
    Mô tả trách nhiệm của file.

Luồng xử lý:
    1. Nhận input.
    2. Kiểm tra và chuẩn hóa.
    3. Thực hiện logic lõi.
    4. Trả hoặc lưu output.

Logic lõi:
    Giải thích thuật toán hoặc quy tắc quan trọng nhất.

Thư viện:
    - pathlib: xử lý đường dẫn.
    - requests: gọi HTTP API (thư viện bên thứ ba, cần cài đặt).

Input/Output:
    Input: ...
    Output: ...

Lưu ý:
    Các giới hạn, trường hợp lỗi hoặc yêu cầu cấu hình.
"""
```

Không cần comment lại những dòng code hiển nhiên. Hãy tập trung comment tại các
đoạn khó hiểu, quy tắc nghiệp vụ, mapping dữ liệu, thuật toán chia batch, retry,
transaction, xử lý lỗi và các quyết định kiến trúc.

## 3. Cách trình bày câu trả lời chứa code

Khi đưa code, câu trả lời phải có thứ tự:

1. Tên và đường dẫn file cần tạo hoặc sửa.
2. Danh sách dependency cần cài, phân biệt standard library và third-party.
3. Code hoàn chỉnh có thể copy-paste; nếu file quá dài thì cung cấp patch rõ ràng
   và đủ context để xác định vị trí.
4. Giải thích logic lõi bằng ngôn ngữ đơn giản.
5. Giải thích luồng dữ liệu/input/output.
6. Lệnh cài đặt, chạy và kiểm thử.
7. Kết quả mong đợi và các lỗi thường gặp.

Nếu code thay thế một file nhỏ, ưu tiên đưa toàn bộ file để tránh người dùng ghép
sai. Nếu chỉ sửa một phần file lớn, phải ghi rõ đoạn cũ, đoạn mới hoặc vị trí chèn.

## 4. Thư viện và dependency

- Nêu rõ thư viện nào thuộc Python standard library và không cần cài.
- Với thư viện bên thứ ba, luôn cung cấp lệnh cài đặt chính xác, ví dụ:

```powershell
python -m pip install requests
```

- Giải thích ngắn gọn vì sao cần từng dependency.
- Không thêm dependency nếu standard library đã đáp ứng tốt yêu cầu.
- Không đặt API key, password hoặc secret trực tiếp trong code; dùng biến môi
  trường và cung cấp tên biến cần cấu hình.

## 5. Kiểm thử và xác minh

- Mặc định cung cấp test hoặc ví dụ chạy nhưng không tự chạy lệnh nếu người dùng
  chưa yêu cầu thực thi.
- Với logic lõi, cần có test cho ít nhất:
  - trường hợp thành công;
  - input rỗng hoặc không hợp lệ;
  - giới hạn/boundary;
  - lỗi từ API hoặc nguồn dữ liệu nếu có.
- Nếu người dùng yêu cầu sửa trực tiếp, hãy chạy test phù hợp và báo rõ test nào
  đã qua, test nào chưa chạy được và nguyên nhân.

## 6. Quy ước riêng của crawler PXWeb

- Phân biệt rõ ba lớp dữ liệu:
  - raw/bronze: response nguyên bản và manifest;
  - silver: observation đã giải mã và chuẩn hóa;
  - gold: dữ liệu tổng hợp phục vụ bản đồ, dashboard và chatbot.
- Không mô tả metadata catalog là dữ liệu observation.
- Không đưa số liệu định lượng vào vector database; ưu tiên PostgreSQL/PostGIS.
- Vector database chỉ dùng cho mô tả, ghi chú, báo cáo và nội dung văn bản.
- Mọi crawler phải có rate limit, timeout, retry hợp lý, manifest và khả năng tiếp
  tục sau lỗi.
- Khi giải mã JSON-stat, phải giữ cả mã category và nhãn hiển thị, đồng thời xác
  minh số observation bằng tích kích thước các dimension.
- Không crawl toàn bộ nguồn ở tốc độ cao; ưu tiên chạy một bảng, một database rồi
  mới mở rộng phạm vi.

## 7. Ngôn ngữ

- Giải thích, comment và tài liệu mặc định bằng tiếng Việt.
- Tên class, function, variable và schema field nên dùng tiếng Anh rõ nghĩa để code
  dễ bảo trì.
- Giữ nguyên tên dimension/indicator tiếng Việt lấy từ nguồn dữ liệu.
