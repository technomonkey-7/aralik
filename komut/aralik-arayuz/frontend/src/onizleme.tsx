// Önizleme: ekranı Wails olmadan, örnek veriyle açar (yalnız geliştirme; programa
// girmez). Adres: /onizleme.html?gorunum=panel|pencere&hal=acik&tema=koyu&dil=tr
import { createRoot } from "react-dom/client";
import type { Arka, Ayar, Ekran, Olay, Site, TaniSonuc } from "./arka";
import { Uygulama } from "./App";
import "./uygulama.css";

const q = new URLSearchParams(location.search);
const s = (ad: string, adlar: string[], renk: string, yontem = "bol:1", tur = "sni-sessiz", dk = 0): Site => ({
  ad, alan: adlar[0], renk, adlar, yontem, tur, buAgda: true,
  dogrulandi: new Date(Date.now() - 36e5 * 3).toISOString(), sonKullanim: dk ? new Date(Date.now() - dk * 6e4).toISOString() : undefined,
});
let siteler: Site[] = [
  s("Discord", ["cdn.discordapp.com", "discord.com", "gateway.discord.gg"], "#3b5bdb", "bol:1", "sni-sessiz", 2),
  s("T24", ["t24.com.tr"], "#c8102e", "bol:2", "sni-rst", 9), s("Pinterest", ["s.pinimg.com"], "#9d174d", "dogrudan", "dns", 30),
  s("Roblox", ["www.roblox.com"], "#2e7d32", "bol:1", "sni-sessiz", 80), s("Wattpad", ["www.wattpad.com"], "#b23c0c", "h=diger-ip", "ip", 200),
  s("Pastebin", ["pastebin.com"], "#0a6f91"), s("Flickr", ["www.flickr.com"], "#1a6dc2"), s("MediaFire", ["www.mediafire.com"], "#14519a"),
  s("Google Sites", ["sites.google.com"], "#6b3fa0"), s("Proton VPN", ["protonvpn.com", "vpn-api.proton.me"], "#2a7366", "kardes", "sni-sessiz"),
  s("NordVPN", ["nordvpn.com"], "#8a6500"), s("Bitly", ["bitly.com"], "#a8412a"),
];
let haricler = [{ ad: "okul.example", alan: "okul.example", adlar: ["okul.example"] }];
let ayar: Ayar = { tema: (q.get("tema") as Ayar["tema"]) ?? "koyu", dil: (q.get("dil") as Ayar["dil"]) ?? "tr" };
let ekran: Ekran = { hal: (q.get("hal") as Ekran["hal"]) ?? "acik", kod: q.get("kod") ?? undefined, vpn: q.get("vpn") ?? "Proton VPN", sayi: 0, gizliDns: true, iptv: true, yayin: Number(q.get("yayin") ?? 1), yayinEngelli: q.get("engelli") === "0" ? 0 : Number(q.get("yayin") ?? 1), surum: "0.4.1" };
const sayili = (e: Ekran): Ekran => ({ ...e, sayi: e.hal === "acik" || e.hal === "vpn" ? siteler.length : 0 });
ekran = sayili(ekran);
const dinle = new Map<Olay, Set<(v: unknown) => void>>();
const yay = (o: Olay, v?: unknown) => dinle.get(o)?.forEach((f) => f(v));
const bekle = (ms: number) => new Promise((r) => setTimeout(r, ms));
const arka: Arka = {
  ekran: async () => ekran,
  ac: async () => { ekran = { ...ekran, hal: "aciliyor", sayi: 0 }; yay("ekran", ekran); await bekle(1200); ekran = sayili({ ...ekran, hal: "acik" }); yay("ekran", ekran); },
  kapat: async () => { ekran = { ...ekran, hal: "kapali", sayi: 0 }; yay("ekran", ekran); },
  siteler: async () => siteler,
  kontrol: async (ad): Promise<TaniSonuc> => { await bekle(1400); if (ad === "tunnelbear.com") { siteler = [s("TunnelBear", [ad], "#9d174d", "bol:1", "sni-sessiz", 0.1), ...siteler]; ekran = sayili(ekran); yay("ekran", ekran); yay("siteler"); return { ad, sonuc: "acildi", tur: "sni-sessiz", yontem: "bol:1", sure_ms: 300 }; } return { ad, sonuc: ad.includes("kapali") ? "kapali" : "engelsiz", tur: "acik" }; },
  unut: async (alan) => { siteler = siteler.filter((x) => x.alan !== alan); yay("siteler"); },
  haricTut: async (alan) => { haricler = [...haricler, { ad: alan, alan, adlar: [alan] }]; siteler = siteler.filter((x) => x.alan !== alan); yay("siteler"); return [alan]; },
  haricSil: async (a) => { haricler = haricler.filter((x) => !x.adlar.some((y) => a.includes(y))); yay("siteler"); },
  haricler: async () => haricler,
  hepsiniSil: async () => { siteler = []; yay("siteler"); },
  dns: async (x) => { ekran = { ...ekran, gizliDns: x }; yay("ekran", ekran); },
  yayinlar: async () => [...Array(ekran.yayin)].map((_, i) => ({ ad: i ? `yedek${i}.ornek-yayin.net` : "ornek-yayin.net", renk: "#0a6f91", engelli: i < ekran.yayinEngelli })),
  iptvYaz: async (x) => { ekran = { ...ekran, iptv: x }; yay("ekran", ekran); },
  baslangic: async () => true, baslangicYaz: async () => {},
  ayar: async () => ayar, ayarYaz: async (a) => { ayar = a; yay("ayar", a); },
  hatTesti: async () => { await bekle(1500); return [...["discord.com", "www.roblox.com", "pastebin.com"].map((ad) => ({ ad, tur: "dns" })), { ad: "s.pinimg.com", tur: "sni-sessiz" }, { ad: "www.wikipedia.org", tur: "acik" }]; },
  taniKaydet: async () => "C:\\Users\\kullanici\\Desktop\\aralik-tani.txt",
  tamPencere: async () => {}, paneleDon: async () => {}, paneliKapat: async () => {}, cik: async () => {},
  pencereKucult: () => {}, pencereBuyut: () => {}, pencereKapat: () => {},
  dinle: (o, f) => { if (!dinle.has(o)) dinle.set(o, new Set()); dinle.get(o)!.add(f); return () => dinle.get(o)!.delete(f); },
};
(window as unknown as { onizleme: unknown }).onizleme = { yay, arka, durum: (h: Ekran["hal"], kod?: string) => { ekran = sayili({ ...ekran, hal: h, kod }); yay("ekran", ekran); } };
if (q.get("gorunum") !== "pencere") document.body.style.width = "340px";
createRoot(document.getElementById("kok")!).render(<Uygulama arka={arka} gorunum={q.get("gorunum") === "pencere" ? "pencere" : "panel"} />);
