import { useEffect, useState } from "react";
import type { Site } from "../arka";
import { Ana } from "../ana/Ana";
import { AyarlarGenis, ayarSayfasi, type AyarSayfasi } from "../ayarlar/AyarlarGenis";
import { useDns } from "../ayarlar/parcalar";
import { useUyg } from "../durum";
import { Ileri } from "../kabuk/ikon";
import { Marka } from "../kabuk/Marka";
import { gorunurHal } from "../kabuk/Panel";
import { Sekmeler, type Sekme } from "../kabuk/Sekmeler";
import { Ayirici, useListeEni } from "../siteler/Ayirici";
import { Ayrinti } from "../siteler/Ayrinti";
import { Dip } from "../siteler/Dip";
import { HaricListe } from "../siteler/HaricListe";
import { Kontrol } from "../siteler/Kontrol";
import { alfabetik, sonKullanilan, suz } from "../siteler/Siteler";
import { Fav, SiteSatiri } from "../siteler/SiteSatiri";
import { useSiteIslem } from "../siteler/useSiteIslem";

// Pencere tam penceredir (940×604): aynı üç sekme başlık çubuğunda. Kapatmak
// yalnız gizler; Aralık çalışmaya devam eder.
export function Pencere() {
  const { d, arka, m } = useUyg();
  const [sekme, setSekme] = useState<Sekme>("ana");
  const [secAlan, setSecAlan] = useState<string | null>(null); // Ana ve Siteler aynı seçimi paylaşır
  const [ayar, setAyar] = useState<AyarSayfasi>("genel");
  const ayarGit = (s: AyarSayfasi) => { setAyar(s); setSekme("ayarlar"); };
  // Panelden gelen yer "sekme" ya da "ayarlar:sayfa"dır.
  useEffect(() => arka.dinle("pencere-git", (v) => {
    const [s, sayfa] = String(v).split(":");
    if (ayarSayfasi(sayfa)) setAyar(sayfa);
    if (s === "ana" || s === "siteler" || s === "ayarlar") setSekme(s);
  }), [arka]);
  const buyut = (e: React.MouseEvent) => { if (!(e.target as HTMLElement).closest("button, .tabs")) arka.pencereBuyut(); };
  return (
    <div className="pn win" data-state={gorunurHal(d.ekran?.hal)} data-hal={d.ekran?.hal} data-sekme={sekme} role="dialog" aria-label={m.tamPencereEtiket}>
      {d.cikisHatasi && <div className="uyari" role="alert">{m.cikisHatasi}</div>}
      <div className="wbar" onDoubleClick={buyut}>
        <Marka />
        <Sekmeler sekme={sekme} sec={setSekme} />
        <div className="wb">
          <button type="button" title={m.paneleDon} aria-label={m.paneleDon} onClick={() => void arka.paneleDon()}><svg viewBox="0 0 12 12"><path d="M10.5 1.5 7 5M7 2v3h3M1.5 10.5 5 7M2 7h3v3" /></svg></button>
          <button type="button" aria-label={m.kucult} onClick={() => arka.pencereKucult()}><svg viewBox="0 0 12 12"><path d="M1.5 6h9" /></svg></button>
          <button type="button" aria-label={m.buyut} onClick={() => arka.pencereBuyut()}><svg viewBox="0 0 12 12"><rect x="1.8" y="1.8" width="8.4" height="8.4" rx="1" /></svg></button>
          <button type="button" className="kapat" aria-label={m.pencereyiKapat} onClick={() => arka.pencereKapat()}><svg viewBox="0 0 12 12"><path d="m2 2 8 8M10 2l-8 8" /></svg></button>
        </div>
      </div>
      <div className="views">
        <section className={"view" + (sekme === "ana" ? " on" : "")} data-view="ana"><AnaGenis git={setSekme} ayarGit={ayarGit} sec={(s) => { setSecAlan(s.alan); setSekme("siteler"); }} /></section>
        <section className={"view" + (sekme === "siteler" ? " on" : "")} data-view="siteler"><SitelerGenis secAlan={secAlan} setSecAlan={setSecAlan} /></section>
        <section className={"view" + (sekme === "ayarlar" ? " on" : "")} data-view="ayarlar"><AyarlarGenis sayfa={ayar} sec={setAyar} gorunur={sekme === "ayarlar"} /></section>
      </div>
    </div>
  );
}

