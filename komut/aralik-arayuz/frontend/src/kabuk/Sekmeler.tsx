import { useLayoutEffect, useRef } from "react";
import { useUyg } from "../durum";

export type Sekme = "ana" | "siteler" | "ayarlar";
const SEKMELER: Sekme[] = ["ana", "siteler", "ayarlar"];

// hap seçili sekmenin altındaki zemindir: iki kenarı ayrı yaylarla gider, giden
// yöndeki kenar önden koşar (taslaktaki gibi).
function hapKur(nav: HTMLElement, pill: HTMLElement) {
  const az = typeof window.matchMedia === "function" && window.matchMedia("(prefers-reduced-motion: reduce)").matches;
  let L = 0, R = 0, vL = 0, vR = 0, tL = 0, tR = 0, kL = 600, kR = 600, raf = 0, son = 0;
  const yaz = () => { pill.style.transform = `translateX(${L}px)`; pill.style.width = Math.max(0, R - L) + "px"; };
  const adim = (z: number) => {
    const dt = Math.min(0.032, (z - son) / 1000 || 0.016); son = z;
    vL += (kL * (tL - L) - 1.64 * Math.sqrt(kL) * vL) * dt; L += vL * dt;
    vR += (kR * (tR - R) - 1.64 * Math.sqrt(kR) * vR) * dt; R += vR * dt; yaz();
    if (Math.abs(tL - L) + Math.abs(tR - R) + Math.abs(vL) + Math.abs(vR) > 0.5) raf = requestAnimationFrame(adim);
    else { L = tL; R = tR; vL = vR = 0; raf = 0; yaz(); }
  };
  return (canli: boolean) => {
    const b = nav.querySelector<HTMLElement>('[aria-selected="true"]');
    if (!b || !b.offsetWidth) return;
    const l = b.offsetLeft, r = l + b.offsetWidth, sag = l + r > L + R;
    tL = l; tR = r; kL = sag ? 260 : 900; kR = sag ? 900 : 260;
    if (!canli || az) { L = l; R = r; yaz(); return; }
    if (!raf) { son = performance.now(); raf = requestAnimationFrame(adim); }
  };
}

export function Sekmeler({ sekme, sec }: { sekme: Sekme; sec: (s: Sekme) => void }) {
  const { m } = useUyg();
  const nav = useRef<HTMLElement>(null), pill = useRef<HTMLSpanElement>(null);
  const hap = useRef<((canli: boolean) => void) | null>(null);
  const ilk = useRef(true);
  useLayoutEffect(() => {
    hap.current ??= hapKur(nav.current!, pill.current!);
    hap.current(!ilk.current);
    ilk.current = false;
  }, [sekme]);
  useLayoutEffect(() => {
    hap.current?.(false);
    void document.fonts?.ready.then(() => hap.current?.(false));
  }, [m]);
  return (
    <nav className="tabs" role="tablist" aria-label={m.bolumler} ref={nav}>
      <span className="pill" aria-hidden="true" ref={pill} />
      {SEKMELER.map((k) => (
        <button key={k} type="button" role="tab" data-to={k} aria-selected={sekme === k} onClick={() => sec(k)}>{m[k]}</button>
      ))}
    </nav>
  );
}
