import { useEffect, useRef, useState } from "react";
import type { Hal } from "../arka";
import { useUyg } from "../durum";
import { Ana } from "../ana/Ana";
import { Siteler } from "../siteler/Siteler";
import { Ayarlar } from "../ayarlar/Ayarlar";
import { Buyut } from "./ikon";
import { Marka } from "./Marka";
import { Sekmeler, type Sekme } from "./Sekmeler";
import { useYigin } from "./yigin";

// gorunurHal motorun halinin taslaktaki karşılığıdır (kapı, anahtar, yazılar).
export function gorunurHal(h: Hal | undefined): "acik" | "aciliyor" | "kapali" | "vpn" | "hata" {
  if (h === "acik" || h === "aciliyor" || h === "vpn" || h === "kapali") return h;
  return h ? "hata" : "kapali";
}

// Panel saatin yanındaki simgeden açılan 340 piksellik penceredir.
export function Panel() {
  const { d, arka, m } = useUyg();
  const [sekme, setSekme] = useState<Sekme>("ana");
  const sit = useYigin(), ayr = useYigin();
  const pn = useRef<HTMLDivElement>(null);

  const sec = (s: Sekme) => {
    if (s !== sekme) (s === "siteler" ? sit : s === "ayarlar" ? ayr : null)?.basa();
    setSekme(s);
  };

  useEffect(() => {
    const f = (e: KeyboardEvent) => {
      if (e.key !== "Escape") return;
      const y = sekme === "siteler" ? sit : sekme === "ayarlar" ? ayr : null;
      if (!y?.don()) void arka.paneliKapat();
    };
    document.addEventListener("keydown", f);
    return () => document.removeEventListener("keydown", f);
  }, [sekme, sit, ayr, arka]);

  useEffect(() => arka.dinle("git", (v) => {
    if (v === "ayarlar") { ayr.basa(); setSekme("ayarlar"); }
  }), [arka, ayr]);

  // Panel her gösterilişinde 10 px yukarı kayarak belirir.
  useEffect(() => {
    const f = () => {
      if (document.visibilityState !== "visible" || !pn.current) return;
      pn.current.classList.remove("giris");
      void pn.current.offsetWidth;
      pn.current.classList.add("giris");
    };
    document.addEventListener("visibilitychange", f);
    return () => document.removeEventListener("visibilitychange", f);
  }, []);

  const bildir = () => { ayr.basa(); setSekme("ayarlar"); ayr.git("tani"); };
  const sitelereGit = () => { sit.basa(); setSekme("siteler"); setTimeout(() => sit.git("tum"), 0); };

  return (
    <div className="pn giris" ref={pn} data-state={gorunurHal(d.ekran?.hal)} data-hal={d.ekran?.hal} data-sekme={sekme} role="dialog" aria-label={m.marka}>
      {d.cikisHatasi && <div className="uyari" role="alert">{m.cikisHatasi}</div>}
      <div className="top">
        <Marka />
        <button type="button" className="ibtn" title={m.tamPencereKisa} aria-label={m.tamPencere} onClick={() => void arka.tamPencere(sekme === "ayarlar" && ayr.ust !== "liste" ? "ayarlar:" + ayr.ust : sekme)}><Buyut /></button>
      </div>
      <div className="views">
        <section className={"view" + (sekme === "ana" ? " on" : "")} data-view="ana"><Ana bildir={bildir} /></section>
        <section className={"view" + (sekme === "siteler" ? " on" : "")} data-view="siteler"><Siteler yigin={sit} /></section>
        <section className={"view" + (sekme === "ayarlar" ? " on" : "")} data-view="ayarlar"><Ayarlar yigin={ayr} sitelereGit={sitelereGit} /></section>
      </div>
      <Sekmeler sekme={sekme} sec={sec} />
    </div>
  );
}
