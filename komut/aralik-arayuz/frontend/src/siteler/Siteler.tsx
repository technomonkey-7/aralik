import { useState } from "react";
import type { Site } from "../arka";
import { useUyg } from "../durum";
import { Ara, Geri, Ileri } from "../kabuk/ikon";
import type { Yigin } from "../kabuk/yigin";
import { Ayrinti } from "./Ayrinti";
import { Dip } from "./Dip";
import { HaricListe } from "./HaricListe";
import { Kontrol } from "./Kontrol";
import { SiteSatiri } from "./SiteSatiri";
import { temizle } from "./terim";
import { useSiteIslem } from "./useSiteIslem";

export const alfabetik = (l: Site[]) => [...l].sort((a, b) => a.ad.localeCompare(b.ad, "tr"));
// sonKullanilan son kullanıma, yoksa son doğrulamaya göre sıralar (yeni önce).
export const sonKullanilan = (l: Site[]) => [...l].sort((a, b) => (b.sonKullanim ?? "").localeCompare(a.sonKullanim ?? "") || (b.dogrulandi ?? "").localeCompare(a.dogrulandi ?? ""));
export const suz = (l: Site[], q: string) => {
  const a = temizle(q);
  return a ? l.filter((s) => s.ad.toLocaleLowerCase("tr").includes(a) || s.adlar.some((x) => x.includes(a))) : l;
};

// Siteler panelin Siteler sekmesidir: adres kontrolü ve son kullanılanlar,
// tüm liste, sitenin ayrıntısı ve hariç tutulanlar.
export function Siteler({ yigin }: { yigin: Yigin }) {
  const { d, m } = useUyg();
  const [secili, setSecili] = useState<Site | null>(null);
  const [ara, setAra] = useState("");
  const goster = (s: Site) => { setSecili(s); yigin.git("ayrinti"); };
  const is = useSiteIslem(goster, () => yigin.basa(), () => yigin.basa());
  const n = d.siteler.length;
  const bas = (b: string, sag?: React.ReactNode) => (
    <div className="dh"><button type="button" className="geri" aria-label={m.geri} onClick={() => yigin.don()}><Geri /></button><b>{b}</b>{sag}</div>
  );
  const liste = alfabetik(suz(d.siteler, ara));
  const adlar = secili?.adlar ?? [];
  return (
    <>
      <div className={yigin.sinif("liste")} data-syf="liste">
        <Kontrol yer={m.adresYer} deger={is.adres} degis={is.degis} gonder={() => void is.kontrolEt()} bekle={is.bekle} mesaj={is.mesaj} />
        <div className="lh b sonb">{n ? m.sonKullanilanlar : m.henuzYok}</div>
        <div className="srows kisa sonl">{sonKullanilan(d.siteler).slice(0, 4).map((s) => <SiteSatiri key={s.alan} s={s} yeni={s.alan === is.yeni} onSec={goster} />)}</div>
        <div className="ft">
          <button type="button" className="vur" onClick={() => yigin.git("tum")}><span>{m.tumunuGor}</span><span className="say">{n}</span><Ileri /></button>
          <button type="button" onClick={() => yigin.git("haric")}><span>{m.haricTutulanlar}</span><span className="hsay">{d.haricler.length}</span><Ileri /></button>
        </div>
      </div>
      <div className={yigin.sinif("tum")} data-syf="tum">
        {bas(m.tumSiteler, <span className="ad say">{n}</span>)}
        <label className="ara"><Ara /><input className="suz" type="text" autoComplete="off" spellCheck={false} placeholder={m.listedeAra} aria-label={m.listedeAra} value={ara} onChange={(e) => setAra(e.target.value)} /></label>
        <div className="srows tum">
          {liste.length ? liste.map((s) => <SiteSatiri key={s.alan} s={s} yeni={s.alan === is.yeni} onSec={goster} />) : (
            <div className="bosluk">
              {n ? (ara ? m.listedeYokKontrol : m.listedeYok) : m.henuzYokUzun}
              {n > 0 && ara && <button type="button" onClick={() => { const q = ara; setAra(""); yigin.basa(); is.setAdres(q); void is.kontrolEt(q); }}>{m.buAdresiKontrolEt}</button>}
            </div>
          )}
        </div>
        <Dip sil={() => void is.hepsiniSil()} />
      </div>
      <div className={yigin.sinif("ayrinti") + " ayrinti oynat"} data-syf="ayrinti">
        <div className="dh">
          <button type="button" className="geri" aria-label={m.geri} onClick={() => yigin.don()}><Geri /></button>
          <b className="dad">{secili?.ad}</b>
          <span className="ad dadr" title={adlar.join(", ")}>{adlar.length > 1 ? m.adresSay(adlar.length) : adlar[0]}</span>
        </div>
        {secili && <Ayrinti s={secili} onUnut={() => void is.unut(secili)} onHaric={() => void is.haricTut(secili)} />}
      </div>
      <div className={yigin.sinif("haric")} data-syf="haric">
        {bas(m.haricTutulanlar)}
        <HaricListe />
      </div>
    </>
  );
}
