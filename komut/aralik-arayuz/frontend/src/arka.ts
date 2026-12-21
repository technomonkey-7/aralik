// arka Go tarafıdır (komut/aralik-arayuz/hizmet.go). Ekran bu arayüzle konuşur;
// testler sahte bir Arka verir.

export type Hal = "acik" | "aciliyor" | "kapali" | "vpn" | "hata" | "ag-yok" | "servis-yok" | "izin-yok";

export interface Ekran {
  hal: Hal;
  kod?: string; // hata'da: kart, kart-yenileniyor, vpn-yoklama, zaman-asimi
  vpn?: string;
  sayi: number;
  gizliDns: boolean;
  iptv: boolean;
  yayin: number; // tanınan IPTV sunucusu
  yayinEngelli: number;
  surum?: string;
}

export interface YayinSunucu {
  ad: string;
  renk: string;
  engelli: boolean;
}

export interface Site {
  ad: string;
  alan: string;
  renk: string;
  tur?: string;
  yontem?: string;
  adlar: string[];
  dogrulandi?: string;
  sonKullanim?: string;
  buAgda: boolean;
}

export interface Haric {
  ad: string;
  alan: string;
  adlar: string[];
}

export interface TaniSonuc {
  ad: string;
  sonuc: "acildi" | "engelsiz" | "acilamadi" | "kapali" | "bilinmiyor";
  tur?: string;
  yontem?: string;
  sure_ms?: number;
}

export interface HatSonucu {
  ad: string;
  tur: string; // motorun engel türü; "acik" engelsiz
}

export interface Ayar {
  tema: "sistem" | "koyu" | "acik";
  dil: "tr" | "en";
  pencere?: unknown;
  ilkAcilis?: boolean;
}

export type Olay = "ekran" | "siteler" | "ayar" | "git" | "pencere-git" | "cikis-hatasi";

export interface Arka {
  ekran(): Promise<Ekran>;
  ac(): Promise<void>;
  kapat(): Promise<void>;
  siteler(): Promise<Site[]>;
  kontrol(ad: string): Promise<TaniSonuc>;
  unut(alan: string): Promise<void>;
  haricTut(alan: string): Promise<string[]>;
  haricSil(adlar: string[]): Promise<void>;
  haricler(): Promise<Haric[]>;
  hepsiniSil(): Promise<void>;
  dns(sifreli: boolean): Promise<void>;
  yayinlar(): Promise<YayinSunucu[]>;
  iptvYaz(acik: boolean): Promise<void>;
  baslangic(): Promise<boolean>;
  baslangicYaz(acik: boolean): Promise<void>;
  ayar(): Promise<Ayar>;
  ayarYaz(a: Ayar): Promise<void>;
  hatTesti(): Promise<HatSonucu[]>;
  taniKaydet(siteler: boolean): Promise<string>;
  tamPencere(sekme: string): Promise<void>;
  paneleDon(): Promise<void>;
  paneliKapat(): Promise<void>;
  cik(): Promise<void>;
  pencereKucult(): void;
  pencereBuyut(): void;
  pencereKapat(): void;
  dinle(olay: Olay, f: (veri: unknown) => void): () => void;
}

// wailsArka gerçek bağlantıdır. Çalışma zamanı ilk çağrıda yüklenir: testler
// bu dosyayı içe aktarsa da Wails'e dokunmaz.
export function wailsArka(): Arka {
  const rt = import("@wailsio/runtime");
  const cagir = async <T>(ad: string, ...args: unknown[]) =>
    (await (await rt).Call.ByName("main.Hizmet." + ad, ...args)) as T;
  const bos = async (ad: string, ...args: unknown[]) => { await cagir<unknown>(ad, ...args); };
  return {
    ekran: () => cagir("Ekran"),
    ac: () => bos("Ac"),
    kapat: () => bos("Kapat"),
    siteler: async () => (await cagir<Site[] | null>("Siteler")) ?? [],
    kontrol: (ad) => cagir("Kontrol", ad),
    unut: (alan) => bos("Unut", alan),
    haricTut: async (alan) => (await cagir<string[] | null>("HaricTut", alan)) ?? [],
    haricSil: (adlar) => bos("HaricSil", adlar),
    haricler: async () => (await cagir<Haric[] | null>("Haricler")) ?? [],
    hepsiniSil: () => bos("HepsiniSil"),
    dns: (s) => bos("DNS", s),
    yayinlar: async () => (await cagir<YayinSunucu[] | null>("Yayinlar")) ?? [],
    iptvYaz: (a) => bos("IPTVYaz", a),
    baslangic: () => cagir("Baslangic"),
    baslangicYaz: (a) => bos("BaslangicYaz", a),
    ayar: () => cagir("Ayar"),
    ayarYaz: (a) => bos("AyarYaz", a),
    hatTesti: async () => (await cagir<HatSonucu[] | null>("HatTesti")) ?? [],
    taniKaydet: (s) => cagir("TaniKaydet", s),
    tamPencere: (sekme) => bos("TamPencere", sekme),
    paneleDon: () => bos("PaneleDon"),
    paneliKapat: () => bos("PaneliKapat"),
    cik: () => bos("Cik"),
    pencereKucult: () => void rt.then((r) => r.Window.Minimise()),
    pencereBuyut: () => void rt.then((r) => r.Window.ToggleMaximise()),
    pencereKapat: () => void rt.then((r) => r.Window.Close()),
    dinle: (olay, f) => {
      let birak: (() => void) | undefined, bitti = false;
      void rt.then((r) => {
        if (!bitti) birak = r.Events.On(olay, (e: { data: unknown }) => f(e.data));
      });
      return () => { bitti = true; birak?.(); };
    },
  };
}
