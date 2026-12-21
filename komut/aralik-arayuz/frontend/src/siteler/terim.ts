import type { Haric, Site, TaniSonuc } from "../arka";
import type { Metin } from "../dil";

// temizle yapıştırılan adresi ekranda gösterilecek ada çevirir: şema, www.,
// yol ve kapı atılır. Büyük I ve İ "i" olur (Türkçe küçültme ı yapmasın).
export function temizle(v: string): string {
  return v.trim().replace(/[İI]/g, "i").toLocaleLowerCase("tr")
    .replace(/^[a-z][a-z0-9+.-]*:\/\//, "").replace(/^www\./, "").replace(/[/?#:].*$/, "").replace(/\.$/, "");
}

// sorguAdi motora gidecek addır (Türkçe harfler punycode); site adresi değilse null.
export function sorguAdi(gorunen: string): string | null {
  if (!gorunen || /\s/.test(gorunen)) return null;
  let h: string;
  try { h = new URL("http://" + gorunen).hostname; } catch { return null; }
  return /^([a-z0-9-]+\.)+(xn--[a-z0-9-]+|[a-z]{2,})$/.test(h) ? h : null;
}

const altinda = (ad: string, alan: string) => ad === alan || ad.endsWith("." + alan);

// siteBul adı kapsayan kayıtlı siteyi bulur. Kayıt kendi alt adlarını kapsar, üstünü
// kapsamaz: sites.google.com kayıtlıyken google.com hâlâ kontrol edilebilir.
export function siteBul(siteler: Site[], ad: string): Site | undefined {
  return siteler.find((s) => s.adlar.some((x) => altinda(ad, x.replace(/^www\./, ""))));
}

export function haricBul(haricler: Haric[], ad: string): Haric | undefined {
  return haricler.find((h) => h.adlar.some((x) => altinda(ad, x)));
}

export interface YolBilgisi { ad: string; cozum: string; tek: string; tur: "bol" | "dns" | "ip" | "kardes" | "tunel" }

// yolBilgisi motorun yöntem kimliğini ("bol:2;h=diger-ip") terime çevirir.
export function yolBilgisi(kimlik: string | undefined, m: Metin): YolBilgisi {
  const p = (kimlik || "dogrudan").split(";");
  const bul = (on: string) => p.find((x) => x === on || x.startsWith(on + ":") || x.startsWith(on + "="));
  const kesim = bul("bol") ?? bul("sni"), kayit = bul("kayit");
  const turler: YolBilgisi["tur"][] = [];
  if (bul("h") === "h=diger-ip") turler.push("ip");
  if (bul("kardes") || bul("h") === "h=kardes") turler.push("kardes");
  if (bul("tunel") || bul("t") === "t=tunel") turler.push("tunel");
  if (kesim || kayit) turler.push("bol");
  if (!turler.length) turler.push("dns");
  const teknik = turler.map((t) => {
    if (t !== "bol") return m.yollar[t].tek;
    if (kesim) return m.bolTek(kesim.slice(kesim.indexOf(":") + 1).split(",").map(Number));
    return m.kayitTek(Number(kayit!.split(":")[1]));
  });
  return {
    tur: turler[0],
    ad: turler.map((t) => m.yollar[t].ad).join(" + "),
    cozum: turler.map((t) => m.yollar[t].cozum).join(" "),
    tek: teknik.join(" · "),
  };
}

export function engelBilgisi(tur: string | undefined, m: Metin) {
  return m.engeller[tur ?? ""] ?? m.engeller.bilinmiyor;
}

export interface Mesaj { bas: string; metin: string; goster?: boolean }

// kontrolMetni motorun kontrol sonucunun yazısıdır (belge bölüm 5).
export function kontrolMetni(t: TaniSonuc, m: Metin): Mesaj {
  const e = engelBilgisi(t.tur, m);
  switch (t.sonuc) {
    case "acildi": return { bas: m.acildi(t.ad), metin: m.acildiAlt(e.ad, yolBilgisi(t.yontem, m).ad), goster: true };
    case "engelsiz": return { bas: m.engelsiz(t.ad), metin: m.engelsizAlt };
    case "acilamadi": return { bas: m.acilamadi(t.ad), metin: e.ad + "." + (t.tur === "ip" ? " " + m.ipTunel : "") };
    case "kapali": return { bas: m.kapaliSite(t.ad), metin: m.kapaliSiteAlt };
  }
  return { bas: m.bilinmiyor, metin: m.bilinmiyorAlt };
}

// zamanYaz "bugün 14:02", "dün 21:15" ya da tarih.
export function zamanYaz(iso: string | undefined, m: Metin, dil: string): string {
  if (!iso) return "";
  const z = new Date(iso);
  const saat = z.toLocaleTimeString(dil, { hour: "2-digit", minute: "2-digit" });
  const gun = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime();
  const fark = Math.round((gun(new Date()) - gun(z)) / 864e5);
  if (fark === 0) return `${m.bugun} ${saat}`;
  if (fark === 1) return `${m.dun} ${saat}`;
  return `${z.toLocaleDateString(dil)} ${saat}`;
}
