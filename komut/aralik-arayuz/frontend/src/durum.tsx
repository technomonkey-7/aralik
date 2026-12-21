import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import type { Arka, Ayar, Ekran, Haric, Site, YayinSunucu } from "./arka";
import { sozluk, type Metin } from "./dil";

export interface Durum {
  ekran: Ekran | null;
  siteler: Site[];
  haricler: Haric[];
  ayar: Ayar;
  yayinlar: YayinSunucu[];
  baslangic: boolean | null;
  cikisHatasi: string | null;
}

interface Baglam {
  d: Durum;
  arka: Arka;
  m: Metin;
  koyu: boolean;
  yenile: () => Promise<void>;
  ayarDegis: (a: Partial<Ayar>) => void;
  baslangicYaz: (acik: boolean) => void;
  ekranYaz: (p: Partial<Ekran>) => void; // basınca hemen göster; motorun olayı üstüne yazar
  ekranYenile: () => Promise<void>; // iş bitince gerçek durumu al (motor değişmediyse olay gelmez)
}

const B = createContext<Baglam | null>(null);

export function useUyg(): Baglam {
  const b = useContext(B);
  if (!b) throw new Error("Saglayici yok");
  return b;
}

const VARSAYILAN: Ayar = { tema: "sistem", dil: "tr" };

function useKoyu(tema: Ayar["tema"]): boolean {
  const mq = typeof window.matchMedia === "function" ? window.matchMedia("(prefers-color-scheme: dark)") : null;
  const [sistem, setSistem] = useState(mq ? mq.matches : true);
  useEffect(() => {
    if (!mq) return;
    setSistem(mq.matches);
    const f = (e: { matches: boolean }) => setSistem(e.matches);
    mq.addEventListener("change", f);
    return () => mq.removeEventListener("change", f);
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [tema]);
  return tema === "sistem" ? sistem : tema === "koyu";
}

// Saglayici motorun durumunu tutar ve Go'dan gelen olayları dinler.
export function Saglayici({ arka, children }: { arka: Arka; children: ReactNode }) {
  const [d, setD] = useState<Durum>({ ekran: null, siteler: [], haricler: [], yayinlar: [], ayar: VARSAYILAN, baslangic: null, cikisHatasi: null });
  const yaz = useCallback((p: Partial<Durum>) => setD((o) => ({ ...o, ...p })), []);
  // yenile motordaki kayıtları yeniden okur; okunamayan eski halinde kalır.
  const yenile = useCallback(async () => {
    const [siteler, haricler, baslangic] = await Promise.all([arka.siteler().catch(() => null), arka.haricler().catch(() => null), arka.baslangic().catch(() => null)]);
    yaz({ ...(siteler && { siteler }), ...(haricler && { haricler }), ...(baslangic !== null && { baslangic }) });
  }, [arka, yaz]);

  useEffect(() => {
    let bitti = false;
    void (async () => {
      const [ekran, ayar] = await Promise.all([arka.ekran().catch(() => null), arka.ayar().catch(() => VARSAYILAN)]);
      if (!bitti) yaz({ ekran, ayar });
    })();
    const birak = [
      arka.dinle("ekran", (v) => yaz({ ekran: v as Ekran })),
      arka.dinle("ayar", (v) => yaz({ ayar: v as Ayar })),
      arka.dinle("siteler", () => void yenile()),
      arka.dinle("cikis-hatasi", (v) => yaz({ cikisHatasi: String(v) })),
    ];
    return () => { bitti = true; birak.forEach((f) => f()); };
  }, [arka, yaz, yenile]);

  // Servis durmuşken ya da daha açılmamışken bir şey okunamaz: motor cevap vermeye başlayınca okunur.
  const hal = d.ekran?.hal;
  useEffect(() => {
    if (hal && hal !== "servis-yok" && hal !== "izin-yok") void yenile();
  }, [hal, yenile]);

  // Motor yeni bir yayın sunucusu görünce ya da engelli olduğunu öğrenince sayılar değişir.
  const iz = d.ekran ? `${d.ekran.iptv} ${d.ekran.yayin} ${d.ekran.yayinEngelli}` : "";
  useEffect(() => {
    if (iz) arka.yayinlar().then((yayinlar) => yaz({ yayinlar }), () => {});
  }, [iz, arka, yaz]);

  const koyu = useKoyu(d.ayar.tema);
  useEffect(() => {
    document.documentElement.dataset.tema = koyu ? "koyu" : "acik";
    document.documentElement.lang = d.ayar.dil;
  }, [koyu, d.ayar.dil]);

  const ayarDegis = useCallback((p: Partial<Ayar>) => {
    setD((o) => {
      const ayar = { ...o.ayar, ...p };
      void arka.ayarYaz(ayar);
      return { ...o, ayar };
    });
  }, [arka]);
  const baslangicYaz = useCallback((acik: boolean) => {
    yaz({ baslangic: acik });
    arka.baslangicYaz(acik).catch(() => yaz({ baslangic: !acik }));
  }, [arka, yaz]);

  const ekranYaz = useCallback((p: Partial<Ekran>) => setD((o) => (o.ekran ? { ...o, ekran: { ...o.ekran, ...p } } : o)), []);
  const ekranYenile = useCallback(async () => {
    const ekran = await arka.ekran().catch(() => null);
    if (ekran) yaz({ ekran });
  }, [arka, yaz]);
  const deger = useMemo(() => ({ d, arka, m: sozluk[d.ayar.dil] ?? sozluk.tr, koyu, yenile, ayarDegis, baslangicYaz, ekranYaz, ekranYenile }), [d, arka, koyu, yenile, ayarDegis, baslangicYaz, ekranYaz, ekranYenile]);
  return <B.Provider value={deger}>{children}</B.Provider>;
}
