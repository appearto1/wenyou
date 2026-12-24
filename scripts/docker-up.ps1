$ErrorActionPreference = "Stop"
$RootDir = Split-Path -Parent $PSScriptRoot
Set-Location $RootDir

function New-RandomHex([int]$Bytes = 24) {
    $buf = New-Object byte[] $Bytes
    [System.Security.Cryptography.RandomNumberGenerator]::Create().GetBytes($buf)
    return ($buf | ForEach-Object { $_.ToString("x2") }) -join ""
}

$envFile = Join-Path $RootDir ".env"
if (-not (Test-Path $envFile)) {
    Write-Host "[OwlayAI] 未检测到 .env，正在自动生成高强度随机密钥..." -ForegroundColor Cyan
    $masterKey = New-RandomHex 24
    $adminToken = "owlay-admin-" + (New-RandomHex 10)
    $hostToken = "owlay-ph-" + (New-RandomHex 10)
    $dbPass = New-RandomHex 14

    @(
        "SERVER_PORT=8080"
        "PORTAL_PORT=5173"
        "ADMIN_PORT=5174"
        "MTSEC_MASTER_KEY=$masterKey"
        "MTSEC_ADMIN_BOOTSTRAP_TOKEN=$adminToken"
        "PLUGIN_HOST_TOKEN=$hostToken"
        "POSTGRES_USER=owlay"
        "POSTGRES_PASSWORD=$dbPass"
        "POSTGRES_DB=owlay"
        "MTSEC_ALLOWED_ORIGINS=*"
    ) | Set-Content -Path $envFile -Encoding UTF8
    Write-Host "[OwlayAI] 已生成本地 .env（已受 .gitignore 保护，切勿上传仓库）" -ForegroundColor Green
}

$envMap = @{}
Get-Content $envFile | ForEach-Object {
    if ($_ -match '^([^#=\s]+)=(.*)$') { $envMap[$Matches[1]] = $Matches[2] }
}

Write-Host "[OwlayAI] 正在构建并一键启动 Docker 智算中心..." -ForegroundColor Cyan
docker compose up -d --build
if ($LASTEXITCODE -ne 0) { exit $LASTEXITCODE }

Write-Host ""
Write-Host "=====================================================================" -ForegroundColor Green
Write-Host "  OwlayAI · 猫头鹰 AI 智算中心 Docker 一键部署成功！" -ForegroundColor Green
Write-Host "=====================================================================" -ForegroundColor Green
Write-Host ("  API 网关地址   : http://localhost:{0}" -f ($envMap["SERVER_PORT"] | ForEach-Object { if ($_) { $_ } else { "8080" } }))
Write-Host ("  开发者控制台   : http://localhost:{0}" -f ($envMap["PORTAL_PORT"] | ForEach-Object { if ($_) { $_ } else { "5173" } }))
Write-Host ("  独立运营后台   : http://localhost:{0}" -f ($envMap["ADMIN_PORT"] | ForEach-Object { if ($_) { $_ } else { "5174" } }))
Write-Host ("  运营后台密钥   : {0}" -f $envMap["MTSEC_ADMIN_BOOTSTRAP_TOKEN"]) -ForegroundColor Yellow
Write-Host "---------------------------------------------------------------------"
Write-Host "  查看日志 : docker compose logs -f server plugin-host"
Write-Host "  停止服务 : docker compose down"
Write-Host "=====================================================================" -ForegroundColor Green
