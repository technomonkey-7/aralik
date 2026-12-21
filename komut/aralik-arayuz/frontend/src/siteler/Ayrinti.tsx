import type { ReactNode } from "react";
import type { Site } from "../arka";
import { useUyg } from "../durum";
import { Fav } from "./SiteSatiri";
import { engelBilgisi, yolBilgisi, zamanYaz } from "./terim";

// Ayrinti sitenin şeması (normalde ne oluyor, Aralık ile ne oluyor), engelin ve
// yolun açıklaması, teknik satır ve eylemlerdir. gen: tam penceredeki ölçü.
export function Ayrinti({ s, gen, onUnut, onHaric }: { s: Site; gen?: boolean; onUnut: () => void; onHaric: () => void }) {
  const { m, d } = useUyg();
  const e = engelBilgisi(s.tur, m), y = yolBilgisi(s.yontem, m);
  const yol = (pk: ReactNode, not: string, oldu: boolean) => (
    <div className="yol"><span className="wall" />{pk}{not && <span className="not">{not}</span>}<Fav s={s} yok={!oldu} /></div>
  );
  const gecen = y.tur === "bol"
    ? <><span className="pk ilk gec" /><span className="pk kal gec">{s.adlar[0]}</span></>
    : <span className="pk kal gec" style={{ left: gen ? 206 : 107 }}>{y.tur === "dns" ? m.sifreliSoru : y.ad}</span>;
  const tek = [y.tek, s.dogrulandi && `${m.sonKontrol} ${zamanYaz(s.dogrulandi, m, d.ayar.dil)}`, !s.buAgda && m.buAgdaDenenmedi].filter(Boolean).join(" · ");
  return (
    <>
      <div className="sek" aria-hidden="true" key={s.alan}>
        <span>{m.normalde}</span>{yol(<span className="pk dur">{s.adlar[0]}</span>, e.not, false)}
        <span>{m.aralikIle}</span>{yol(gecen, "", true)}
      </div>
      <div className="acik">
        <h4><span>{m.neden}</span>{e.ad}</h4><p>{e.neden}</p>
        <h4><span>{m.nasil}</span>{y.ad}</h4><p>{y.cozum}</p>
        <p className="tek">{tek}</p>
      </div>
      <div className="eyl">
        <button type="button" onClick={onUnut}>{m.kaydiSil}</button>
        <button type="button" onClick={onHaric}>{m.haricTut}</button>
      </div>
    </>
  );
}
