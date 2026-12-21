# Programları doğru etiketlerle derler ve WinDivert sürücüsünün içeri girmediğini doğrular.
#   .\motor-derle.ps1 [-Hedef <klasör>]   varsayılan: cikti\derleme
param([string]$Hedef)
$ErrorActionPreference = 'Stop'
$cikti = Join-Path (Split-Path $PSScriptRoot) 'cikti'
if (-not $Hedef) { $Hedef = Join-Path $cikti 'derleme' }
$null = New-Item -ItemType Directory -Force $Hedef
$etiket = 'with_gvisor,with_external_windivert'
& (Join-Path $PSScriptRoot 'surum-bilgisi.ps1') aralik, aralik-motor
$isler = @(
    @{ Cikti = 'aralik.exe'; Paket = './komut/aralik'; Ek = @() }
    @{ Cikti = 'aralik-motor.exe'; Paket = './komut/aralik-motor'; Ek = @('-tags', $etiket) }
)
Push-Location (Split-Path $PSScriptRoot)
try {
    foreach ($i in $isler) {
        if (-not (Test-Path $i.Paket)) { continue }
        $yol = Join-Path $Hedef $i.Cikti
        $ek = $i.Ek
        & go build -trimpath @ek -o $yol $i.Paket
        if ($LASTEXITCODE) { throw "derlenemedi: $($i.Cikti)" }
        $bayt = [IO.File]::ReadAllBytes($yol)
        # Sürücünün sürüm bilgisindeki açıklama (UTF-16); yalnız .sys dosyasının içinde bulunur.
        foreach ($im in 'WinDivert driver', 'WinDivert 2.2 driver', 'WinDivert.pdb') {
            foreach ($k in [Text.Encoding]::Unicode, [Text.Encoding]::ASCII) {
                if ([Text.Encoding]::Latin1.GetString($bayt).Contains([Text.Encoding]::Latin1.GetString($k.GetBytes($im)))) { throw "$($i.Cikti) içinde WinDivert izi var: $im" }
            }
        }
        $bilgi = & go version -m $yol
        $sb = [bool]($bilgi | Select-String 'github.com/sagernet/sing-box')
        if ($sb -and $i.Cikti -ne 'aralik-motor.exe') { throw "$($i.Cikti) içinde sing-box var" }
        if ($sb -and -not ($bilgi | Select-String "-tags=$etiket")) { throw "$($i.Cikti) yanlış etiketle derlendi" }
        "{0}: {1:N1} MB" -f $i.Cikti, ($bayt.Length / 1MB)
    }
} finally { Pop-Location }
