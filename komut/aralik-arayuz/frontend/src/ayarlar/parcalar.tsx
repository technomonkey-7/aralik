import { useState, type KeyboardEvent } from "react";
import type { Ayar, Hal, HatSonucu } from "../arka";
import type { Metin } from "../dil";
import { useUyg } from "../durum";
import { engelBilgisi } from "../siteler/terim";

// Panelin ve tam pencerenin ortak ayar satırları.

// servisVar motorun ayar değiştirebilecek durumda olduğunu söyler.
export const servisVar = (hal: Hal | undefined) => hal !== undefined && hal !== "servis-yok" && hal !== "izin-yok";

export function Mini({ ad, acik, degis, belirsiz }: { ad: string; acik: boolean; degis: () => void; belirsiz?: boolean }) {
  return <button type="button" className="mini" role="switch" aria-label={ad} aria-checked={acik} disabled={belirsiz} onClick={degis} />;
}

// Secim yan yana seçeneklerdir (radyo grubu); ok tuşları da değiştirir.
export function Secim<T extends string>({ ad, secenekler, secili, sec }: { ad: string; secenekler: [T, string][]; secili: T; sec: (t: T) => void }) {
  const i = secenekler.findIndex(([k]) => k === secili);
  const tus = (e: KeyboardEvent<HTMLDivElement>) => {
    const y = { ArrowRight: 1, ArrowDown: 1, ArrowLeft: -1, ArrowUp: -1 }[e.key];
    if (!y) return;
    e.preventDefault();
    const n = (i + y + secenekler.length) % secenekler.length;
    sec(secenekler[n][0]);
    (e.currentTarget.querySelectorAll("button")[n] as HTMLElement).focus();
  };
  return (
    <div className="seg" role="radiogroup" aria-label={ad} style={{ "--k": secenekler.length, "--i": i } as React.CSSProperties} onKeyDown={tus}>
      <span className="pil" />
      {secenekler.map(([k, yazi], j) => (
        <button key={k} type="button" role="radio" aria-checked={j === i} tabIndex={j === i ? 0 : -1} onClick={() => sec(k)}>{yazi}</button>
      ))}
    </div>
  );
}

// useDns şifreli DNS anahtarıdır: basınca hemen değişir, motor söyler.
export function useDns() {
  const { d, arka, ekranYaz } = useUyg();
  const sifreli = d.ekran?.gizliDns ?? true;
  const degis = () => {
    ekranYaz({ gizliDns: !sifreli });
    arka.dns(!sifreli).catch(() => ekranYaz({ gizliDns: sifreli }));
  };
  return { sifreli, degis };
}

export function DnsSat() {
  const { m } = useUyg();
  const { sifreli, degis } = useDns();
  return (
    <div className="kume"><div className="sat"><span className="t">{m.sifreliDns}<small>{m.sifreliDnsAlt}</small></span><Mini ad={m.sifreliDns} acik={sifreli} degis={degis} /></div></div>
  );
}

// GorTablo "İnternet sağlayıcınız ne görür?" listesidir; DNS anahtarıyla değişir.
export function GorTablo() {
  const { m } = useUyg();
  const { sifreli } = useDns();
  const iki = (s: string, g: string, ss: string, gs: string) => (
    <span className="iki"><span className={"s " + ss} aria-hidden={!sifreli || undefined}>{s}</span><span className={"g " + gs} aria-hidden={sifreli || undefined}>{g}</span></span>
  );
  return (
    <>
      <div className="kume gt" aria-live="polite">
        <div className="sat"><span className="t">{m.gorAdres}</span>{iki(m.gormez, m.gorur, "yok", "var")}</div>
        <div className="sat"><span className="t">{m.gorIp}</span>{iki(m.gorur, m.gorur, "var", "var")}</div>
        <div className="sat"><span className="t">{m.gorSni}</span>{iki(m.cogu, m.cogu, "var", "var")}</div>
      </div>
      <div className="alt">
        <p className="s" aria-hidden={!sifreli || undefined}>{m.dnsAltSifreli}</p>
        <p className="g" aria-hidden={sifreli || undefined}>{m.dnsAltAg}</p>
      </div>
    </>
  );
}

