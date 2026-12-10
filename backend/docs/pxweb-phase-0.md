# PXWeb GĐ0 — khai thác dữ liệu Silver hiện có

## Mục tiêu

GĐ0 không crawl lại PXWeb và không tạo thêm schema. Giai đoạn này dùng dữ liệu
đã có trong `catalog.datasets` và `silver.observations`, khai báo ý nghĩa nghiệp
vụ trong `config/indicator_mappings.json`, sau đó build dữ liệu chuẩn hóa vào
`gold.indicator_values`.

Luồng xử lý:

```text
Silver observation
  -> selector trong catalog.dataset_indicators
  -> indicator trong catalog.indicators
  -> chuẩn hóa value = source_value * scale_factor
  -> Gold indicator value
```

## Kiểm kê nguồn hiện có

| Domain PXWeb | Tổng bảng | Có địa phương | Không có địa phương |
|---|---:|---:|---:|
| Công nghiệp | 9 | 1 | 8 |
| Doanh nghiệp | 56 | 20 | 36 |
| Dân số và lao động | 62 | 23 | 39 |
| **Tổng** | **127** | **44** | **83** |

GĐ0 đưa 28 dataset PXWeb vào Gold: 10 dataset đã có mapping và 18 dataset mới.
Hai nguồn CHIRPS và SoilGrids tiếp tục dùng chung file cấu hình, nên toàn bộ cấu
hình hiện có 30 dataset.

## 18 dataset được bổ sung

### Dân số và lao động

| Bảng | Indicator | Chuẩn hóa |
|---|---|---|
| V02.37 | `labor_force` | nghìn người -> người (`x 1000`) |
| V02.45 | `employed_workers` | nghìn người -> người (`x 1000`) |
| V02.51 | `informal_employment_rate` | giữ nguyên `%` |
| V02.58 | `labor_productivity` | giữ nguyên triệu đồng/lao động |

### Doanh nghiệp

| Bảng | Indicator | Đơn vị Gold |
|---|---|---|
| V05.08 | `operating_enterprises_with_business_results` | doanh nghiệp |
| V05.14 | `female_enterprise_employees` | người |
| V05.17 | `enterprise_business_capital` | tỷ đồng |
| V05.20 | `enterprise_fixed_assets_and_long_term_investment` | tỷ đồng |
| V05.23 | `enterprise_net_revenue` | tỷ đồng |
| V05.32 | `enterprise_employee_total_income` | tỷ đồng |
| V05.35 | `enterprise_average_monthly_income` | nghìn đồng |
| V05.38 | `enterprise_pretax_profit` | tỷ đồng |
| V05.41 | `enterprise_profitability_rate` | `%` |
| V05.44 | `fixed_assets_per_enterprise_employee` | triệu đồng |
| V05.51 | `active_cooperatives` | hợp tác xã |
| V05.52 | `cooperative_employees` | người |
| V05.54 | `non_agricultural_household_establishments` | cơ sở |
| V05.56 | `non_agricultural_household_workers` | người |

Các dataset trên chỉ có hai chiều địa phương và năm. Vì vậy selector rỗng `{}`
được dùng có chủ đích: mọi observation trong dataset đều thuộc đúng một
indicator.

## Dataset có địa phương được hoãn

Các bảng sau có chiều phân loại bổ sung, nên chưa thể đưa vào API chuỗi thời gian
đang yêu cầu `extra_dimensions = {}`:

- `V02.03-07`, `V02.12-14`, `V02.21-23`, `V02.28`, `V02.31`, `V02.34`;
- `V05.26` theo quy mô lao động và `V05.29` theo quy mô vốn.

Các bảng `V02.09`, `V02.16`, `V02.18`, `V02.19`, `V02.25`, `V02.27`,
`V02.30`, `V02.33` có cấu trúc đơn giản nhưng được hoãn vì mức ưu tiên thị
trường thấp hơn nhóm lao động, năng suất và doanh nghiệp của MVP.

## Cách chạy

```powershell
cd backend

go run ./cmd/seed-indicators `
  --config ./config/indicator_mappings.json `
  --validate-only

go run ./cmd/seed-indicators `
  --config ./config/indicator_mappings.json

.\scripts\build_gold_full.ps1 -SkipIndicatorSeed
```

`seed-indicators` chạy trong một transaction. Nếu một observation không khớp
mapping hoặc khớp nhiều mapping, toàn bộ lần seed bị rollback.

`build-gold` dùng `source_observation_id` là khóa unique và thực hiện upsert, nên
chạy lại cùng dataset sẽ cập nhật dữ liệu thay vì tạo duplicate.

## Checkpoint sau khi triển khai

```yaml
indicator_definitions: 36
dataset_mappings: 36
configured_datasets: 30
observations_checked: 24685
matched_exactly_once: 24685
gold_values: 24685
distinct_source_observations: 24685
gold_build_success: 30
gold_build_failed: 0
```

Trạng thái địa lý trong Gold:

```yaml
resolved: 22109
not_applicable: 2536
unresolved: 40
```

40 observation chưa resolve đều là nhãn lịch sử `Hà Tây` trong `V02.20` và
`V02.37` (20 năm cho mỗi bảng). GĐ0 giữ nguyên trạng thái `unresolved` để bảo
toàn lineage; không tự động gán vào Hà Nội khi chưa có quy tắc địa giới lịch sử
được duyệt.
