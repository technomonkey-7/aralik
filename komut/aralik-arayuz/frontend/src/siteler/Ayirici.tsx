import { useRef, useState } from "react";
import { useUyg } from "../durum";

const ANAHTAR = "aralik.liste";
export const EN_AZ = 260, EN_COK = 560, AYRINTI_EN_AZ = 520;

function oku(): number | null {
  try {
    const n = Number(localStorage.getItem(ANAHTAR) ?? NaN);
    return n >= EN_AZ && n <= EN_COK ? n : null;
  } catch { return null; }
}

// useListeEni Siteler listesinin elle ayarlanan genişliğidir; null ilk hali.
export function useListeEni() {
  const [en, setEn] = useState(oku);
  const yaz = (n: number | null) => {
    setEn(n);
    try { if (n === null) localStorage.removeItem(ANAHTAR); else localStorage.setItem(ANAHTAR, String(n)); } catch { /* hatırlanmaz, o kadar */ }
  };
  return [en, yaz] as const;
}

// Ayirici liste ile ayrıntı arasındaki çubuktur: sürüklenir, ok tuşlarıyla
// oynar, çift tıkla ilk genişliğe döner.
export function Ayirici({ en, yaz }: { en: number | null; yaz: (n: number | null) => void }) {
  const { m } = useUyg();
  const bas = useRef<{ x: number; en: number } | null>(null);
  const [tutuldu, setTutuldu] = useState(false);
  const olc = (c: HTMLElement) => {
    const kap = c.parentElement!;
    return { en: kap.querySelector(".lst")!.getBoundingClientRect().width, cok: Math.max(EN_AZ, Math.min(EN_COK, kap.getBoundingClientRect().width - AYRINTI_EN_AZ)) };
  };
  const koy = (c: HTMLElement, n: number) => yaz(Math.round(Math.max(EN_AZ, Math.min(olc(c).cok, n))));
  const birak = () => { bas.current = null; setTutuldu(false); };
  return (
    <div
      className={"ayirici" + (tutuldu ? " tut" : "")} role="separator" tabIndex={0} aria-orientation="vertical" aria-label={m.listeGenisligi} title={m.listeGenisligi}
      aria-valuemin={EN_AZ} aria-valuemax={EN_COK} aria-valuenow={en ?? 336}
      onPointerDown={(e) => {
        if (e.button !== 0) return;
        e.currentTarget.setPointerCapture?.(e.pointerId);
        bas.current = { x: e.clientX, en: olc(e.currentTarget).en };
        setTutuldu(true);
      }}
      onPointerMove={(e) => { if (bas.current && e.clientX !== bas.current.x) koy(e.currentTarget, bas.current.en + e.clientX - bas.current.x); }}
      onPointerUp={birak} onPointerCancel={birak} onLostPointerCapture={birak}
      onDoubleClick={() => yaz(null)}
      onKeyDown={(e) => {
        const y = e.key === "ArrowRight" ? 16 : e.key === "ArrowLeft" ? -16 : 0;
        if (!y) return;
        e.preventDefault();
        koy(e.currentTarget, olc(e.currentTarget).en + y);
      }}
    />
  );
}
