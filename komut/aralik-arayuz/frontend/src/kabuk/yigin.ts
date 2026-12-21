import { useCallback, useRef, useState } from "react";

// odakla sayfa değiştikten sonra odağı taşır. Kullanıcı o arada başka bir
// yere (ör. arama kutusuna) geçtiyse dokunmaz, yazdığı harfler kaybolmasın.
export function odakla(bul: () => Element | null) {
  const once = document.activeElement;
  setTimeout(() => {
    const su = document.activeElement;
    if (su === once || su === document.body || !su) (bul() as HTMLElement | null)?.focus({ preventScroll: true });
  }, 30);
}

// useYigin bir görünümün alt sayfalarıdır: git ileri, don geri gider. Geri
// dönünce odak, gidilirken odaklı olan öğeye döner.
export function useYigin(kok = "liste") {
  const [y, setY] = useState<string[]>([kok]);
  const odaklar = useRef<(Element | null)[]>([]);
  const ust = y[y.length - 1];
  const git = useCallback((ad: string) => {
    setY((o) => (o[o.length - 1] === ad ? o : [...o, ad]));
    odaklar.current.push(document.activeElement);
    odakla(() => document.querySelector(`[data-syf="${ad}"].on .geri`));
  }, []);
  const don = useCallback((): boolean => {
    if (y.length < 2) return false;
    setY((o) => o.slice(0, -1));
    const od = odaklar.current.pop();
    odakla(() => (od?.isConnected ? od : null) ?? null);
    return true;
  }, [y.length]);
  const basa = useCallback(() => { setY([kok]); odaklar.current = []; }, [kok]);
  const sinif = (ad: string) => "syf" + (ad === ust ? " on" : y.includes(ad) ? " sol" : "");
  return { ust, git, don, basa, sinif };
}
export type Yigin = ReturnType<typeof useYigin>;
