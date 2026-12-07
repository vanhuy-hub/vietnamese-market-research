param(
    [string]$ConfigPath = ".\config\indicator_mappings.json",

    [switch]$SkipIndicatorSeed
)

$ErrorActionPreference = "Stop"

if (-not (Test-Path -LiteralPath $ConfigPath)) {
    throw "Indicator mapping config not found: $ConfigPath"
}

$config = Get-Content `
    -LiteralPath $ConfigPath `
    -Raw `
    -Encoding UTF8 |
    ConvertFrom-Json

if ($null -eq $config.datasets -or $config.datasets.Count -eq 0) {
    throw "No datasets configured in $ConfigPath"
}

Write-Host ""
Write-Host "========================================"
Write-Host " GOLD FULL BUILD"
Write-Host "========================================"
Write-Host "Config: $ConfigPath"
Write-Host "Datasets: $($config.datasets.Count)"
Write-Host ""

if (-not $SkipIndicatorSeed) {
    Write-Host "Seeding indicator catalog..."

    & go run ./cmd/seed-indicators `
        --config $ConfigPath

    if ($LASTEXITCODE -ne 0) {
        throw "Indicator seed failed with exit code $LASTEXITCODE"
    }

    Write-Host "Indicator catalog seeded successfully."
    Write-Host ""
}

$successCount = 0
$failedCount = 0

foreach ($dataset in $config.datasets) {
    $source = [string]$dataset.source_code
    $database = [string]$dataset.database
    $table = [string]$dataset.table

    if ([string]::IsNullOrWhiteSpace($source)) {
        throw "Dataset $database/$table has blank source_code"
    }

    if ([string]::IsNullOrWhiteSpace($database)) {
        throw "Dataset $table has blank database"
    }

    if ([string]::IsNullOrWhiteSpace($table)) {
        throw "A configured dataset has blank table"
    }

    Write-Host "----------------------------------------"
    Write-Host "Building Gold dataset:"
    Write-Host "  Source:   $source"
    Write-Host "  Database: $database"
    Write-Host "  Table:    $table"
    Write-Host "----------------------------------------"

    & go run ./cmd/build-gold `
        --source $source `
        --database $database `
        --table $table

    if ($LASTEXITCODE -ne 0) {
        $failedCount++

        Write-Host ""
        Write-Error "Gold build failed at $database/$table"

        throw (
            "Gold full build stopped: " +
            "success=$successCount failed=$failedCount"
        )
    }

    $successCount++

    Write-Host "Completed: $database/$table"
    Write-Host ""
}

Write-Host "========================================"
Write-Host " GOLD FULL BUILD COMPLETED"
Write-Host "========================================"
Write-Host "Successful datasets: $successCount"
Write-Host "Failed datasets:     $failedCount"