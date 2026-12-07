<#
.SYNOPSIS
Imports the pre-2025 province/district/ward directory into PostGIS.

.DESCRIPTION
The script runs the Go importer from the backend root so relative paths and
backend/.env resolve consistently. It is a dry run by default. Pass -Apply to
commit. No third-party PowerShell modules are required; the Go command uses the
pgx and godotenv dependencies already declared in go.mod.

.INPUTS
-InputFile: provinces.open-api.vn/v1 depth=3 JSON file.
-BoundaryCode: existing boundary set containing the 63 province polygons.
-Apply: commit the transaction instead of rolling it back.

.OUTPUTS
A JSON report with source counts, database counts and geometry coverage.
#>
param(
    [string]$InputFile = "./data/provinces.open-api.vn/data.json",
    [string]$BoundaryCode = "vn_admin_pre_2025_63",
    [switch]$Apply
)

Set-StrictMode -Version Latest
$ErrorActionPreference = "Stop"

$backendRoot = Split-Path -Parent $PSScriptRoot
Push-Location $backendRoot

try {
    $arguments = @(
        "run",
        "./cmd/import-legacy-administrative-directory",
        "--input", $InputFile,
        "--boundary-code", $BoundaryCode
    )

    if ($Apply) {
        $arguments += "--apply"
    }

    & go @arguments
    if ($LASTEXITCODE -ne 0) {
        throw "Importer exited with code $LASTEXITCODE"
    }
}
finally {
    Pop-Location
}
