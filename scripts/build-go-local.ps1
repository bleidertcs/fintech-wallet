$ErrorActionPreference = "Stop"

$services = @("user-service", "auth-service", "transaction-service", "notification-service", "worker-service")
$outDir = Join-Path $PSScriptRoot "..\backend-go\bin"
New-Item -ItemType Directory -Force -Path $outDir | Out-Null

foreach ($svc in $services) {
  Write-Host "=== Building $svc ===" -ForegroundColor Cyan
  Push-Location (Join-Path $PSScriptRoot "..\backend-go\$svc")
  try {
    $env:CGO_ENABLED = "0"
    go build -trimpath -ldflags="-s -w" -o (Join-Path $outDir "$svc.exe") ./cmd/server
  } finally {
    Pop-Location
  }
}

Write-Host "=== All 5 Go binaries built in backend-go/bin ===" -ForegroundColor Green
