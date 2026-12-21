# Kurulacak üç programı tek klasöre derler: cikti\kur (aralik.exe, aralik-motor.exe, aralik-arayuz.exe).
# Çalışma alanında commit'lenmemiş değişiklik varsa sürümün sonuna "+" gelir.
$ErrorActionPreference = 'Stop'
$kok = Split-Path -Parent $PSScriptRoot
$kur = Join-Path $kok 'cikti\kur'
Push-Location $kok
try {
    & (Join-Path $PSScriptRoot 'arayuz-derle.ps1')
    & (Join-Path $PSScriptRoot 'motor-derle.ps1') $kur
    Copy-Item (Join-Path $kok 'cikti\aralik-arayuz.exe') $kur -Force
} finally { Pop-Location }
Get-ChildItem $kur -Filter *.exe | ForEach-Object { "{0,-20} {1,6:N1} MB" -f $_.Name, ($_.Length / 1MB) }
