param(
    [ValidateSet("amd64", "arm64")]
    [string]$Arch = "amd64",
    [switch]$SkipFrontend
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

if (-not (Test-Path "build/windows/info.json")) {
    git cat-file -e HEAD:build/windows/info.json 2>$null
    if ($LASTEXITCODE -ne 0) {
        throw "missing build/windows/info.json; version.go embeds it and HEAD does not contain it"
    }
    New-Item -ItemType Directory -Force build/windows | Out-Null
    git show HEAD:build/windows/info.json | Set-Content -Encoding utf8 build/windows/info.json
    Write-Host "restored build/windows/info.json from HEAD (required by version.go)"
}

if (-not $SkipFrontend) {
    Push-Location frontend
    try {
        if (-not (Test-Path node_modules)) {
            npm ci --no-audit --no-fund
            if ($LASTEXITCODE -ne 0) { throw "npm ci failed" }
        }
        npm run build
        if ($LASTEXITCODE -ne 0) { throw "npm run build failed" }
    }
    finally {
        Pop-Location
    }
}

New-Item -ItemType Directory -Force bin | Out-Null

$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = $Arch

go build -tags production -trimpath -buildvcs=false `
    -ldflags="-w -s -H windowsgui" -o bin/gotohp.exe .
if ($LASTEXITCODE -ne 0) { throw "go build failed" }

Write-Host "built bin/gotohp.exe"
