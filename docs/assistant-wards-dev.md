# Kiểm tra chatbot xã/phường và các công cụ mở rộng

Không có migration mới; dùng schema hiện có (đã cần 000026 cho bí danh chỉ tiêu).
Từ thư mục gốc:

```powershell
cd backend
go test ./internal/assistant/... ./internal/services ./internal/repositories ./internal/app
cd ../frontend
npm run build
```

Sau khi backend/frontend tải lại code:

- `Các sân bay tại Hà Nội` → `Có những sân bay nào?` → `Bắc Ninh`.
  Luồng liệt kê dùng membership OSM, không cần bbox/zoom; hiện tối đa 12 và báo tổng nếu còn.
  Hỏi `Chi tiết số 2` rồi `ở xã nào?` để tra nguồn và địa giới giao với đối tượng.
- `Các bệnh viện tại phường Võ Cường, tỉnh Bắc Ninh`; `Mã xã Phù Lãng`.
  Nếu trùng tên, chọn trong các ứng viên có tỉnh/thành phố cha.
- `Các phường thuộc tỉnh Bắc Ninh` chỉ liệt kê phường trong bộ địa giới đang chọn.
- `Dân số Hà Nội` → `năm 2020` → `từ 2020 đến 2024` → `so với TP.HCM`.
  Kiểm tra danh mục vùng, năm chung và đơn vị/phân tổ.
- `Top 5 tỉnh có dân số cao nhất năm 2024` → `còn thấp nhất?` → `Bắc Ninh đứng thứ mấy?`.
- `Xã/phường có diện tích lớn nhất tỉnh Bắc Ninh`; `Lọc tỉnh có dân số trên 1 triệu người năm 2024`.
  Xếp hạng và lọc có cùng bộ địa giới, cùng cấp. Cấp xã cần chọn tỉnh cha; không dùng số tỉnh thay số xã.
- `Điều kiện đất đai tỉnh Bắc Ninh` → `còn sông hồ thì sao?` → `chuyển sang phường Võ Cường`.
  Câu pháp lý về chuyển mục đích sử dụng đất phải vào kho luật, không dùng chỉ tiêu đất đai.
- `Điểm nổi bật Bắc Ninh`; `Dân số có dữ liệu năm nào?`.
  Benchmark điểm nổi bật hiện ở cấp tỉnh. Độ phủ đếm địa bàn có bản ghi chứ không phải số đơn vị hành chính chính thức.

## Kiểm tra bổ sung

- Mở trang phường Quế Võ trong bộ địa giới sau sáp nhập. Kiểm tra riêng hai bản đồ Tự nhiên và Hạ tầng, bật/tắt lớp, ranh giới phường và nhãn nguồn OSM. Nếu lớp rỗng, kiểm tra dữ liệu membership trước khi chạy lại importer; không coi lớp rỗng là không có đối tượng ngoài thực tế.
- Chat lần lượt: `Các khu công nghiệp phường Quế Võ` → `Diện tích của phường Quế Võ, Bắc Ninh` → `Diện tích` → `Điều kiện cơ sở hạ tầng`. Ba câu sau giữ địa bàn, không lấy lại danh sách KCN. Khi thiếu thống kê, diện tích ranh giới chỉ là số tham khảo và không đại diện cho một năm cụ thể.
- Từ chat mới: `Diện tích` → `Quế Võ, Bắc Ninh`. Nếu chỉ có một ứng viên exact thì dùng phường đó; tên trùng phải hiện lựa chọn.
- `Xếp hạng diện tích tỉnh Bắc Ninh` phải trả hạng của Bắc Ninh trong tập tỉnh có dữ liệu; `Top 5 tỉnh diện tích lớn nhất` vẫn trả danh sách toàn quốc cùng bộ địa giới.
- `Dân số phường Võ Cường có dữ liệu năm nào?` trả năm của đúng phường; `Bao nhiêu xã/phường ở Bắc Ninh có dữ liệu dân số?` trả độ phủ toàn tỉnh.
- `Phường Võ Cường có những chỉ tiêu nào?`, `Phường Quế Võ tiếp giáp những xã/phường nào?` và `Tổng quan phường Quế Võ, Bắc Ninh` kiểm tra lần lượt danh mục, tiếp giáp và hồ sơ tổng hợp. Tiếp giáp tính theo đường ranh chung cùng bộ địa giới, không tính điểm chạm.

