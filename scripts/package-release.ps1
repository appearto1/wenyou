param(
    [string]$Version = "v1.0.0"
)

$ErrorActionPreference = "Stop"
$RootDir = Split-Path -Parent $PSScriptRoot
$OutDir = Join-Path $RootDir "releases\$Version"
$StageDir = Join-Path $OutDir "_stage"

if (Test-Path $OutDir) { Remove-Item -Recurse -Force $OutDir }
New-Item -ItemType Directory -Force -Path $StageDir | Out-Null

Write-Host "[1/5] Building production Web frontends (Portal & Admin)..." -ForegroundColor Cyan
Set-Location (Join-Path $RootDir "web")
pnpm --filter @mtsec/portal build
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
pnpm --filter @mtsec/admin build
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

function Copy-ServerRuntimeAssets([string]$Dest) {
    New-Item -ItemType Directory -Force -Path (Join-Path $Dest "plugin-host\examples") | Out-Null
    Copy-Item (Join-Path $RootDir "plugin-host\package.json") (Join-Path $Dest "plugin-host\")
    Copy-Item (Join-Path $RootDir "plugin-host\server.mjs") (Join-Path $Dest "plugin-host\")
    Copy-Item (Join-Path $RootDir "plugin-host\magpie_runtime.mjs") (Join-Path $Dest "plugin-host\")
    if (Test-Path (Join-Path $RootDir "plugin-host\examples")) {
        Copy-Item (Join-Path $RootDir "plugin-host\examples\*") (Join-Path $Dest "plugin-host\examples\") -Recurse -ErrorAction SilentlyContinue
    }
    Copy-Item (Join-Path $RootDir "web\apps\portal\dist") (Join-Path $Dest "web-portal") -Recurse
    Copy-Item (Join-Path $RootDir "web\apps\admin\dist") (Join-Path $Dest "web-admin") -Recurse
    Copy-Item (Join-Path $RootDir ".env.example") (Join-Path $Dest ".env.example")
}

Write-Host "[2/5] Cross-compiling OwlayAI Server (linux/amd64)..." -ForegroundColor Cyan
$LinuxStage = Join-Path $StageDir "owlayai-server-linux-amd64"
New-Item -ItemType Directory -Force -Path $LinuxStage | Out-Null
$env:GOWORK = "off"
$env:CGO_ENABLED = "0"
$env:GOOS = "linux"
$env:GOARCH = "amd64"
Set-Location (Join-Path $RootDir "server")
go build -trimpath -ldflags="-s -w" -o (Join-Path $LinuxStage "owlayai-server") ./cmd/all-in-one
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Copy-ServerRuntimeAssets $LinuxStage

@'
#!/usr/bin/env bash
set -euo pipefail
DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
cd "$DIR"
if [ -f .env ]; then set -a; source .env; set +a; fi
export MTSEC_MASTER_KEY="${MTSEC_MASTER_KEY:-$(openssl rand -hex 24 2>/dev/null || echo change-me-32-byte-master-key-now)}"
export MTSEC_ADMIN_BOOTSTRAP_TOKEN="${MTSEC_ADMIN_BOOTSTRAP_TOKEN:-owlay-admin-$(openssl rand -hex 8 2>/dev/null || echo change-me)}"
export PLUGIN_HOST_TOKEN="${PLUGIN_HOST_TOKEN:-owlay-ph-$(openssl rand -hex 8 2>/dev/null || echo change-me)}"
export MTSEC_PLUGIN_HOST_TOKEN="$PLUGIN_HOST_TOKEN"
export MTSEC_PLUGIN_HOST_URL="${MTSEC_PLUGIN_HOST_URL:-http://127.0.0.1:9090}"
export MTSEC_HTTP_ADDR="${MTSEC_HTTP_ADDR:-:8080}"
export MTSEC_ADMIN_UI_ADDR="${MTSEC_ADMIN_UI_ADDR:-:8081}"
export MAGPIE_PLUGIN_CACHE_DIR="$DIR/data/magpie-installed"
mkdir -p "$DIR/data/magpie-installed"

if command -v node >/dev/null 2>&1; then
  node "$DIR/plugin-host/server.mjs" > "$DIR/data/plugin-host.log" 2>&1 &
  PH_PID=$!
  trap 'kill $PH_PID 2>/dev/null || true' EXIT
  echo "[OwlayAI] Magpie Plugin Host v2.1 started (PID=$PH_PID, :9090)"
else
  echo "[OwlayAI] WARN: Node.js >= 20 not found; community Magpie npm plugins require Node.js."
fi

echo "[OwlayAI] Starting OwlayAI Server ($Version)"
echo "  Portal + API : http://127.0.0.1${MTSEC_HTTP_ADDR}"
echo "  Admin Console: http://127.0.0.1${MTSEC_ADMIN_UI_ADDR}  (Token: ${MTSEC_ADMIN_BOOTSTRAP_TOKEN})"
exec "$DIR/owlayai-server"
'@ | Set-Content -Path (Join-Path $LinuxStage "start.sh") -Encoding UTF8

Write-Host "[3/5] Compiling OwlayAI Server (windows/amd64)..." -ForegroundColor Cyan
$WinStage = Join-Path $StageDir "owlayai-server-windows-amd64"
New-Item -ItemType Directory -Force -Path $WinStage | Out-Null
$env:GOOS = "windows"
$env:GOARCH = "amd64"
go build -trimpath -ldflags="-s -w" -o (Join-Path $WinStage "owlayai-server.exe") ./cmd/all-in-one
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Copy-ServerRuntimeAssets $WinStage

@'
$ErrorActionPreference = "Stop"
$Dir = Split-Path -Parent $MyInvocation.MyCommand.Path
Set-Location $Dir
if (Test-Path ".env") {
    Get-Content ".env" | ForEach-Object {
        if ($_ -match '^([^#=\s]+)=(.*)$') { [Environment]::SetEnvironmentVariable($Matches[1], $Matches[2], "Process") }
    }
}
if (-not $env:MTSEC_MASTER_KEY) { $env:MTSEC_MASTER_KEY = [Guid]::NewGuid().ToString("N") + [Guid]::NewGuid().ToString("N") }
if (-not $env:MTSEC_ADMIN_BOOTSTRAP_TOKEN) { $env:MTSEC_ADMIN_BOOTSTRAP_TOKEN = "owlay-admin-" + [Guid]::NewGuid().ToString("N").Substring(0, 12) }
if (-not $env:PLUGIN_HOST_TOKEN) { $env:PLUGIN_HOST_TOKEN = "owlay-ph-" + [Guid]::NewGuid().ToString("N").Substring(0, 12) }
$env:MTSEC_PLUGIN_HOST_TOKEN = $env:PLUGIN_HOST_TOKEN
if (-not $env:MTSEC_PLUGIN_HOST_URL) { $env:MTSEC_PLUGIN_HOST_URL = "http://127.0.0.1:9090" }
if (-not $env:MTSEC_HTTP_ADDR) { $env:MTSEC_HTTP_ADDR = ":8080" }
if (-not $env:MTSEC_ADMIN_UI_ADDR) { $env:MTSEC_ADMIN_UI_ADDR = ":8081" }
$env:MAGPIE_PLUGIN_CACHE_DIR = Join-Path $Dir "data\magpie-installed"
New-Item -ItemType Directory -Force -Path $env:MAGPIE_PLUGIN_CACHE_DIR | Out-Null

$phProc = $null
if (Get-Command node -ErrorAction SilentlyContinue) {
    $phProc = Start-Process -FilePath node -ArgumentList (Join-Path $Dir "plugin-host\server.mjs") -PassThru -WindowStyle Hidden
    Write-Host "[OwlayAI] Magpie Plugin Host v2.1 started (PID=$($phProc.Id), :9090)" -ForegroundColor Green
}
Write-Host "  Portal + API : http://127.0.0.1$($env:MTSEC_HTTP_ADDR)" -ForegroundColor Cyan
Write-Host "  Admin Console: http://127.0.0.1$($env:MTSEC_ADMIN_UI_ADDR)  (Token: $($env:MTSEC_ADMIN_BOOTSTRAP_TOKEN))" -ForegroundColor Yellow
try {
    & (Join-Path $Dir "owlayai-server.exe")
} finally {
    if ($phProc -and -not $phProc.HasExited) { Stop-Process -Id $phProc.Id -Force }
}
'@ | Set-Content -Path (Join-Path $WinStage "start.ps1") -Encoding UTF8

Write-Host "[4/5] Compiling OwlayAI Link Desktop & CLI (windows/amd64, CGO_ENABLED=0)..." -ForegroundColor Cyan
$LinkStage = Join-Path $StageDir "owlayai-link-windows-amd64"
New-Item -ItemType Directory -Force -Path (Join-Path $LinkStage "plugin-host") | Out-Null
Remove-Item Env:GOWORK -ErrorAction SilentlyContinue
$env:CGO_ENABLED = "0"
$env:GOOS = "windows"
$env:GOARCH = "amd64"
Set-Location (Join-Path $RootDir "link")
go build -trimpath -ldflags="-s -w -H=windowsgui" -o (Join-Path $LinkStage "owlayai-link-gui.exe") ./cmd/link-gui
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
go build -trimpath -ldflags="-s -w" -o (Join-Path $LinkStage "owlayai-link-cli.exe") ./cmd/link-cli
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }
Copy-Item (Join-Path $RootDir "plugin-host\package.json") (Join-Path $LinkStage "plugin-host\")
Copy-Item (Join-Path $RootDir "plugin-host\server.mjs") (Join-Path $LinkStage "plugin-host\")
Copy-Item (Join-Path $RootDir "plugin-host\magpie_runtime.mjs") (Join-Path $LinkStage "plugin-host\")

Write-Host "[5/5] Creating release archives and SHA256SUMS.txt..." -ForegroundColor Cyan
$LinuxTar = Join-Path $OutDir "owlayai-server-$Version-linux-amd64.tar.gz"
$WinZip = Join-Path $OutDir "owlayai-server-$Version-windows-amd64.zip"
$LinkZip = Join-Path $OutDir "owlayai-link-$Version-windows-amd64.zip"

tar -czf $LinuxTar -C $StageDir "owlayai-server-linux-amd64"
Compress-Archive -Path $WinStage -DestinationPath $WinZip -Force
Compress-Archive -Path $LinkStage -DestinationPath $LinkZip -Force

Remove-Item -Recurse -Force $StageDir

$sums = @()
foreach ($f in @($LinuxTar, $WinZip, $LinkZip)) {
    $h = (Get-FileHash -Algorithm SHA256 -Path $f).Hash.ToLower()
    $sums += "$h  $(Split-Path -Leaf $f)"
}
$sums | Set-Content -Path (Join-Path $OutDir "SHA256SUMS.txt") -Encoding UTF8

Write-Host ""
Write-Host "Release artifacts generated in $OutDir :" -ForegroundColor Green
Get-ChildItem $OutDir | Select-Object Name, Length | Format-Table -AutoSize
