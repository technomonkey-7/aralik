import { useRef, useState } from "react";
import type { Site } from "../arka";
import { useUyg } from "../durum";
import { odakla } from "../kabuk/yigin";
import type { Bildiri } from "./Kontrol";
import { haricBul, kontrolMetni, siteBul, sorguAdi, temizle, yolBilgisi } from "./terim";

// useSiteIslem kontrol, silme ve hariç tutma işlerini ve sonuç yazısını tutar;
// panel ve tam pencere aynısını kullanır. goster bir siteyi ayrıntıda açar,
// bitince işlemden sonra listeye dönmektir. olmayinca iş yapılamadığında yazının
// görüneceği yere götürür; tam pencerede yazı zaten görünür ve seçim değişmemeli:
// aynı düğmeler başka sitenin olurdu.
export function useSiteIslem(goster: (s: Site) => void, bitince: () => void, olmayinca?: () => void) {
  const { d, arka, m, yenile } = useUyg();
  const [adres, setAdres] = useState("");
  const [mesaj, setMesaj] = useState<Bildiri | null>(null);
  const [bekle, setBekle] = useState(false);
  const [yeni, setYeni] = useState<string | null>(null);
  const meşgul = useRef(false);
  const kilit = useRef(false);

  const degis = (v: string) => { setAdres(v); if (!meşgul.current) setMesaj(null); };

  const kontrolEt = async (deger = adres) => {
    if (meşgul.current) return;
    const g = temizle(deger), q = sorguAdi(g);
    if (!q) return setMesaj({ bas: m.adresDegil, metin: m.adresDegilAlt });
    const v = siteBul(d.siteler, q);
    if (v) return setMesaj({ bas: m.zatenListede(v.ad), metin: m.zatenListedeAlt(yolBilgisi(v.yontem, m).ad), dugme: { yazi: m.goster, is: () => goster(v) } });
    if (haricBul(d.haricler, q)) return setMesaj({ bas: m.haricte(g), metin: m.haricteAlt });
    if (d.ekran?.hal !== "acik") return setMesaj({ bas: m.aralikKapaliKontrol, metin: "" });
    meşgul.current = true;
    setBekle(true);
    setMesaj({ bas: m.kontrolEdiliyor(g), metin: m.kontrolEdiliyorAlt });
    try {
      const t = await arka.kontrol(q);
      const k: Bildiri = kontrolMetni({ ...t, ad: g }, m);
      if (t.sonuc === "acildi") {
        const s = siteBul(await arka.siteler(), q);
        void yenile();
        setAdres("");
        if (s) { setYeni(s.alan); k.dugme = { yazi: m.goster, is: () => goster(s) }; }
      }
      setMesaj(k);
    } catch {
      setMesaj({ bas: m.kontrolYapilamadi, metin: m.bilinmiyorAlt });
    } finally {
      meşgul.current = false;
      setBekle(false);
    }
  };

  // odagiListeye basılan düğme gizlenince ya da başka sitenin olunca odağı "Geri al"a, yoksa listeye taşır.
  const odagiListeye = () => odakla(() => document.querySelector('[data-view="siteler"] [data-syf="liste"].on, .wsit .lst')?.querySelector(".res button, .srow, .vur") ?? null);
  // olmadi işin bir kısmı yapılmış olabileceği için listeyi de yeniler; yazı listenin üstünde çıkar.
  const olmadi = async () => { await yenile(); setMesaj({ bas: m.islemHatasi, metin: "" }); if (olmayinca) { olmayinca(); odagiListeye(); } };
  // tek işlem bitip yarım saniye geçmeden ikincisini başlatmaz: bitince düğmelerin altına başka
  // site gelebilir, çift tıklamanın ikincisi ona gitmemeli.
  const tek = async (is: () => Promise<void>) => {
    if (kilit.current) return;
    kilit.current = true;
    try { await is(); } finally { setTimeout(() => { kilit.current = false; }, 500); }
  };
  const unut = (s: Site) => tek(async () => {
    try { await arka.unut(s.alan); } catch { return olmadi(); }
    await yenile(); bitince();
    setMesaj({ bas: m.kaydiSilindi(s.ad), metin: m.kaydiSilindiAlt });
    odagiListeye();
  });
  const haricTut = (s: Site) => tek(async () => {
    let eklenen: string[];
    try { eklenen = await arka.haricTut(s.alan); } catch { return olmadi(); }
    await yenile(); bitince();
    const geriAl = () => void arka.haricSil(eklenen).then(yenile).then(() => { setMesaj(null); odagiListeye(); }, olmadi);
    setMesaj({ bas: m.haricTutuldu(s.ad), metin: m.haricTutulduAlt, ...(eklenen.length > 0 && { dugme: { yazi: m.geriAl, is: geriAl } }) });
    odagiListeye();
  });
  const hepsiniSil = async () => {
    const n = d.siteler.length;
    try { await arka.hepsiniSil(); } catch { return olmadi(); }
    await yenile(); bitince();
    setMesaj({ bas: m.silindiHepsi(n), metin: m.silindiHepsiAlt });
    odagiListeye();
  };
  return { adres, setAdres, degis, mesaj, setMesaj, bekle, yeni, kontrolEt, unut, haricTut, hepsiniSil };
}
