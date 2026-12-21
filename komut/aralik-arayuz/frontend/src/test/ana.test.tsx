import { render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { Ekran, Hal } from "../arka";
import { durumMetni } from "../ana/Ana";
import { sutunlar } from "../ana/Sayac";
import { Uygulama } from "../App";
import { sozluk } from "../dil";
import { sahteArka, site } from "./sahteArka";

const m = sozluk.tr;
const e = (hal: Hal, ek: Partial<Ekran> = {}): Ekran => ({ hal, sayi: 0, gizliDns: true, iptv: true, yayin: 0, yayinEngelli: 0, ...ek });

test("yedi durumun yazıları", () => {
  const t = (x: Ekran) => { const d = durumMetni(x, m); return [d.buyuk, d.alt, d.anahtar, d.neden, d.yeniden, d.bildir]; };
  expect(t(e("acik", { sayi: 4 }))).toEqual(["Açık", "Engelli siteler bu aralıktan geçiyor", "Açık", "", false, false]);
  expect(t(e("aciliyor"))).toEqual(["Açılıyor", "Sanal kart ve DNS hazırlanıyor", "Açılıyor…", "", false, false]);
  expect(t(e("kapali"))).toEqual(["Kapalı", "Engelli siteler açılmaz, internet normal çalışır", "Kapalı", "", false, false]);
  expect(t(e("vpn", { vpn: "Proton VPN" }))).toEqual(["Bekliyor", "Proton VPN açık, kapanınca devam eder", "VPN bekleniyor", "", false, false]);
  expect(t(e("hata", { kod: "kart" }))).toEqual(["Açılamadı", "Engelli siteler şu an açılmıyor", "Açılamadı", "Sanal kart kurulamadı", true, true]);
  expect(t(e("ag-yok"))).toEqual(["Bekliyor", "Engelli siteler şu an açılmıyor", "İnternet yok", "İnternet bağlantısı yok, gelince devam eder", false, false]);
  expect(t(e("servis-yok"))).toEqual(["Açılamadı", "Engelli siteler şu an açılmıyor", "Açılamadı", "Aralık servisi çalışmıyor", true, false]);
  expect(t(e("izin-yok"))).toEqual(["Açılamadı", "Engelli siteler şu an açılmıyor", "Açılamadı", "Bu Windows hesabının izni yok", false, false]);
  expect(durumMetni(e("vpn"), m).alt).toBe("Başka bir VPN açık, kapanınca devam eder");
  expect(durumMetni(e("hata", { kod: "zaman-asimi" }), m).neden).toBe("Aralık 20 saniyede açılmadı");
});

async function kur(x: Ekran) {
  const a = sahteArka({ ekran: x, siteler: [site("Discord", ["discord.com"]), site("T24", ["t24.com.tr"])] });
  const r = render(<Uygulama arka={a} gorunum="panel" />);
  await waitFor(() => expect(r.container.querySelector(".pn")).toHaveAttribute("data-hal", x.hal));
  return { a, ...r };
}

test.each([
  ["kapali", "ac"], ["servis-yok", "ac"], ["acik", "kapat"], ["aciliyor", "kapat"], ["vpn", "kapat"], ["hata", "kapat"], ["ag-yok", "kapat"],
] as const)("%s iken anahtar %s", async (hal, is) => {
  const { a } = await kur(e(hal, { kod: "kart" }));
  await userEvent.click(screen.getByRole("button", { name: m.anahtar }));
  expect(a[is]).toHaveBeenCalledTimes(1);
  expect(a[is === "ac" ? "kapat" : "ac"]).not.toHaveBeenCalled();
});

test("açınca anahtar hemen 'Açılıyor'a geçer", async () => {
  const { a, container } = await kur(e("kapali"));
  a.ac.mockImplementation(() => new Promise(() => {})); // açılış sürerken
  await userEvent.click(screen.getByRole("button", { name: m.anahtar }));
  expect(container.querySelector(".pn")).toHaveAttribute("data-state", "aciliyor");
});

test("izin yokken anahtar kapalı", async () => {
  await kur(e("izin-yok"));
  expect(screen.getByRole("button", { name: m.anahtar })).toBeDisabled();
});

test("Açılamadı'da yeniden dene", async () => {
  const { a, container } = await kur(e("hata", { kod: "kart" }));
  a.ac.mockImplementation(() => new Promise(() => {}));
  await userEvent.click(screen.getByRole("button", { name: m.yenidenDene }));
  expect(a.ac).toHaveBeenCalledTimes(1);
  expect(container.querySelector(".pn")).toHaveAttribute("data-state", "aciliyor");
});

test("Açılamadı'da sorun bildir Ayarlar'daki sayfayı açar", async () => {
  const { container } = await kur(e("hata", { kod: "kart" }));
  await userEvent.click(within(container.querySelector('[data-view="ana"]') as HTMLElement).getByRole("button", { name: m.sorunBildir }));
  expect(container.querySelector('[data-view="ayarlar"]')).toHaveClass("on");
});

test("yalnız görünen yazı okunur", async () => {
  const { container } = await kur(e("kapali"));
  const gorunen = [...container.querySelectorAll(".st .swap > span:not([aria-hidden])")].map((x) => x.textContent);
  expect(gorunen).toEqual(["Kapalı", "Engelli siteler açılmaz, internet normal çalışır"]);
});

test("sayaç sütunları kendi rakam genişliğinde", () => {
  const gen = [...Array(10)].map((_, i) => 10 + i * 2);
  for (const [n, top] of [[0, 21], [9, 9], [10, 10], [21, 21], [99, 99], [100, 100]]) {
    const s = sutunlar(n, top, 0, gen);
    const r = String(n);
    const dolu = s.filter((x) => !x.bos);
    expect(dolu.map((x) => x.rakam).join("")).toBe(r);
    dolu.forEach((x) => { expect(x.genislik).toBe(gen[x.rakam]); expect(x.kayma).toBe(-40 * x.rakam); });
    s.filter((x) => x.bos).forEach((x) => expect(x.genislik).toBe(0));
    expect(s.length).toBe(Math.max(String(top).length, r.length));
  }
  // Sütun sayısı küçülmez (99→100→9 geçişinde yer değiştirmesin).
  expect(sutunlar(9, 9, 3, gen).length).toBe(3);
});

test("açma başarısız olup motor bir şey söylemezse ekran gerçek duruma döner", async () => {
  const { a, container } = await kur(e("servis-yok"));
  a.ac.mockRejectedValueOnce(new Error("servis başlatılamadı"));
  await userEvent.click(screen.getByRole("button", { name: m.anahtar }));
  await waitFor(() => expect(container.querySelector(".pn")).toHaveAttribute("data-hal", "servis-yok"));
  expect(container.querySelector(".pn")).toHaveAttribute("data-state", "hata");
});

test("kapalıyken sayaç cümlesi 0 ile çelişmez", () => {
  expect(sozluk.tr.sKapali(0)).toBe("engelli site açılıyor");
  expect(sozluk.en.sKapali(0)).toBe("blocked sites opening");
});

test("kapının iki kanadında da kol var (kapalıyken kapı olduğu anlaşılsın)", async () => {
  for (const gorunum of ["panel", "pencere"] as const) {
    const r = render(<Uygulama arka={sahteArka({ ekran: e("kapali") })} gorunum={gorunum} />);
    await waitFor(() => expect(r.container.querySelector(".door")).not.toBeNull());
    expect([...r.container.querySelectorAll(".door .leaf")].map((l) => l.querySelectorAll(".kol").length)).toEqual([1, 1]);
    r.unmount();
  }
});
