import { vi } from "vitest";
import type { Arka, Ayar, Ekran, Haric, HatSonucu, Olay, Site, TaniSonuc, YayinSunucu } from "../arka";

// sahteArka testlerin motorudur: her işlem bir vi.fn, olaylar elle yayınlanır.
export function sahteArka(bas: { ekran?: Partial<Ekran>; siteler?: Site[]; haricler?: Haric[]; ayar?: Partial<Ayar>; baslangic?: boolean; yayinlar?: YayinSunucu[] } = {}) {
  const dinleyiciler = new Map<Olay, Set<(v: unknown) => void>>();
  let ekran: Ekran = { hal: "acik", sayi: 0, gizliDns: true, iptv: true, yayin: bas.yayinlar?.length ?? 0, yayinEngelli: 0, ...bas.ekran };
  let yayinlar = bas.yayinlar ?? [];
  let siteler = bas.siteler ?? [];
  let haricler = bas.haricler ?? [];
  let ayar: Ayar = { tema: "koyu", dil: "tr", ...bas.ayar };
  const a = {
    ekran: vi.fn(async () => ekran),
    ac: vi.fn(async () => {}),
    kapat: vi.fn(async () => {}),
    siteler: vi.fn(async () => siteler),
    kontrol: vi.fn(async (ad: string): Promise<TaniSonuc> => ({ ad, sonuc: "engelsiz", tur: "acik" })),
    unut: vi.fn(async () => {}),
    haricTut: vi.fn(async (alan: string) => [alan]),
    haricSil: vi.fn(async () => {}),
    haricler: vi.fn(async () => haricler),
    hepsiniSil: vi.fn(async () => {}),
    dns: vi.fn(async () => {}),
    yayinlar: vi.fn(async () => yayinlar),
    iptvYaz: vi.fn(async () => {}),
    baslangic: vi.fn(async () => bas.baslangic ?? true),
    baslangicYaz: vi.fn(async () => {}),
    ayar: vi.fn(async () => ayar),
    ayarYaz: vi.fn(async (y: Ayar) => { ayar = y; }),
    hatTesti: vi.fn(async (): Promise<HatSonucu[]> => []),
    taniKaydet: vi.fn(async () => "C:\\Users\\x\\Desktop\\aralik-tani.txt"),
    tamPencere: vi.fn(async () => {}),
    paneleDon: vi.fn(async () => {}),
    paneliKapat: vi.fn(async () => {}),
    cik: vi.fn(async () => {}),
    pencereKucult: vi.fn(),
    pencereBuyut: vi.fn(),
    pencereKapat: vi.fn(),
    dinle: (olay: Olay, f: (v: unknown) => void) => {
      if (!dinleyiciler.has(olay)) dinleyiciler.set(olay, new Set());
      dinleyiciler.get(olay)!.add(f);
      return () => dinleyiciler.get(olay)!.delete(f);
    },
  } satisfies Arka;
  return Object.assign(a, {
    yayinla(olay: Olay, veri?: unknown) {
      if (olay === "ekran") ekran = veri as Ekran;
      if (olay === "ayar") ayar = veri as Ayar;
      dinleyiciler.get(olay)?.forEach((f) => f(veri));
    },
    siteYaz(s: Site[]) { siteler = s; },
    yayinYaz(y: YayinSunucu[]) { yayinlar = y; },
    haricYaz(h: Haric[]) { haricler = h; },
  });
}

export function site(ad: string, adlar: string[], ek: Partial<Site> = {}): Site {
  return { ad, alan: adlar[0], renk: "#3b5bdb", adlar, tur: "sni-sessiz", yontem: "bol:1", buAgda: true, ...ek };
}