## Kiểm tra định dạng câu trả lời

- Hỏi lại `Tổng quan thành phố Hà Nội`. Phản hồi mới nên tách nhóm, in đậm giá trị và mở đúng nguồn khi bấm số trích dẫn.
- Ví dụ định dạng theo số trong câu hỏi: `2.636,29 người/km²`, `2.506,26 mm`, `2.161,17 triệu USD`, `8.857.526 người`, `196.836 doanh nghiệp`. Giá trị thực phụ thuộc dữ liệu, năm và bộ địa giới được chọn; chỉ hiển thị làm tròn, không sửa số gốc.

OSM không phải danh mục chính thức; thiếu bản ghi không có nghĩa là 0.
Hồ sơ trả dữ liệu thực có, không bổ sung dữ liệu thống kê/OSM mới.


## Kiểm thử hồi quy sau khi triển khai truy xuất địa phương

Đối chiếu với baseline trong `assistant-locality-qa-20261213.md`. Dùng bộ địa giới `vn_admin_2025_34` trừ ca ghi rõ.

1. “Hà Nội có bao nhiêu xã, phường?” → 75 xã, 51 phường trong snapshot đã kiểm tra. “Có bao nhiêu xã ở Hà Nội?” chỉ lấy xã. “Phường Quế Võ có bao nhiêu khu công nghiệp?” vẫn dùng OSM.
2. “Tổng quan phường Quế Võ, Bắc Ninh” → “Mã bưu chính là gì?” → giữ địa bàn, mã bưu chính 16827 trong hồ sơ. Hỏi tọa độ → điểm đại diện trong polygon, không coi là trụ sở.
3. “Bắc Ninh trước và sau sáp nhập gồm những đơn vị nào?” → đối chiếu source/target có mã và bộ địa giới. “So với các phường giáp ranh, diện tích phường Quế Võ đứng thứ mấy?” → hạng trong tập giáp ranh, không dùng thứ hạng tỉnh.
4. Đối chiếu danh sách và số lượng trường đại học ở Hà Nội, và ga đường sắt; lọc đúng subtype, coi kết quả là dữ liệu OSM, không phải số liệu điều tra.
5. Dùng một mốc xác định, thử “Trong bán kính 5 km từ trung tâm phường Quế Võ, Bắc Ninh có những trường học nào?” rồi “Còn 2 km?”. Sau lọc (trước giới hạn hiển thị), đối tượng 2 km phải là tập con; điểm trong bán kính nhưng ngoài phường phải được xét, điểm trong phường nhưng ngoài bán kính phải bị loại. Cùng tọa độ nhắc lại và chỉ rõ đường thẳng, không phải đường bộ.
6. “5 hồ lớn nhất ở Hà Nội” → chỉ hồ/hồ chứa, không lấy sông hoặc thứ hạng diện tích tỉnh. “Núi nào cao nhất ở Hà Nội?” → giới hạn trong dữ liệu OSM có độ cao. “Ga Hà Nội ở đâu?” → chi tiết POI/điểm đại diện. “Từ phường Quế Võ đến Nội Bài đi đường bộ bao xa?” → không giả lập tuyến đường nếu chưa có nguồn.
7. Câu dân số nữ, số liệu mưa tháng, dữ liệu phụ thuộc năm và bộ địa giới phải xác nhận đúng phân tổ hoặc báo thiếu; không trả dân số tổng/lượng mưa năm. Kiểm tra đối chứng so sánh hai chỉ tiêu và chênh lệch giữa hai năm trong báo cáo QA.

Tự chạy từ thư mục `backend`:

```powershell
go test ./internal/assistant/... ./internal/services ./internal/repositories ./internal/modules
```

Sau đó thử lại qua `POST /api/v1/assistant/messages` với mẫu PowerShell trong báo cáo QA. Không chạy migration cho nâng cấp chỉ đọc này.
