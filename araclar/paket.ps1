# Paylaşılacak dosyaları hazırlar: cikti\paket (kurulum, OKUBENI).
#   .\paket.ps1 [-Motor <başka aralik-motor.exe>] [-Cikti <klasör>]   (-Motor yalnız geri alma denemesi için)
# -Cikti var olan bir klasör olabilir: yalnız önceki paketin dosyaları silinir, öbür dosyalara dokunulmaz.
# Pakete giren her dosyada bu bilgisayara ait iz arar; bulursa durur.
param([string]$Motor, [string]$Cikti)
$ErrorActionPreference = 'Stop'
$kok = Split-Path $PSScriptRoot
if (-not $Cikti) { $Cikti = Join-Path $kok 'cikti\paket' }
$Cikti = $ExecutionContext.SessionState.Path.GetUnresolvedProviderPathFromPSPath($Cikti) # göreli yol, betiğin çağrıldığı klasöre göre
$iscc = @("$env:LOCALAPPDATA\Programs\Inno Setup 6\ISCC.exe", "${env:ProgramFiles(x86)}\Inno Setup 6\ISCC.exe") | Where-Object { Test-Path $_ } | Select-Object -First 1
if (-not $iscc) { throw 'Inno Setup 6 yok: winget install JRSoftware.InnoSetup' }
$surum = [regex]::Match((Get-Content (Join-Path $kok 'internal/surum/surum.go') -Raw), 'const temel = "(\d+\.\d+\.\d+)"').Groups[1].Value
if (-not $surum) { throw 'sürüm bulunamadı' }

# Bu bilgisayara ve kişiye ait izler (UTF-8 ve UTF-16 aranır). .kisisel-izler depoya girmez: satır başına bir kelime.
$izler = @("\Users\$env:USERNAME", "/Users/$env:USERNAME")
$ek = Join-Path $kok '.kisisel-izler'
if (Test-Path $ek) { $izler += Get-Content $ek }
$izler = @($izler | Where-Object { $_ })
function Assert-Izsiz([string]$klasor) {
    foreach ($d in Get-ChildItem $klasor -Recurse -File) {
        $b = [Text.Encoding]::Latin1.GetString([IO.File]::ReadAllBytes($d.FullName))
        foreach ($iz in $izler) {
            foreach ($k in [Text.Encoding]::UTF8, [Text.Encoding]::Unicode) {
                if ($b.Contains([Text.Encoding]::Latin1.GetString($k.GetBytes($iz)), [StringComparison]::OrdinalIgnoreCase)) { throw "$($d.Name) içinde kişisel iz var (iz no $($izler.IndexOf($iz)))" }
            }
        }
    }
}

Push-Location $kok
try {
    if (git status --porcelain) { Write-Warning 'commit edilmemiş değişiklik var: programlar yayınlanan kaynakla aynı olmaz' }
    & (Join-Path $PSScriptRoot 'kur-derle.ps1')
    $hazirlik = Join-Path $kok 'cikti\paket-hazirlik'
    if (Test-Path $hazirlik) { Remove-Item $hazirlik -Recurse -Force }
    $null = New-Item -ItemType Directory -Force $hazirlik, $Cikti
    Get-ChildItem $Cikti -File | Where-Object Name -Match '^(Aralik-Kur-[\d.]+\.exe|OKUBENI\.txt)$' | Remove-Item -Force
    Copy-Item 'cikti\kur\*.exe' $hazirlik
    if ($Motor) { Copy-Item $Motor (Join-Path $hazirlik 'aralik-motor.exe') -Force }
    Copy-Item 'LICENSE' (Join-Path $hazirlik 'LICENSE.txt')
    & node araclar/lisanslar.mjs (Join-Path $hazirlik 'LISANSLAR.txt')
    if ($LASTEXITCODE) { throw 'lisans listesi çıkmadı' }
    Assert-Izsiz $hazirlik

    & $iscc /Q "/DSurum=$surum" "/DKaynak=$hazirlik" "/O$Cikti" kurulum\aralik.iss
    if ($LASTEXITCODE) { throw 'kurulum dosyası derlenemedi' }

    (Get-Content kurulum\OKUBENI.txt -Raw).Replace('@SURUM@', $surum) -replace "`r?`n", "`r`n" | Set-Content (Join-Path $Cikti 'OKUBENI.txt') -Encoding utf8BOM -NoNewline
} finally { Pop-Location }
Get-ChildItem $Cikti -File | Where-Object Name -Match '^(Aralik-.*|OKUBENI\.txt)$' | ForEach-Object { '{0,-34} {1,7:N1} MB  {2}' -f $_.Name, ($_.Length / 1MB), (Get-FileHash $_.FullName).Hash }
