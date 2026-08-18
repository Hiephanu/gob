# Build all three services into ./bin (Windows PowerShell).
$ErrorActionPreference = "Stop"

$go = "go"
if (Get-Command go -ErrorAction SilentlyContinue) { $go = (Get-Command go).Source }

New-Item -ItemType Directory -Path "bin" -Force | Out-Null

& $go build -o bin/job-api.exe ./cmd/job-api
if (-not $?) { exit 1 }
& $go build -o bin/job-scheduler.exe ./cmd/job-scheduler
if (-not $?) { exit 1 }
& $go build -o bin/job-worker.exe ./cmd/job-worker
if (-not $?) { exit 1 }

Write-Host "Built: bin/job-api.exe, bin/job-scheduler.exe, bin/job-worker.exe"
