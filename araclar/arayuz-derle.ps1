# Arayüzü derler: önce ön yüz (npm), sonra Go. Çıktı: cikti\aralik-arayuz.exe
# Konsol penceresi açılmasın diye windowsgui; geliştirici araçları kapalı (production).
$ErrorActionPreference = 'Stop'
$kok = Split-Path -Parent $PSScriptRoot
$on = Join-Path $kok 'komut\aralik-arayuz\frontend'
Push-Location $on
try {
    & npm ci --no-audit --no-fund
    if ($LASTEXITCODE -ne 0) { throw 'npm ci başarısız' }
    & npm run build
    if ($LASTEXITCODE -ne 0) { throw 'ön yüz derlenemedi' }
} finally { Pop-Location }
& (Join-Path $PSScriptRoot 'surum-bilgisi.ps1') aralik-arayuz
$cikti = Join-Path $kok 'cikti'
New-Item -ItemType Directory -Force $cikti | Out-Null
Push-Location $kok
try {
    & go build -trimpath -tags production -ldflags '-H windowsgui -s -w' -o (Join-Path $cikti 'aralik-arayuz.exe') ./komut/aralik-arayuz
    if ($LASTEXITCODE -ne 0) { throw 'arayüz derlenemedi' }
} finally { Pop-Location }
Write-Host "tamam: $(Join-Path $cikti 'aralik-arayuz.exe')"
