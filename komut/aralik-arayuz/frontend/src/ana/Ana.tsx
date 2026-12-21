import type { Ekran } from "../arka";
import type { Metin } from "../dil";
import { useUyg } from "../durum";
import { Guc } from "../kabuk/ikon";
import { Sayac } from "./Sayac";
import { sonKullanilan } from "../siteler/Siteler";

type Sinif = "a" | "y" | "k" | "v" | "h";
export interface DurumMetni { sinif: Sinif; buyuk: string; alt: string; anahtar: string; neden: string; yeniden: boolean; bildir: boolean }

function hataNedeni(kod: string | undefined, m: Metin): string {
  switch (kod) {
    case "kart": return m.hKart;
    case "kart-yenileniyor": return m.hKartYenile;
    case "vpn-yoklama": return m.hVpnYoklama;
    case "zaman-asimi": return m.hZaman;
  }
  return m.hBilinmeyen;
}

// durumMetni ekran durumunun yazılarıdır (belge bölüm 4).
export function durumMetni(e: Ekran | null, m: Metin): DurumMetni {
  const d = (sinif: Sinif, buyuk: string, alt: string, anahtar: string, neden = "", yeniden = false, bildir = false): DurumMetni => ({ sinif, buyuk, alt, anahtar, neden, yeniden, bildir });
  switch (e?.hal) {
    case "acik": return d("a", m.bAcik, m.aAcik, m.lAcik);
    case "aciliyor": return d("y", m.bAciliyor, m.aAciliyor, m.lAciliyor);
    case "vpn": return d("v", m.bBekliyor, m.aVpn(e.vpn || m.baskaVpn), m.lVpn);
    case "hata": return d("h", m.bAcilamadi, m.aHata, m.lHata, hataNedeni(e.kod, m), true, true);
    case "ag-yok": return d("h", m.bBekliyor, m.aHata, m.lAgYok, m.aAgYok);
    case "servis-yok": return d("h", m.bAcilamadi, m.aHata, m.lHata, m.hServis, true);
    case "izin-yok": return d("h", m.bAcilamadi, m.aHata, m.lHata, m.hIzin);
  }
  return d("k", m.bKapali, m.aKapali, m.lKapali);
}

// Ana kapı, durum yazısı, büyük anahtar ve sayaçtır. bildir "Sorun bildir"
// sayfasını açar; genis tam penceredeki düzendir (sayaç sağda).
export function Ana({ bildir, sag }: { bildir: () => void; sag?: (sayac: React.ReactNode) => React.ReactNode }) {
  const { d, arka, m, ekranYaz, ekranYenile } = useUyg();
  const e = d.ekran;
  const t = durumMetni(e, m);
  const hal = e?.hal ?? "kapali";
  const ac = () => { ekranYaz({ hal: "aciliyor", kod: undefined }); void arka.ac().catch(() => {}).then(ekranYenile); };
  const kapat = () => { ekranYaz({ hal: "kapali", sayi: 0, kod: undefined }); void arka.kapat().catch(() => {}).then(ekranYenile); };
  const bas = () => (hal === "kapali" || hal === "servis-yok" ? ac() : kapat());
  // Durumun yazısı: etkin olan okunur, öbürleri yalnız geçiş içindir.
  const sabit: Record<Sinif, [string, string]> = { a: [m.bAcik, m.aAcik], y: [m.bAciliyor, m.aAciliyor], k: [m.bKapali, m.aKapali], v: [m.bBekliyor, m.aVpn(m.baskaVpn)], h: [m.bAcilamadi, m.aHata] };
  sabit[t.sinif] = [t.buyuk, t.alt];
  const gizli = (c: Sinif) => (c === t.sinif ? {} : { "aria-hidden": true });
  const swap = (i: 0 | 1) => (["a", "y", "k", "v", "h"] as Sinif[]).map((c) => (
    <span key={c} className={c} {...gizli(c)}>{sabit[c][i]}{i === 1 && c === "y" && <span className="dots"><i>.</i><i>.</i><i>.</i></span>}</span>
  ));
  const sayac = <Sayac n={e?.sayi ?? 0} siteler={sonKullanilan(d.siteler)} m={m} sinif={t.sinif} neden={t.neden} yeniden={t.yeniden} bildir={t.bildir} onYeniden={ac} onBildir={bildir} />;
  const sol = (
    <>
      <div className="door" aria-hidden="true"><span className="leaf l"><span className="kol" /></span><span className="slit" /><span className="leaf r"><span className="kol" /></span><span className="spill" /></div>
      <div className="st" aria-live="polite">
        <div className="big swap">{swap(0)}</div>
        <p className="sub swap">{swap(1)}</p>
      </div>
      <button type="button" className="bigsw" aria-label={m.anahtar} aria-pressed={hal !== "kapali"} disabled={hal === "izin-yok"} onClick={bas}>
        <span className="carry"><span className="lit" /></span>
        <span className="lb on">{m.lAcik}</span><span className="lb wait">{m.lAciliyor}</span><span className="lb vb">{m.lVpn}</span>
        <span className="lb hb">{t.sinif === "h" ? t.anahtar : m.lHata}</span><span className="lb off">{m.lKapali}</span>
        <span className="knob"><Guc /></span><span className="beam" />
      </button>
    </>
  );
  if (sag) return <div className="wana"><div>{sol}</div>{sag(sayac)}</div>;
  return <>{sol}<div style={{ paddingTop: 12 }}>{sayac}</div></>;
}
