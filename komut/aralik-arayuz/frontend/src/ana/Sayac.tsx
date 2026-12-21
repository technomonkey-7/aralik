import { useLayoutEffect, useRef, useState } from "react";
import type { Site } from "../arka";
import type { Metin } from "../dil";

export interface Sutun { rakam: number; bos: boolean; genislik: number; kayma: number }

// sutunlar sayacın basamak sütunlarıdır. Her basamak 40 px'lik bir şeritte
// kayar; genişliği o rakamın kendi genişliğidir (1 dar, 0 geniş). Baştaki boş
// sütunlar sıfır genişliktedir. Sütun sayısı hiç küçülmez (onceki).
export function sutunlar(n: number, top: number, onceki: number, gen: number[]): Sutun[] {
  const s = String(n), bas = Math.max(String(top).length, s.length, onceki, 1), r = s.padStart(bas, "0");
  return [...r].map((ch, i) => {
    const rakam = +ch, bos = i < bas - s.length;
    return { rakam, bos, genislik: bos ? 0 : gen[rakam], kayma: -40 * rakam };
  });
}

// olc rakam genişliklerini sayacın kendi yazı tipiyle ölçer (yanlış yazı
// tipiyle ölçmek rakamları kesiyordu).
function olc(kap: HTMLElement): number[] {
  const o = document.createElement("span");
  o.className = "od";
  o.style.cssText = "position:absolute;visibility:hidden;left:-999px";
  kap.append(o);
  const gen = [..."0123456789"].map((d) => {
    const x = document.createElement("b");
    x.textContent = d;
    x.style.cssText = "display:inline-block;font-weight:inherit";
    o.replaceChildren(x);
    return x.getBoundingClientRect().width;
  });
  o.remove();
  return gen.some((g) => g > 0) ? gen : Array(10).fill(24);
}

export function Sayac(p: { n: number; siteler: Site[]; m: Metin; neden: string; yeniden: boolean; bildir: boolean; sinif: string; onYeniden: () => void; onBildir: () => void }) {
  const { n, siteler, m } = p;
  const kap = useRef<HTMLDivElement>(null);
  const [gen, setGen] = useState<number[]>(Array(10).fill(24));
  const enCok = useRef(0);
  useLayoutEffect(() => {
    const yap = () => kap.current && setGen(olc(kap.current));
    yap();
    void document.fonts?.ready.then(yap);
  }, []);
  const top = Math.max(n, siteler.length);
  const s = sutunlar(n, top, enCok.current, gen);
  enCok.current = s.length;
  const gizli = (c: string) => (c === p.sinif ? {} : { "aria-hidden": true });
  return (
    <div className="alt2">
      <div className="count" style={{ marginTop: 0 }} ref={kap}>
        <div className="od" role="img" aria-label={String(n)}>
          {s.map((c, i) => (
            <span key={s.length - i} className={c.bos ? "bos" : undefined} style={{ transform: `translateY(${c.kayma}px)`, width: c.genislik }}>
              {[...Array(10)].map((_, d) => <i key={d}>{d}</i>)}
            </span>
          ))}
        </div>
        <div className="txt">
          <b className="swap">
            <span className="a ca" {...gizli("a")}>{top ? m.sAcik(n) : m.sBulundu(n)}</span>
            <span className="y" {...gizli("y")}>{m.sAcik(n)}</span>
            <span className="k" {...gizli("k")}>{m.sKapali(n)}</span>
            <span className="v" {...gizli("v")}>{m.sVpn(n)}</span>
          </b>
          <span className="m">{top ? m.sAlt : m.sBos}</span>
        </div>
        <div className="stack">
          {siteler.slice(0, 3).map((x) => <i key={x.alan} style={{ background: x.renk }}>{x.ad[0]?.toLocaleUpperCase("tr")}</i>)}
        </div>
      </div>
      <div className="hkart">
        <span className="t">{p.neden}{p.bildir && <button type="button" onClick={p.onBildir}>{m.sorunBildir}</button>}</span>
        {p.yeniden && <button type="button" onClick={p.onYeniden}>{m.yenidenDene}</button>}
      </div>
    </div>
  );
}