function AnaGenis({ git, ayarGit, sec }: { git: (s: Sekme) => void; ayarGit: (s: AyarSayfasi) => void; sec: (s: Site) => void }) {
  const { d, m } = useUyg();
  const { sifreli } = useDns();
  return (
    <Ana
      bildir={() => ayarGit("tani")}
      sag={(sayac) => (
        <div className="wsag">
          {sayac}
          <div className="bas"><span className="sonb">{d.siteler.length ? m.sonKullanilanlar : m.henuzYok}</span><button type="button" onClick={() => git("siteler")}>{m.tumunuGorKisa}</button></div>
          <div className="srows sonl" style={{ margin: 0 }}>{sonKullanilan(d.siteler).slice(0, 8).map((s) => <SiteSatiri key={s.alan} s={s} onSec={sec} />)}</div>
          <div className="kume">
            <button type="button" className="sat" onClick={() => ayarGit("dns")}><span className="t">{m.dnsGizlilik}<small className="dnsu">{sifreli ? m.dnsUzunSifreli : m.dnsUzunAg}</small></span><span className="d dnsd">{sifreli ? m.sifreli : m.aginDns}</span><Ileri /></button>
          </div>
        </div>
      )}
    />
  );
}

function SitelerGenis({ secAlan, setSecAlan }: { secAlan: string | null; setSecAlan: (a: string | null) => void }) {
  const { d, m } = useUyg();
  const [haric, setHaric] = useState(false);
  const [en, setEn] = useListeEni();
  const sec = (s: Site) => { setSecAlan(s.alan); setHaric(false); };
  const is = useSiteIslem(sec, () => setSecAlan(null));
  const n = d.siteler.length;
  const liste = alfabetik(suz(d.siteler, is.adres));
  const secili = d.siteler.find((s) => s.alan === secAlan) ?? alfabetik(d.siteler)[0];
  const ic = haric ? "haric" : secili ? "ayrinti" : "bos";
  const cls = (ad: string, ek = "") => "ic" + ek + (ic === ad ? " on" : "");
  return (
    <div className="wsit" style={en === null ? undefined : { "--lst": en + "px" } as React.CSSProperties}>
      <div className="lst">
        <Kontrol yer={m.araYaDaKontrol} deger={is.adres} degis={is.degis} gonder={() => void is.kontrolEt()} bekle={is.bekle} mesaj={is.mesaj} />
        <div className="lh"><span className="lhs">{is.adres.trim() ? m.suzulmus(liste.length, n) : m.engelliSite(n)}</span></div>
        <div className="srows tum">
          {liste.length ? liste.map((s) => <SiteSatiri key={s.alan} s={s} yeni={s.alan === is.yeni} secili={ic === "ayrinti" && s.alan === secili?.alan} onSec={sec} />)
            : <div className="bosluk">{n ? m.listedeYokPencere : m.henuzYokUzun}</div>}
        </div>
        <div className="ft"><button type="button" onClick={() => setHaric(true)}><span>{m.haricTutulanlar}</span><span className="hsay">{d.haricler.length}</span><Ileri /></button></div>
        <Dip sil={() => void is.hepsiniSil()} />
      </div>
      <Ayirici en={en} yaz={setEn} />
      <div className="dty">
        <div className={cls("ayrinti", " ayrinti gen oynat")} data-ic="ayrinti">
          {secili && (
            <>
              <div className="dtb"><Fav s={secili} /><div><b className="dad">{secili.ad}</b><small className="dadr">{secili.adlar.join(", ")}</small></div></div>
              <Ayrinti s={secili} gen onUnut={() => void is.unut(secili)} onHaric={() => void is.haricTut(secili)} />
            </>
          )}
        </div>
        <div className={cls("haric")} data-ic="haric"><div className="dtb"><b>{m.haricTutulanlar}</b></div><HaricListe /></div>
        <div className={cls("bos")} data-ic="bos"><p className="hp" style={{ margin: "auto" }}>{m.henuzYokUzun}</p></div>
      </div>
    </div>
  );
}