export function BaslaSat() {
  const { d, m, baslangicYaz } = useUyg();
  const acik = d.baslangic ?? false;
  return (
    <div className="sat"><span className="t">{m.basla}<small>{m.baslaAlt}</small></span><Mini ad={m.basla} acik={acik} belirsiz={d.baslangic === null} degis={() => baslangicYaz(!acik)} /></div>
  );
}

export function TemaDilSat() {
  const { d, m, ayarDegis } = useUyg();
  return (
    <>
      <div className="sat"><span className="t">{m.tema}</span><Secim<Ayar["tema"]> ad={m.tema} secili={d.ayar.tema} sec={(tema) => ayarDegis({ tema })} secenekler={[["sistem", m.temaSistem], ["koyu", m.temaKoyu], ["acik", m.temaAcik]]} /></div>
      <div className="sat"><span className="t">{m.dil}</span><Secim<Ayar["dil"]> ad={m.dil} secili={d.ayar.dil} sec={(dil) => ayarDegis({ dil })} secenekler={[["tr", "Türkçe"], ["en", "English"]]} /></div>
    </>
  );
}

export function CikSat() {
  const { arka, m } = useUyg();
  return (
    <button type="button" className="sat" onClick={() => void arka.cik()}><span className="t">{m.cik}<small>{m.cikAlt}</small></span></button>
  );
}

// hatOzeti sonuçları engel türüne göre toplar: "6 DNS engeli, 2 SNI engeli, 1 engelsiz".
function hatOzeti(l: HatSonucu[], m: Metin): string {
  const sayi = new Map<string, number>();
  const son = [m.hatEngelsiz, m.hatBilinmiyor];
  for (const { tur } of l) {
    const ad = tur === "acik" ? son[0] : tur === "bilinmiyor" || tur === "site-kapali" ? son[1] : engelBilgisi(tur, m).ad;
    sayi.set(ad, (sayi.get(ad) ?? 0) + 1);
  }
  return [...sayi].sort(([a, x], [b, y]) => son.indexOf(a) - son.indexOf(b) || y - x).map(([ad, n]) => `${n} ${ad}`).join(", ");
}

// HatSat hattın engelini bilinen sitelerle dener; sonuç tanı dosyasına girer.
export function HatSat() {
  const { d, arka, m } = useUyg();
  const [suruyor, setSuruyor] = useState(false);
  const [sonuc, setSonuc] = useState("");
  const dene = async () => {
    setSuruyor(true);
    try {
      setSonuc(m.hatSonuc(hatOzeti(await arka.hatTesti(), m)));
    } catch {
      setSonuc(m.hatTestHata);
    }
    setSuruyor(false);
  };
  return (
    <div className="kume">
      <div className="sat"><span className="t">{m.hatTest}<small aria-live="polite">{suruyor ? m.hatTestSuruyor : sonuc || m.hatTestAlt}</small></span><button type="button" className="cik" disabled={suruyor || d.ekran?.hal !== "acik"} onClick={() => void dene()}>{m.hatTestBas}</button></div>
    </div>
  );
}

// useTani tanı dosyasını kaydeder; site adları istenirse çıkarılır.
export function useTani() {
  const { arka, m } = useUyg();
  const [siteler, setSiteler] = useState(true);
  const [haber, setHaber] = useState("");
  const kaydet = async () => {
    try {
      const yol = await arka.taniKaydet(siteler);
      setHaber(yol ? m.kaydedildi(yol) : "");
    } catch {
      setHaber(m.kaydedilemedi);
    }
  };
  return { siteler, setSiteler, haber, kaydet };
}

export function TaniKume({ siteler, degis, stil }: { siteler: boolean; degis: () => void; stil?: React.CSSProperties }) {
  const { m } = useUyg();
  return (
    <div className="kume" style={stil}>
      <div className="sat"><span className="t">{m.dosyayaGirenler}<small>{m.dosyayaGirenlerAlt}</small></span></div>
      <div className="sat"><span className="t">{m.siteAdlari}<small>{m.siteAdlariAlt}</small></span><Mini ad={m.siteAdlari} acik={siteler} degis={degis} /></div>
    </div>
  );
}
