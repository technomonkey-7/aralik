; Aralık kurulum ve kaldırma sihirbazı.
; Derleyen: araclar\paket.ps1 (/DSurum=… /DKaynak=<üç programın ve lisansların klasörü>)
;
; Programları Inno'nun kendi kopyalaması değil, Kur işlevi koyar: servisi durdurur, eskileri kenara alır, yenileri
; koyar, başlatır ve denetler. Tutmazsa eski hali geri koyup Abort der. Bu iş kayıttan önce (ssInstall) olduğu için
; tutmayan bir ilk kurulum Uygulamalar listesine hiç girmez, tutmayan bir güncelleme eski sürümü listede bırakır.
; Inno'nun sonraki adımları (lisanslar, kısayollar, kayıt) yarıda kalırsa Kur'un yaptığını DeinitializeSetup geri alır.

#define Servis "Aralik"
#define AcilisAdi "AralikArayuz"
#define CalistirAnahtari "Software\Microsoft\Windows\CurrentVersion\Run"
#define AgDenetimi "SOFTWARE\Policies\Microsoft\Windows\NetworkConnectivityStatusIndicator"

[Setup]
AppId={{7E0A7C5E-6C6B-4B0E-9B1C-2D6B1F3C9A41}
AppName=Aralık
AppVersion={#Surum}
AppVerName=Aralık {#Surum}
AppPublisher=Aralık
VersionInfoVersion={#Surum}.0
VersionInfoDescription=Aralık kurulumu
DefaultDirName={commonpf64}\Aralik
UsePreviousAppDir=no
DisableDirPage=yes
DisableProgramGroupPage=yes
DisableReadyPage=yes
DisableWelcomePage=no
PrivilegesRequired=admin
ArchitecturesAllowed=x64os
ArchitecturesInstallIn64BitMode=x64os
MinVersion=10.0.17763
CloseApplications=no
AllowCancelDuringInstall=no
SetupMutex=AralikKurulum,Global\AralikKurulum
SetupLogging=yes
UninstallLogging=yes
ShowLanguageDialog=yes
LanguageDetectionMethod=locale
OutputBaseFilename=Aralik-Kur-{#Surum}
SetupIconFile=simge\aralik.ico
UninstallDisplayIcon={app}\aralik-arayuz.exe
UninstallDisplayName=Aralık
WizardStyle=modern dynamic
WizardImageFile=simge\yan-100.png,simge\yan-150.png,simge\yan-200.png
WizardSmallImageFile=simge\ust-100.png,simge\ust-150.png,simge\ust-200.png
Compression=lzma2/max
SolidCompression=yes

[Languages]
Name: "tr"; MessagesFile: "compiler:Languages\Turkish.isl"
Name: "en"; MessagesFile: "compiler:Default.isl"

[Messages]
tr.WelcomeLabel1=Aralık'ı kurun
tr.WelcomeLabel2=Aralık, engellenen siteleri açar. Öbür sitelere dokunmaz ve hiçbir yere bilgi göndermez.%n%nSimgesi saatin yanında durur. İstediğiniz zaman oradan kapatabilir, Windows'un Uygulamalar listesinden kaldırabilirsiniz.
tr.ClickNext=Başlamak için Kur düğmesine basın.
tr.ClickFinish=
tr.FinishedHeadingLabel=Aralık hazır
tr.FinishedLabelNoIcons=Aralık kuruldu. Simgesi saatin yanında, oradan açıp kapatabilirsiniz.%n%nSimgeyi görmüyorsanız saatin yanındaki yukarı ok işaretine (^) basın.
tr.FinishedLabel=Aralık kuruldu. Simgesi saatin yanında, oradan açıp kapatabilirsiniz.%n%nSimgeyi görmüyorsanız saatin yanındaki yukarı ok işaretine (^) basın.
en.WelcomeLabel1=Install Aralık
en.WelcomeLabel2=Aralık opens blocked sites. It leaves other sites alone and sends nothing anywhere.%n%nIts icon sits next to the clock. You can turn it off there at any time, or remove it from the Windows Apps list.
en.ClickNext=Press Install to start.
en.ClickFinish=
en.FinishedHeadingLabel=Aralık is ready
en.FinishedLabelNoIcons=Aralık is installed. Its icon is next to the clock; you can turn it on and off there.%n%nIf you don't see the icon, press the up arrow (^) next to the clock.
en.FinishedLabel=Aralık is installed. Its icon is next to the clock; you can turn it on and off there.%n%nIf you don't see the icon, press the up arrow (^) next to the clock.

[CustomMessages]
tr.Ac=Aralık'ı aç
tr.BaslattanAc=Aralık kuruldu. Paneli açmak için Başlat menüsünde "Aralık" yazın.
tr.KisayolAciklama=Engelli siteleri açar
tr.Masaustu=Masaüstüne kısayol koy
tr.Rakip=Şu anda başka bir engel aşma aracı çalışıyor: %1%n%nİkisi birlikte çalışırsa siteler açılmayabilir. Kurduktan sonra birini kapatın.%n%nKuruluma devam edilsin mi?
tr.WebView=Panel için Microsoft WebView2 gerekiyor
tr.WebViewIn=Microsoft'un sitesinden indiriliyor.
tr.WebViewKur=Kuruluyor, birkaç dakika sürebilir.
tr.WebViewYok=Microsoft WebView2 kurulamadı. Aralık'ın paneli buna dayanıyor, o yüzden kurulum başlamadı.%n%nİnternet bağlantınızı denetleyip yeniden deneyin.%n%n%1
tr.SahipYok=Oturum açmış kullanıcı bulunamadı. Kurulumu, Aralık'ı kullanacak hesapla oturum açıp yeniden başlatın.
tr.DurumKapat=Çalışan Aralık kapatılıyor…
tr.DurumKoy=Dosyalar yerleştiriliyor…
tr.DurumBaslat=Aralık başlatılıyor…
tr.DurumDenetle=Çalıştığı denetleniyor…
tr.DurumGeri=Geri alınıyor…
tr.TutmadiIlk=Aralık kurulamadı, bilgisayarınızda bir değişiklik bırakılmadı.
tr.TutmadiGuncel=Yeni sürüm kurulamadı, eski sürüm geri kondu.
tr.TutmadiGeriYok=Yeni sürüm kurulamadı ve eski sürüm de başlatılamadı. Bilgisayarı yeniden başlatıp kurulumu yeniden çalıştırın. İnternetiniz normal çalışır.
tr.Sebep=Sebep: %1%n%nAyrıntı: %2
tr.SDurmadi=çalışan motor durmadı
tr.SDosya=dosya yazılamadı (%1)
tr.SServis=Windows servisi kurulamadı (%1)
tr.SBaslamadi=motor başlamadı
tr.SDenetim=motor başladı ama sanal ağ kartını açamadı
tr.SYarida=kurulum yarıda kesildi
tr.VeriSoru=Öğrenilmiş siteler ve ayarlar da silinsin mi?
tr.VeriAciklama=Aralık'ı yeniden kurmayı düşünüyorsanız saklayın: siteler yeniden öğrenilmeden açılır.
tr.VeriSakla=Sakla
tr.VeriSil=Onları da sil
tr.KaldirDurmadi=Aralık'ın motoru durmadı, o yüzden hiçbir şey silinmedi. Bilgisayarı yeniden başlatıp kaldırmayı bir daha deneyin.
en.Ac=Open Aralık
en.BaslattanAc=Aralık is installed. To open its panel, type "Aralık" in the Start menu.
en.KisayolAciklama=Opens blocked sites
en.Masaustu=Add a desktop shortcut
en.Rakip=Another unblocking tool is running: %1%n%nSites may not open if both run together. Close one of them after installing.%n%nContinue with the installation?
en.WebView=The panel needs Microsoft WebView2
en.WebViewIn=Downloading from Microsoft.
en.WebViewKur=Installing. This can take a few minutes.
en.WebViewYok=Microsoft WebView2 could not be installed. Aralık's panel depends on it, so the installation did not start.%n%nCheck your internet connection and try again.%n%n%1
en.SahipYok=No signed-in user was found. Sign in with the account that will use Aralık and start Setup again.
en.DurumKapat=Closing the running Aralık…
en.DurumKoy=Copying files…
en.DurumBaslat=Starting Aralık…
en.DurumDenetle=Checking that it works…
en.DurumGeri=Undoing…
en.TutmadiIlk=Aralık could not be installed. Nothing was changed on your computer.
en.TutmadiGuncel=The new version could not be installed. The old version was put back.
en.TutmadiGeriYok=The new version could not be installed and the old one did not start either. Restart the computer and run Setup again. Your internet works normally.
en.Sebep=Reason: %1%n%nDetails: %2
en.SDurmadi=the running engine did not stop
en.SDosya=a file could not be written (%1)
en.SServis=the Windows service could not be set up (%1)
en.SBaslamadi=the engine did not start
en.SDenetim=the engine started but could not open its virtual network adapter
en.SYarida=the installation was interrupted
en.VeriSoru=Delete the learned sites and settings too?
en.VeriAciklama=Keep them if you may install Aralık again: sites will open without being learned again.
en.VeriSakla=Keep them
en.VeriSil=Delete them too
en.KaldirDurmadi=Aralık's engine did not stop, so nothing was deleted. Restart the computer and try to uninstall again.

[Files]
Source: "{#Kaynak}\aralik.exe"; Flags: dontcopy
Source: "{#Kaynak}\aralik-motor.exe"; Flags: dontcopy
Source: "{#Kaynak}\aralik-arayuz.exe"; Flags: dontcopy
Source: "{#Kaynak}\LICENSE.txt"; DestDir: "{app}"; Flags: ignoreversion
Source: "{#Kaynak}\LISANSLAR.txt"; DestDir: "{app}"; Flags: ignoreversion

[Icons]
Name: "{commonprograms}\Aralık"; Filename: "{app}\aralik-arayuz.exe"; Comment: "{cm:KisayolAciklama}"
Name: "{code:SahipMasaustu}\Aralık"; Filename: "{app}\aralik-arayuz.exe"; Comment: "{cm:KisayolAciklama}"; Check: MasaustuIstendi

[Registry]
; HKCU değil: yönetici onayını başka hesap verdiyse HKCU onundur. Kayıt, oturumun sahibine yazılır.
Root: HKU; Subkey: "{code:SahipSID}\{#CalistirAnahtari}"; ValueType: string; ValueName: "{#AcilisAdi}"; ValueData: """{app}\aralik-arayuz.exe"" --oturum"; Flags: uninsdeletevalue
; Windows 10 "internet var mı" diye bakarken yalnız yeni bağlanan kartın DNS'ine soruyor; Aralık açıkken o yol kapalı olduğu
; için uykudan ya da Wi-Fi değişince dakikalarca "internet yok" diyordu. Bu ilke sorunun her karttan gitmesine izin verir
; (bilgisayar yeniden başlayınca geçerli olur). Windows 11 denetimi başka yoldan yapıyor.
Root: HKLM64; Subkey: "{#AgDenetimi}"; ValueType: dword; ValueName: "UseGlobalDns"; ValueData: "1"; Flags: uninsdeletevalue uninsdeletekeyifempty; Check: AgDenetimiGerek

[Run]
; explorer üzerinden: sihirbaz yönetici olarak açıldıysa bile panel sıradan kullanıcı haklarıyla açılır.
Filename: "{win}\explorer.exe"; Parameters: """{app}\aralik-arayuz.exe"""; Description: "{cm:Ac}"; Flags: postinstall nowait runasoriginaluser skipifsilent; Check: SahipOlarakAcilir

[UninstallDelete]
Type: files; Name: "{app}\aralik.exe"
Type: files; Name: "{app}\aralik-motor.exe"
Type: files; Name: "{app}\aralik-arayuz.exe"
Type: files; Name: "{app}\*.eski"
Type: dirifempty; Name: "{app}"

[Code]
type
  TServisDurumu = record
    Tur, Hal, Kabul, Cikis, OzelCikis, Asama, Bekle: Cardinal;
  end;

const
  SERVIS_YOK = 0;
  DURDU = 1;
  CALISIYOR = 4;
  // Windows'un varsayılan servis izinleri; sonuna yalnız sahibin başlatma, durdurma ve görme izni eklenir ("Çık" için).
  SERVIS_IZNI = 'D:(A;;CCLCSWRPWPDTLOCRRC;;;SY)(A;;CCDCLCSWRPWPDTLOCRSDRCWDWO;;;BA)(A;;CCLCSWLOCRRC;;;IU)(A;;CCLCSWLOCRRC;;;SU)';
  WEBVIEW = '{F3017226-FE2A-4295-8BDF-00C3A9A7E4C5}';
  WEBVIEW_ADRES = 'https://go.microsoft.com/fwlink/p/?LinkId=2124703';

var
  Sahip: String;
  ArayuzAcikti, VeriVardi, VeriSilinsin: Boolean;
  Ilk, KurBitti: Boolean; // KurBitti: programlar ve servis kondu, Inno'nun kendi adımları sürüyor
  EskiYol, EskiIzin, EskiAcilis, KaldirilanSahip: String;
  Indirme: TDownloadWizardPage;
  Bekleme: TOutputMarqueeProgressWizardPage;
  MasaustuKutusu: TNewCheckBox;
  Cikanlar: TStringList; // {tmp}'ye çıkarılmış programlar

function OpenSCManager(Makine, Veritabani: String; Erisim: Cardinal): THandle; external 'OpenSCManagerW@advapi32.dll stdcall';
function OpenService(Yonetici: THandle; Ad: String; Erisim: Cardinal): THandle; external 'OpenServiceW@advapi32.dll stdcall';
function CloseServiceHandle(H: THandle): BOOL; external 'CloseServiceHandle@advapi32.dll stdcall';
function QueryServiceStatus(H: THandle; var D: TServisDurumu): BOOL; external 'QueryServiceStatus@advapi32.dll stdcall';

function SahipSID(P: String): String;
begin
  Result := Sahip;
end;

// Sihirbaz başka bir yönetici hesabıyla "yönetici olarak çalıştır" denerek açıldıysa kullanıcı adına program açamaz.
// 0: açar · 1: açamaz · 2: hesap doğru ama sihirbaz "yönetici olarak çalıştır" ile açılmış, yetkisi fazla.
function SahipKodu: Integer;
begin
  if not ExecAsOriginalUser(ExpandConstant('{app}\aralik.exe'), 'oturum-ben', '', SW_HIDE, ewWaitUntilTerminated, Result) then Result := 1;
end;

function SahipOlarakAcilir: Boolean;
begin
  Result := SahipKodu <> 1;
end;

// Güncellemeden önce açık olan paneli görünmeden geri açar. Yetki fazlaysa panel onunla açılmaz (sonra kısayol ona
// seslenemez): gezgine açtırılır, o parametre iletemediği için panel görünür.
procedure ArayuzuGeriAc;
var
  Kod: Integer;
begin
  case SahipKodu of
    0: ExecAsOriginalUser(ExpandConstant('{app}\aralik-arayuz.exe'), '--oturum --gizli', '', SW_SHOWNORMAL, ewNoWait, Kod);
    2: Exec(ExpandConstant('{win}\explorer.exe'), '"' + ExpandConstant('{app}\aralik-arayuz.exe') + '"', '', SW_SHOWNORMAL, ewNoWait, Kod);
  end;
end;

// Değer varsa yazılmaz: ya önceki kurulumumuz koymuştur (kaldırma kaydı duruyor) ya da başkasınındır, kaldırırken silinmemeli.
function AgDenetimiGerek: Boolean;
var
  W: TWindowsVersion;
begin
  GetWindowsVersionEx(W);
  Result := (W.Build < 22000) and not RegValueExists(HKLM64, '{#AgDenetimi}', 'UseGlobalDns');
end;

// ---- küçük yardımcılar ----

function Sistem(Program_, P: String; var Kod: Integer): Boolean;
begin
  Kod := -1;
  Result := Exec(ExpandConstant('{sys}\') + Program_, P, '', SW_HIDE, ewWaitUntilTerminated, Kod) and (Kod = 0);
  Log(Format('%s %s -> %d', [Program_, P, Kod]));
end;

function Sc(P: String; var Kod: Integer): Boolean;
begin
  Result := Sistem('sc.exe', P, Kod);
end;

function ServisHali: Cardinal;
var
  Y, S: THandle;
  D: TServisDurumu;
begin
  Result := SERVIS_YOK;
  Y := OpenSCManager('', 'ServicesActive', 1);
  if Y = 0 then exit;
  S := OpenService(Y, '{#Servis}', 4);
  if S <> 0 then begin
    if QueryServiceStatus(S, D) then Result := D.Hal;
    CloseServiceHandle(S);
  end;
  CloseServiceHandle(Y);
end;

function HalBekle(Hal: Cardinal; Saniye: Integer): Boolean;
var
  I: Integer;
begin
  for I := 1 to Saniye * 5 do begin
    Result := ServisHali = Hal;
    if Result then exit;
    Sleep(200);
  end;
end;

function ServisiDurdur: Boolean;
var
  Kod: Integer;
begin
  if (ServisHali <> SERVIS_YOK) and (ServisHali <> DURDU) then Sc('stop {#Servis}', Kod);
  Result := (ServisHali = SERVIS_YOK) or HalBekle(DURDU, 25);
end;

// ArayuzuKapat çalışan paneli kapattırır; çalışıyor muydu, onu söyler. Zorla öldürülen panelin simgesi saatin yanında
// kalıyor, o yüzden önce istenir; eski sürümler isteği bilmez, onlar öldürülür.
function ArayuzuKapat(Program_: String): Boolean;
var
  Kod: Integer;
begin
  Kod := -1;
  Exec(Program_, '--kapat', '', SW_HIDE, ewWaitUntilTerminated, Kod);
  Log(Format('arayüz --kapat -> %d', [Kod]));
  Result := Kod = 0;
  if not Result then Result := Sistem('taskkill.exe', '/F /T /IM aralik-arayuz.exe', Kod);
end;

function Tirnakli(S: String): String; // sc.exe'ye tek parça gitsin
begin
  StringChangeEx(S, '"', '\"', True);
  Result := '"' + S + '"';
end;

// Virüs taraması yeni kapanan ya da yeni yazılan dosyayı kısa süre tutabiliyor.
function Tasi(Nereden, Nereye: String): Boolean;
var
  I: Integer;
begin
  for I := 1 to 40 do begin
    Result := RenameFile(Nereden, Nereye);
    if Result then exit;
    Sleep(250);
  end;
end;

function Kopyala(Nereden, Nereye: String): Boolean;
var
  I: Integer;
begin
  for I := 1 to 40 do begin
    Result := CopyFile(Nereden, Nereye, False);
    if Result then exit;
    Sleep(250);
  end;
end;

function Sil(Yol: String): Boolean;
var
  I: Integer;
begin
  for I := 1 to 20 do begin
    Result := not FileExists(Yol) or DeleteFile(Yol);
    if Result then exit;
    Sleep(250);
  end;
end;

// Bağlantı olan klasör izlenmez, yalnız bağlantı silinir (Inno'nun DelTree'si de içeride böyle davranır).
function AgacSil(Yol: String): Boolean;
var
  I: Integer;
begin
  for I := 1 to 20 do begin
    Result := not DirExists(Yol) or DelTree(Yol, True, True, True);
    if Result then exit;
    Sleep(250);
  end;
  Log('silinemedi: ' + Yol);
end;

// GeciciCikar dosyayı {tmp}'ye bir kez çıkarır. Az önce çalıştırılan dosya hâlâ tutuluyor olabilir: üstüne yeniden
// çıkarmak "dosya kullanılıyor" hatasıyla kurulumu yarıda bırakıyordu (20.12.2026).
function GeciciCikar(Ad: String): Boolean;
var
  I: Integer;
begin
  for I := 1 to 40 do begin
    Result := Cikanlar.IndexOf(Ad) >= 0;
    if Result then exit;
    try
      ExtractTemporaryFile(Ad);
      Cikanlar.Add(Ad);
    except
      Log(Format('%s çıkarılamadı: %s', [Ad, GetExceptionMessage]));
      Sleep(250);
    end;
  end;
  Result := Cikanlar.IndexOf(Ad) >= 0;
end;

// ---- kurulum öncesi ----

procedure CurPageChanged(Sayfa: Integer);
begin
  if Sayfa = wpWelcome then begin
    WizardForm.NextButton.Caption := SetupMessage(msgButtonInstall);
    WizardForm.ActiveControl := WizardForm.NextButton;
  end;
  if (Sayfa = wpFinished) and not SahipOlarakAcilir then WizardForm.FinishedLabel.Caption := CustomMessage('BaslattanAc');
end;

function SahibiBul: Boolean;
var
  Kod: Integer;
  C: TExecOutput;
begin
  if Sahip = '' then begin
    if GeciciCikar('aralik.exe') and ExecAndCaptureOutput(ExpandConstant('{tmp}\aralik.exe'), 'oturum-sid', '', SW_HIDE, ewWaitUntilTerminated, Kod, C) and (Kod = 0) and (GetArrayLength(C.StdOut) > 0) then
      Sahip := Trim(C.StdOut[0]);
    if Pos('S-1-', Sahip) <> 1 then Sahip := '';
    Log('oturumun sahibi: ' + Sahip);
  end;
  Result := Sahip <> '';
end;

// Sahibin kendi masaüstü: ortak masaüstündeki simgeyi silmek her seferinde yönetici onayı isterdi.
// "User Shell Folders" asıl kayıttır (masaüstü OneDrive'a taşınmış olabilir); "Shell Folders" geri kalabiliyor.
function SahipMasaustu(P: String): String;
var
  Anahtar, Profil: String;
begin
  Result := '';
  if Sahip = '' then exit;
  Anahtar := Sahip + '\Software\Microsoft\Windows\CurrentVersion\Explorer\';
  if RegQueryStringValue(HKU, Anahtar + 'User Shell Folders', 'Desktop', Result)
    and RegQueryStringValue(HKLM64, 'SOFTWARE\Microsoft\Windows NT\CurrentVersion\ProfileList\' + Sahip, 'ProfileImagePath', Profil) then
    StringChangeEx(Result, '%USERPROFILE%', Profil, True);
  if (Result = '') or (Pos('%', Result) > 0) then begin
    Result := '';
    RegQueryStringValue(HKU, Anahtar + 'Shell Folders', 'Desktop', Result);
  end;
  Result := RemoveBackslashUnlessRoot(Result);
end;

function MasaustuVar: Boolean;
begin
  Result := (SahipMasaustu('') <> '') and FileExists(SahipMasaustu('') + '\Aralık.lnk');
end;

function MasaustuIstendi: Boolean;
begin
  Result := MasaustuKutusu.Checked and (SahipMasaustu('') <> '');
end;

procedure InitializeWizard;
begin
  Cikanlar := TStringList.Create;
  Indirme := CreateDownloadPage(CustomMessage('WebView'), CustomMessage('WebViewIn'), nil);
  Bekleme := CreateOutputMarqueeProgressPage(CustomMessage('WebView'), CustomMessage('WebViewKur'));

  MasaustuKutusu := TNewCheckBox.Create(WizardForm);
  MasaustuKutusu.Parent := WizardForm.WelcomePage;
  MasaustuKutusu.Left := WizardForm.WelcomeLabel2.Left;
  MasaustuKutusu.Width := WizardForm.WelcomeLabel2.Width;
  MasaustuKutusu.Height := ScaleY(21);
  MasaustuKutusu.Top := WizardForm.WelcomePage.ClientHeight - ScaleY(40);
  MasaustuKutusu.Anchors := [akLeft, akRight, akBottom];
  MasaustuKutusu.Caption := CustomMessage('Masaustu');
  WizardForm.WelcomeLabel2.Height := MasaustuKutusu.Top - WizardForm.WelcomeLabel2.Top - ScaleY(8);
  SahibiBul;
  MasaustuKutusu.Checked := MasaustuVar; // güncellemede önceki seçim
end;

// RakipAraclar çalışan başka engel aşma araçlarının adlarıdır.
function RakipAraclar: String;
var
  Bul, Wmi, Liste: Variant;
  I: Integer;
  Ad: String;
begin
  Result := '';
  try
    Bul := CreateOleObject('WbemScripting.SWbemLocator');
    Wmi := Bul.ConnectServer('.', 'root\CIMV2');
    Liste := Wmi.ExecQuery('SELECT Name FROM Win32_Process WHERE Name="goodbyedpi.exe" OR Name="winws.exe" OR Name="winws2.exe" OR Name="ciadpi.exe" OR Name="byedpi.exe" OR Name="spoofdpi.exe"');
    for I := 0 to Liste.Count - 1 do begin
      Ad := Liste.ItemIndex(I).Name;
      if CompareText(Ad, 'goodbyedpi.exe') = 0 then Ad := 'GoodbyeDPI'
      else if Pos('winws', Lowercase(Ad)) = 1 then Ad := 'zapret'
      else if CompareText(Ad, 'spoofdpi.exe') = 0 then Ad := 'SpoofDPI'
      else Ad := 'ByeDPI';
      if Pos(Ad, Result) = 0 then begin
        if Result <> '' then Result := Result + ', ';
        Result := Result + Ad;
      end;
    end;
  except
    Log('çalışan programlara bakılamadı: ' + GetExceptionMessage);
  end;
end;

function WebViewVar: Boolean;
var
  S: String;
begin
  Result := (RegQueryStringValue(HKLM32, 'SOFTWARE\Microsoft\EdgeUpdate\Clients\' + WEBVIEW, 'pv', S) and (S <> '') and (S <> '0.0.0.0'))
    or (RegQueryStringValue(HKU, Sahip + '\Software\Microsoft\EdgeUpdate\Clients\' + WEBVIEW, 'pv', S) and (S <> '') and (S <> '0.0.0.0'));
end;

function WebViewDene(var Hata: String): Boolean;
var
  Kod: Integer;
begin
  Hata := '';
  Indirme.Clear;
  Indirme.Add(WEBVIEW_ADRES, 'webview2.exe', '');
  Indirme.Show;
  try
    try
      Indirme.Download;
    except
      Hata := GetExceptionMessage;
    end;
  finally
    Indirme.Hide;
  end;
  if Hata = '' then begin
    Bekleme.Show;
    Bekleme.Animate;
    try
      Exec(ExpandConstant('{tmp}\webview2.exe'), '/silent /install', '', SW_HIDE, ewWaitUntilTerminated, Kod);
    finally
      Bekleme.Hide;
    end;
    Log(Format('WebView2 kurucusu: %d', [Kod]));
    if not WebViewVar then Hata := Format('(%d)', [Kod]);
  end;
  Result := Hata = '';
end;

// Microsoft'un kurucusu indirdiği dosya bozuk çıkınca vazgeçiyor; bir kez daha denenir.
function WebViewKur: Boolean;
var
  Hata: String;
begin
  Result := WebViewVar;
  if not Result then Result := WebViewDene(Hata);
  if not Result then Result := WebViewDene(Hata);
  if not Result then SuppressibleMsgBox(FmtMessage(CustomMessage('WebViewYok'), [Hata]), mbError, MB_OK, IDOK);
end;

function NextButtonClick(Sayfa: Integer): Boolean;
var
  R: String;
begin
  Result := True;
  if Sayfa <> wpWelcome then exit;
  if not SahibiBul then begin
    SuppressibleMsgBox(CustomMessage('SahipYok'), mbError, MB_OK, IDOK);
    Result := False;
    exit;
  end;
  R := RakipAraclar;
  if R <> '' then
    if SuppressibleMsgBox(FmtMessage(CustomMessage('Rakip'), [R]), mbConfirmation, MB_YESNO, IDYES) <> IDYES then begin
      Result := False;
      exit;
    end;
  Result := WebViewKur;
end;

// Sessiz kurulumda NextButtonClick'in reddi yetmeyebilir; şartlar burada bir daha aranır.
function PrepareToInstall(var NeedsRestart: Boolean): String;
begin
  Result := '';
  if not SahibiBul then Result := CustomMessage('SahipYok')
  else if not WebViewVar then Result := FmtMessage(CustomMessage('WebViewYok'), ['']);
end;

// ---- kurulum ----

procedure Durum(Ad: String);
begin
  WizardForm.StatusLabel.Caption := CustomMessage(Ad);
  WizardForm.Update;
  Log(CustomMessage(Ad));
end;

function MotorYolu: String;
begin
  Result := ExpandConstant('"{app}\aralik-motor.exe" servis -sahip ') + Sahip;
end;

function ServisiYaz(Ilk: Boolean; Yol, Izin: String; var Sebep: String): Boolean;
var
  Kod: Integer;
begin
  if Ilk then
    Result := Sc('create {#Servis} binPath= ' + Tirnakli(Yol) + ' start= auto depend= Nsi/Tcpip DisplayName= "Aralık"', Kod)
  else
    Result := Sc('config {#Servis} binPath= ' + Tirnakli(Yol) + ' start= auto depend= Nsi/Tcpip DisplayName= "Aralık"', Kod);
  if Result then Result := Sc('description {#Servis} "Engelli siteleri açar. Durdurulursa internet normal çalışmaya devam eder."', Kod);
  // On dakikada üçüncü çökmede durmuş kalır: sanal kart olmadan internet normal çalışır.
  if Result then Result := Sc('failure {#Servis} reset= 600 actions= restart/2000/restart/10000//0', Kod);
  if Result then Result := Sc('failureflag {#Servis} 1', Kod);
  if Result then Result := Sc('sidtype {#Servis} unrestricted', Kod);
  if Result then Result := Sc('sdset {#Servis} ' + Izin, Kod);
  if not Result then Sebep := FmtMessage(CustomMessage('SServis'), [IntToStr(Kod)]);
end;

// Denetim motorun kendisine, oturumun sahibi olarak sorulur: kanal yalnız ona açıktır.
function MotorSaglam: Boolean;
var
  Kod: Integer;
begin
  Kod := -1;
  if not ExecAsOriginalUser(ExpandConstant('{app}\aralik.exe'), 'denetle', '', SW_HIDE, ewWaitUntilTerminated, Kod) then Kod := 3;
  Log(Format('denetle -> %d', [Kod]));
  // 3: motora sorulamadı, bozuk olduğuna dair iz de yok (ör. başka bir VPN açık). Servis ayakta mı, ona bakılır.
  if Kod = 3 then Result := ServisHali = CALISIYOR else Result := Kod = 0;
end;

procedure MotorKaydiniYaz;
var
  S: TArrayOfString;
  I: Integer;
begin
  if not LoadStringsFromFile(ExpandConstant('{commonappdata}\Aralik\motor.log'), S) then exit;
  I := GetArrayLength(S) - 12;
  if I < 0 then I := 0;
  while I < GetArrayLength(S) do begin
    Log('motor: ' + S[I]);
    I := I + 1;
  end;
end;

function Programlar: TArrayOfString;
begin
  Result := ['aralik.exe', 'aralik-motor.exe', 'aralik-arayuz.exe'];
end;

function YenileriKoy(var Sebep: String): Boolean;
var
  P: TArrayOfString;
  I: Integer;
  Yol: String;
begin
  Result := ForceDirectories(ExpandConstant('{app}'));
  P := Programlar;
  for I := 0 to GetArrayLength(P) - 1 do begin
    Yol := ExpandConstant('{app}\') + P[I];
    if Result then begin
      Sebep := FmtMessage(CustomMessage('SDosya'), [P[I]]);
      Sil(Yol + '.eski');
      Result := GeciciCikar(P[I]);
      if Result and FileExists(Yol) then Result := Tasi(Yol, Yol + '.eski');
      if Result then Result := Kopyala(ExpandConstant('{tmp}\') + P[I], Yol);
    end;
  end;
  if Result then Sebep := '';
end;

// EskileriKoy yarım kalmış olabilecek yerleştirmeyi geri alır.
procedure EskileriKoy;
var
  P: TArrayOfString;
  I: Integer;
  Yol: String;
begin
  P := Programlar;
  for I := 0 to GetArrayLength(P) - 1 do begin
    Yol := ExpandConstant('{app}\') + P[I];
    if FileExists(Yol + '.eski') then begin
      Sil(Yol);
      Tasi(Yol + '.eski', Yol);
    end;
  end;
end;

procedure IlkKurulumuSil;
var
  P: TArrayOfString;
  I, Kod: Integer;
begin
  ServisiDurdur;
  if ServisHali <> SERVIS_YOK then Sc('delete {#Servis}', Kod);
  HalBekle(SERVIS_YOK, 10);
  P := Programlar;
  for I := 0 to GetArrayLength(P) - 1 do Sil(ExpandConstant('{app}\') + P[I]);
  RemoveDir(ExpandConstant('{app}'));
  if not VeriVardi then AgacSil(ExpandConstant('{commonappdata}\Aralik'));
end;

procedure EskileriSil;
var
  P: TArrayOfString;
  I: Integer;
begin
  P := Programlar;
  for I := 0 to GetArrayLength(P) - 1 do Sil(ExpandConstant('{app}\') + P[I] + '.eski');
end;

// Güncellemede Inno kısayolları ve açılış kaydını yeniden yazar, yarıda kalırsa eskisine dönmez, siler. Eskileri
// KayitlariSakla saklar, KayitlariKoy geri koyar.
procedure KayitlariSakla;
begin
  RegQueryStringValue(HKU, Sahip + '\{#CalistirAnahtari}', '{#AcilisAdi}', EskiAcilis);
  CopyFile(ExpandConstant('{commonprograms}\Aralık.lnk'), ExpandConstant('{tmp}\baslat.lnk'), False);
  if MasaustuVar then CopyFile(SahipMasaustu('') + '\Aralık.lnk', ExpandConstant('{tmp}\masaustu.lnk'), False);
end;

procedure KayitlariKoy;
begin
  if EskiAcilis <> '' then RegWriteStringValue(HKU, Sahip + '\{#CalistirAnahtari}', '{#AcilisAdi}', EskiAcilis);
  if FileExists(ExpandConstant('{tmp}\baslat.lnk')) then Kopyala(ExpandConstant('{tmp}\baslat.lnk'), ExpandConstant('{commonprograms}\Aralık.lnk'));
  if FileExists(ExpandConstant('{tmp}\masaustu.lnk')) then Kopyala(ExpandConstant('{tmp}\masaustu.lnk'), SahipMasaustu('') + '\Aralık.lnk');
end;

// GeriAl ilk kurulumda konan her şeyi siler, güncellemede eski sürümü geri koyup başlatır ve sebebi söyler.
procedure GeriAl(Sebep: String);
var
  Kod: Integer;
  Geri: Boolean;
  Mesaj: String;
begin
  Log('tutmadı: ' + Sebep);
  MotorKaydiniYaz;
  if Ilk then begin
    IlkKurulumuSil;
    Mesaj := CustomMessage('TutmadiIlk');
  end else begin
    ServisiDurdur;
    EskileriKoy;
    KayitlariKoy;
    if EskiYol <> '' then Sc('config {#Servis} binPath= ' + Tirnakli(EskiYol), Kod);
    if EskiIzin <> '' then Sc('sdset {#Servis} ' + EskiIzin, Kod);
    Sc('start {#Servis}', Kod);
    Geri := HalBekle(CALISIYOR, 20);
    if Geri then Mesaj := CustomMessage('TutmadiGuncel') else Mesaj := CustomMessage('TutmadiGeriYok');
    if ArayuzAcikti then ArayuzuGeriAc;
  end;
  SuppressibleMsgBox(Mesaj + #13#10#13#10 + FmtMessage(CustomMessage('Sebep'), [Sebep, ExpandConstant('{log}')]), mbError, MB_OK, IDOK);
end;

function Kur: Boolean;
var
  Kod, I: Integer;
  Sebep: String;
  C: TExecOutput;
begin
  Sebep := '';
  Ilk := ServisHali = SERVIS_YOK;
  VeriVardi := DirExists(ExpandConstant('{commonappdata}\Aralik'));
  if not Ilk then begin
    RegQueryStringValue(HKLM, 'SYSTEM\CurrentControlSet\Services\{#Servis}', 'ImagePath', EskiYol);
    if ExecAndCaptureOutput(ExpandConstant('{sys}\sc.exe'), 'sdshow {#Servis}', '', SW_HIDE, ewWaitUntilTerminated, Kod, C) then
      for I := 0 to GetArrayLength(C.StdOut) - 1 do
        if Pos('D:', C.StdOut[I]) = 1 then EskiIzin := Trim(C.StdOut[I]);
    Log('eski servis: ' + EskiYol + ' ' + EskiIzin);
    KayitlariSakla;
  end;

  Durum('DurumKapat');
  GeciciCikar('aralik-arayuz.exe');
  ArayuzAcikti := ArayuzuKapat(ExpandConstant('{tmp}\aralik-arayuz.exe'));
  Result := ServisiDurdur;
  if not Result then Sebep := CustomMessage('SDurmadi');
  if Result then begin
    Durum('DurumKoy');
    Result := YenileriKoy(Sebep);
  end;
  if Result then begin
    Durum('DurumBaslat');
    Result := ServisiYaz(Ilk, MotorYolu, SERVIS_IZNI + '(A;;RPWPLCRC;;;' + Sahip + ')', Sebep);
  end;
  if Result then begin
    Sc('start {#Servis}', Kod);
    Result := HalBekle(CALISIYOR, 20);
    if not Result then Sebep := CustomMessage('SBaslamadi');
  end;
  if Result then begin
    Durum('DurumDenetle');
    Result := MotorSaglam;
    if not Result then Sebep := CustomMessage('SDenetim');
  end;

  if Result then exit;
  Durum('DurumGeri');
  GeriAl(Sebep);
end;

procedure CurStepChanged(Adim: TSetupStep);
begin
  if Adim = ssInstall then begin
    if not Kur then Abort;
    KurBitti := True;
    if not MasaustuKutusu.Checked and MasaustuVar then DeleteFile(SahipMasaustu('') + '\Aralık.lnk');
  end else if Adim = ssPostInstall then begin
    KurBitti := False;
    EskileriSil;
    if WizardSilent and ArayuzAcikti then ArayuzuGeriAc;
  end;
end;

// Inno yarıda kalan kendi adımlarını geri alır ama Kur'un koyduğu servisi ve programları bilmez.
procedure DeinitializeSetup;
begin
  if KurBitti then GeriAl(CustomMessage('SYarida'));
end;

// ---- kaldırma ----

// Servisin komutundaki "-sahip <SID>".
function ServisinSahibi: String;
var
  S: String;
  I: Integer;
begin
  Result := '';
  if not RegQueryStringValue(HKLM, 'SYSTEM\CurrentControlSet\Services\{#Servis}', 'ImagePath', S) then exit;
  I := Pos('-sahip ', S);
  if I > 0 then Result := Trim(Copy(S, I + 7, Length(S)));
  if Pos('S-1-', Result) <> 1 then Result := '';
end;

function KullaniciKlasoru(Ad: String): String;
begin
  Result := '';
  if KaldirilanSahip <> '' then
    RegQueryStringValue(HKU, KaldirilanSahip + '\Software\Microsoft\Windows\CurrentVersion\Explorer\Shell Folders', Ad, Result);
end;

procedure VerileriSil;
var
  Yerel, Gezgin: String;
begin
  Yerel := KullaniciKlasoru('Local AppData');
  if Yerel <> '' then begin
    AgacSil(Yerel + '\Aralik\arayuz'); // panelin tarayıcı verisi; yanındaki dosyalara dokunulmaz
    RemoveDir(Yerel + '\Aralik');      // yalnız boşsa silinir
  end;
  if not VeriSilinsin then exit;
  Gezgin := KullaniciKlasoru('AppData');
  if Gezgin <> '' then begin
    Sil(Gezgin + '\Aralik\arayuz.json');
    RemoveDir(Gezgin + '\Aralik');
  end;
  AgacSil(ExpandConstant('{commonappdata}\Aralik'));
end;

// Inno'nun "emin misiniz" sorusundan önce çalışır: orada "Hayır" denirse hiçbir şey değişmemiştir. Sonrasında sorulursa
// ilerleme penceresi odağı alıyor ve soru klavyeyle cevaplanamıyor.
function InitializeUninstall: Boolean;
begin
  Result := True;
  if UninstallSilent then
    VeriSilinsin := ExpandConstant('{param:VERISIL|0}') = '1'
  else
    VeriSilinsin := TaskDialogMsgBox(CustomMessage('VeriSoru'), CustomMessage('VeriAciklama'), mbConfirmation, MB_YESNO, [CustomMessage('VeriSakla'), CustomMessage('VeriSil')], 0) = IDNO;
end;

procedure CurUninstallStepChanged(Adim: TUninstallStep);
var
  Kod: Integer;
begin
  if Adim = usUninstall then begin
    KaldirilanSahip := ServisinSahibi;
    if not ServisiDurdur then begin
      SuppressibleMsgBox(CustomMessage('KaldirDurmadi'), mbError, MB_OK, IDOK);
      Abort;
    end;
    ArayuzuKapat(ExpandConstant('{app}\aralik-arayuz.exe'));
    if ServisHali <> SERVIS_YOK then Sc('delete {#Servis}', Kod);
    HalBekle(SERVIS_YOK, 10);
  end else if Adim = usPostUninstall then
    VerileriSil;
end;
