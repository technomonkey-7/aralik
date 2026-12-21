# Aralık

Windows için engel aşma aracı. Engellenen siteyi kendisi fark eder, açan yolu bulur ve hatırlar. Engelsiz siteler aracın
içinden geçmez, bu yüzden internetiniz yavaşlamaz. VPN değildir: arkasında bir sunucu yoktur, hiçbir yere bilgi göndermez.

*[English below](#english)*

![Aralık'ın ana ekranı](gorseller/ana.png)

## Kurma

1. [Releases](https://github.com/technomonkey-7/aralik/releases) sayfasından `Aralik-Kur-….exe` dosyasını indirin ve açın.
2. Program imzalı değil, bu yüzden Windows uyarı gösterebilir: "Ek bilgi", sonra "Yine de çalıştır".
3. Simgesi saatin yanına gelir. Engelli bir siteye girince yolu kendisi arar; ilk giriş birkaç saniye sürebilir.

Windows 10 (1809 ve sonrası) ya da Windows 11, 64 bit gerekir. Kaldırmak için: Windows Ayarlar > Uygulamalar > Aralık.

## Nasıl çalışır

![Bir sitenin neden kapalı olduğunu ve nasıl açıldığını gösteren ekran](gorseller/siteler.png)

- Bilgisayarın DNS sorularına Aralık cevap verir. Engelsiz site gerçek adresini alır ve doğrudan açılır.
- Engelli site kendi ayırdığı bir adres alır (`198.18.0.0/15`). Yalnız bu adresler sanal ağ kartına gelir.
- Aralık o siteyi açan yolu dener: şifreli DNS, ilk mesajı iki pakete bölme, sitenin başka bir IP'si. Sonucu sitenin
  sertifikasıyla doğrular, çalışanı hatırlar ve ara sıra yeniden sınar.
- Bazı IPTV (Xtream) sunucularının cevabı da yolda yutuluyor; Aralık bu cevabı yeniden ister. Ayarlar'dan kapatılır.
- DNS soruları şifreli gider: Cloudflare, gecikirse Quad9, son çare Google.

## Ne kadar çalışıyor

Hepsi Aralık 2026'da tek bir ev hattında (Superonline) ölçüldü. Başka operatörde sonuç farklı olabilir.

| Ölçüm | Sonuç |
|---|---|
| Engelli 49 site | 49'u açıldı |
| Engelsiz 829 site | Aralık yüzünden bozulan yok |
| İndirme hızı, Aralık'tan geçen / geçmeyen | 829 / 817 Mbit/sn |

## Sınırları

- Sitenin bütün IP adresleri engelliyse açamaz. Bunun için VPN gerekir.
- İnternet sağlayıcınız bağlandığınız IP'yi, çoğu sitede site adını da görür. Aralık kimliğinizi gizlemez.
- VPN açıkken bekler, VPN kapanınca devam eder.
- Başka bir engel aşma aracıyla aynı anda çalıştırmayın.
- Yalnız Windows'ta çalışır. Android, TV, macOS ya da Linux için [Shroudly](https://github.com/umutxyp/Shroudly)'ye bakın.

## Durum

Kendi bilgisayarım için yazdım ve işimi görüyor. Olduğu gibi paylaşıyorum: yeni özellik planım yok, sorulara yetişemeyebilirim.
İsteyen alıp geliştirebilir. Bulunduğunuz yerin kurallarına uymak size aittir.

Sorun bildirirken: Ayarlar > Sorun bildir bir tanı dosyası hazırlar. Issues herkese açıktır; dosyayı koymadan önce "Site adlarını
da ekle"yi kapatın.

## Derleme

Gerekenler: Go 1.27, Node 24, PowerShell 7, kurulum dosyası için Inno Setup 6.

```powershell
.\araclar\kur-derle.ps1     # üç program: cikti\kur
.\araclar\paket.ps1         # kurulum dosyası: cikti\paket
```

Testler:

```powershell
go test -tags with_gvisor,with_external_windivert ./...
cd komut\aralik-arayuz\frontend; npm ci; npm test
```

| Klasör | İçinde ne var |
|---|---|
| `komut/aralik-motor` | Windows servisi: sanal kart, DNS, yol öğrenme |
| `komut/aralik-arayuz` | Saatin yanındaki simge, panel ve pencere (Wails 3, React) |
| `komut/aralik` | Komut satırı |
| `internal` | Motorun parçaları |
| `kurulum/aralik.iss` | Kurulum sihirbazı (Inno Setup 6) |

## Lisans

GPL-3.0 ([LICENSE](LICENSE)). Sanal kart için [sing-box](https://github.com/SagerNet/sing-box) kitaplığını kullanır; o projeyle bir
bağı yoktur. Kurulumla gelen `LISANSLAR.txt` kullanılan bütün parçaların lisanslarını içerir.

---

## English

Aralık ("the gap") is a Windows tool that opens blocked sites. It notices which sites are blocked, finds a way through (encrypted DNS,
splitting the first message into two packets, or another IP of the same site) and remembers it. Sites that are not blocked never pass
through it, so your connection keeps its speed. It is not a VPN: there is no server behind it and it sends nothing anywhere.

- **Install:** get `Aralik-Kur-….exe` from [Releases](https://github.com/technomonkey-7/aralik/releases). It is not signed, so Windows may
  warn you: "More info", then "Run anyway". Needs 64-bit Windows 10 (1809+) or 11. The interface is in Turkish and English.
- **Limits:** it cannot open a site whose IP addresses are all blocked, and it does not hide who you are. All measurements come from one
  home line in Türkiye; other providers may behave differently.
- **Status:** I wrote it for my own computer and share it as it is. No new features are planned and support is not promised. Forks are welcome.
- **Reporting a problem:** issues are public. Turn off "Also include site names" before you attach the diagnostics file.
- **Other platforms:** see [Shroudly](https://github.com/umutxyp/Shroudly) for Android, TV, macOS and Linux.
- **Licence:** GPL-3.0. Uses the [sing-box](https://github.com/SagerNet/sing-box) library and is not affiliated with that project.
