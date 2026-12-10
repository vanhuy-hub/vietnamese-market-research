<#
Mục đích:
    Chạy pipeline gộp các chỉ tiêu Gold từ địa giới 63 tỉnh trước 2025 sang
    địa giới 34 tỉnh sau sắp xếp bằng crosswalk và aggregation rule đã review.

Input:
    - ConfigPath: file quy tắc sum/ratio/unsupported.
    - Crosswalk: mã ánh xạ địa giới nguồn -> đích.
    - FromYear/ToYear: khoảng năm cần xây lại.
    - Apply: có cờ này mới commit; không có cờ thì command Go tự rollback.

Output:
    Dữ liệu được upsert vào gold.harmonized_indicator_values và lineage tương
    ứng trong gold.harmonized_indicator_inputs khi chạy với -Apply.

Luồng xử lý:
    1. Validate đường dẫn cấu hình và khoảng năm.
    2. Ghép argument an toàn dưới dạng mảng, không nối chuỗi shell.
    3. Gọi cmd/build-harmonized-gold.
    4. Dừng và trả lỗi nếu command Go thất bại.

Logic lõi:
    Script không tự tính toán chỉ tiêu. Transformer Go đọc:
      - method=sum: cộng các tỉnh nguồn thuộc tỉnh đích;
      - method=ratio: cộng tử số/mẫu số rồi mới chia;
      - method=weighted_average: tính trung bình có trọng số cộng được,
        ví dụ GRDP bình quân đầu người dùng dân số làm trọng số;
      - method=unsupported: không suy diễn số liệu sai phương pháp.

Thư viện:
    Chỉ dùng PowerShell built-in và Go CLI đã có trong project.

Lưu ý:
    Chạy không có -Apply trước để xem báo cáo. Có thể chạy lại với -Apply vì
    transformer thay thế/upsert kết quả trong đúng crosswalk và khoảng năm.
#>

param(
    [string]$ConfigPath = ".\config\indicator_aggregation_rules.json",

    [string]$Crosswalk = "vn_admin_pre_2025_63_to_2025_34",

    [ValidateRange(1800, 2200)]
    [int]$FromYear = 2010,

    [ValidateRange(1800, 2200)]
    [int]$ToYear = 2025,

    [switch]$Apply
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path -LiteralPath $ConfigPath -PathType Leaf)) {
    throw "Aggregation config not found: $ConfigPath"
}

if ([string]::IsNullOrWhiteSpace($Crosswalk)) {
    throw "Crosswalk must not be blank"
}

if ($FromYear -gt $ToYear) {
    throw "FromYear must be less than or equal to ToYear"
}

$goArguments = @(
    "run",
    "./cmd/build-harmonized-gold",
    "--config",
    $ConfigPath,
    "--crosswalk",
    $Crosswalk,
    "--from-year",
    $FromYear.ToString(),
    "--to-year",
    $ToYear.ToString()
)

if ($Apply) {
    $goArguments += "--apply"
}

$mode = if ($Apply) { "APPLY" } else { "DRY RUN" }

Write-Host ""
Write-Host "========================================"
Write-Host " HARMONIZED GOLD BUILD - $mode"
Write-Host "========================================"
Write-Host "Crosswalk: $Crosswalk"
Write-Host "Years:     $FromYear-$ToYear"
Write-Host "Config:    $ConfigPath"
Write-Host ""

& go @goArguments

if ($LASTEXITCODE -ne 0) {
    throw "Harmonized Gold build failed with exit code $LASTEXITCODE"
}

Write-Host ""
Write-Host "Harmonized Gold build completed successfully."
