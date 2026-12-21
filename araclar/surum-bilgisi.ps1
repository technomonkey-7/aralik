# Programlara simge ve sürüm bilgisi ekler: her komut klasörüne rsrc_windows_amd64.syso yazar (depoya girmez),
# go build onu kendiliğinden alır. Sürüm internal/surum/surum.go'dadır. arayuz-derle ve motor-derle çağırır.
param([Parameter(Mandatory)][string[]]$Komut)
$ErrorActionPreference = 'Stop'
$kok = Split-Path $PSScriptRoot
$m = [regex]::Match((Get-Content (Join-Path $kok 'internal/surum/surum.go') -Raw), 'const temel = "(\d+\.\d+\.\d+)"')
if (-not $m.Success) { throw 'sürüm bulunamadı' }
$surum = $m.Groups[1].Value
$aciklama = @{ 'aralik' = 'Aralık komut satırı'; 'aralik-motor' = 'Aralık motoru'; 'aralik-arayuz' = 'Aralık' }
foreach ($k in $Komut) {
    $klasor = Join-Path $kok "komut/$k"
    $gecici = Join-Path $klasor 'winres.json'
    $bildirim = [ordered]@{ 'identity' = @{ 'name' = "aralik.$k"; 'version' = "$surum.0" }; 'minimum-os' = 'win10'; 'execution-level' = 'as invoker'; 'dpi-awareness' = 'per monitor v2'; 'use-common-controls-v6' = $true; 'long-path-aware' = $true }
    $bilgi = [ordered]@{ FileDescription = $aciklama[$k]; FileVersion = $surum; InternalName = $k; LegalCopyright = 'GPL-3.0'; OriginalFilename = "$k.exe"; ProductName = 'Aralık'; ProductVersion = $surum }
    [ordered]@{
        RT_GROUP_ICON = @{ '#3' = @{ '0000' = '../../kurulum/simge/aralik.ico' } }    # Wails pencere simgesini 3 numaradan okur
        RT_MANIFEST   = @{ '#1' = @{ '0409' = $bildirim } }
        RT_VERSION    = @{ '#1' = @{ '0000' = [ordered]@{ fixed = @{ file_version = "$surum.0"; product_version = "$surum.0" }; info = @{ '0409' = $bilgi } } } }
    } | ConvertTo-Json -Depth 8 | Set-Content $gecici -Encoding utf8NoBOM
    Push-Location $klasor
    try {
        & go run github.com/tc-hib/go-winres@v0.3.3 make --in winres.json --out rsrc --arch amd64
        if ($LASTEXITCODE) { throw "simge ve sürüm bilgisi eklenemedi: $k" }
    } finally { Pop-Location; Remove-Item $gecici -ErrorAction SilentlyContinue }
}
