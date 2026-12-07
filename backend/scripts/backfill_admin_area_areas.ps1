param(
    [string]$BoundaryCode = "",
    [switch]$Apply,
    [switch]$Force
)

$ErrorActionPreference = "Stop"

$commandArguments = @(
    "run",
    "./cmd/backfill-admin-area-areas"
)

if (-not [string]::IsNullOrWhiteSpace($BoundaryCode)) {
    $commandArguments += @(
        "--boundary-code",
        $BoundaryCode
    )
}

if ($Apply) {
    $commandArguments += "--apply"
}

if ($Force) {
    $commandArguments += "--force"
}

& go @commandArguments

if ($LASTEXITCODE -ne 0) {
    throw "Admin area measurement backfill failed with exit code $LASTEXITCODE"
}
