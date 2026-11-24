# craweb

`craweb` là pipeline lấy dữ liệu PXWeb cho nền tảng nghiên cứu thị trường Việt Nam.

Phiên bản đầu tập trung vào:

- khám phá danh sách database và table;
- tải metadata và dimensions;
- lập kế hoạch POST theo giới hạn số ô;
- tải raw response có manifest và checksum để kiểm tra phiên bản;
- chưa đưa dữ liệu định lượng vào vector database.

## Cấu trúc

```text
src/craweb/
├── client.py          # PXWeb HTTP client, retry và rate limit
├── config.py          # cấu hình qua environment variables
├── discovery.py       # crawl database/table/metadata catalog
├── models.py          # data contracts
├── query_planner.py   # chia request dưới giới hạn cells
├── storage.py         # atomic raw snapshot storage
└── cli.py             # command-line interface
```

## Cài đặt

PowerShell:

```powershell
py -3.14 -m venv .venv
.\.venv\Scripts\Activate.ps1
python -m pip install -e .
```

Project chỉ dùng Python standard library ở giai đoạn đầu.

## Lệnh chính

Khám phá database và table:

```powershell
craweb catalog
```

Chỉ lấy một database:

```powershell
craweb catalog --database "Dân số và lao động"
```

Lấy cả metadata của từng table:

```powershell
craweb catalog --database "Dân số và lao động" --with-metadata
```

Xem metadata một bảng:

```powershell
craweb metadata "Dân số và lao động" "V02.01.px"
```

Lập kế hoạch batch mà chưa tải dữ liệu:

```powershell
craweb plan "Dân số và lao động" "V02.01.px" --max-cells 50000
```

Tải toàn bộ table qua form export của giao diện PXWeb:

```powershell
craweb fetch "Dân số và lao động" "V02.01.px" --transport webform --format json-stat
```

`webform` là transport mặc định. Nó giữ session cookie, đọc các trường ASP.NET
`__VIEWSTATE`/`__EVENTVALIDATION`, chọn dimension và tải JSON-stat giống thao tác
trên giao diện. Có thể dùng `--transport api` nếu NSO mở lại API POST.

> PXWeb NSO có thể áp dụng WAF/rate-limit cho POST. Hãy xác minh payload và headers qua DevTools trước khi chạy tải hàng loạt. Không tăng concurrency trước khi có sự cho phép của nguồn.

## Trạng thái kiểm tra endpoint

Ngày 13/11/2026, smoke test trực tiếp cho thấy:

- `GET /api/v1/vi` hoạt động;
- GET danh sách bảng và metadata của `Dân số và lao động/V02.01.px` hoạt động;
- metadata bảng mẫu có 3.150 ô và được planner xếp thành một batch;
- `POST` API cùng endpoint trả `404 Not Found` từ IIS, kể cả truy vấn tối giản một ô và `Content-Type: application/json`;
- export qua WebForms đã tải thành công bảng `V02.01.px` gồm 3.150 giá trị JSON-stat.

Vì vậy `catalog`, `metadata`, `plan` và `fetch --transport webform` đã được xác
minh với server thật. Crawler ghi lỗi từng database vào `manifest.json` và tiếp
tục với database khác; hãy luôn đọc trường `errors` sau mỗi lần chạy catalog.

## Chạy test

```powershell
python -m unittest discover -s tests -v
```

## Dữ liệu đầu ra

```text
data/raw/pxweb/
├── catalog/
├── metadata/
└── data/
```

Mỗi lần fetch tạo thư mục snapshot mới có `manifest.json`, query payload và raw response. Raw snapshot không bị ghi đè.

## Giải mã JSON-stat

Chuyển raw JSON-stat thành các hàng phẳng để nạp database hoặc xuất CSV:

```python
from craweb.jsonstat_decoder import decode_file, write_csv

input_path = "data/raw/pxweb/data/dan-so-va-lao-dong/v02-01-px/20261113T213302+0700/batch_00001.json"

for row in decode_file(input_path):
    print(row)
    break

write_csv(input_path, "data/silver/v02-01.csv")
```

Một hàng kết quả có dạng:

```python
{
    "Địa phương__code": "0",
    "Địa phương": "CẢ NƯỚC",
    "Năm__code": "0",
    "Năm": "2011",
    "Chỉ tiêu__code": "0",
    "Chỉ tiêu": "Diện tích(Km2)(*)",
    "value": 330957.6,
}
```

