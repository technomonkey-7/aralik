import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import type { Hal, TaniSonuc } from "../arka";
import { Uygulama } from "../App";
import { sozluk } from "../dil";
import { kontrolMetni, siteBul, sorguAdi, temizle, yolBilgisi } from "../siteler/terim";
import { sahteArka, site } from "./sahteArka";

const m = sozluk.tr;
const dk = (n: number) => new Date(Date.now() - n * 60000).toISOString();
const ORNEK = [
  site("T24", ["t24.com.tr"], { sonKullanim: dk(9) }),
  site("Discord", ["cdn.discordapp.com", "discord.com"], { sonKullanim: dk(2), yontem: "bol:2" }),
  site("Çiçek", ["cicek.example"]),
  site("Ağaç", ["agac.example"], { buAgda: false, tur: "dns", yontem: "dogrudan" }),
  site("Bitly", ["bitly.com"], { sonKullanim: dk(30) }),
  site("Roblox", ["www.roblox.com"], { sonKullanim: dk(60) }),
];

async function kur(hal: Hal = "acik") {
  const a = sahteArka({ ekran: { hal }, siteler: ORNEK, haricler: [{ ad: "okul.example", alan: "okul.example", adlar: ["okul.example"] }] });
  const r = render(<Uygulama arka={a} gorunum="panel" />);
  await userEvent.click(await screen.findByRole("tab", { name: m.siteler }));
  await waitFor(() => expect(r.container.querySelectorAll('[data-syf="liste"] .srow').length).toBeGreaterThan(0));
  const v = r.container.querySelector('[data-view="siteler"]') as HTMLElement;
  return { a, v, ...r };
}
const sonuc = (v: HTMLElement) => v.querySelector('[data-syf="liste"] .res .in')!.textContent;

test("adres temizleme", () => {
  expect(temizle("  https://www.X.com/a?b ")).toBe("x.com");
  expect(temizle("ŞİRKET.com.tr")).toBe("şirket.com.tr");
  expect(temizle("IMDB.COM:443")).toBe("imdb.com");
  expect(sorguAdi("şirket.com.tr")).toBe("xn--irket-idb.com.tr");
  expect(sorguAdi("bu bir adres değil")).toBeNull();
  expect(sorguAdi("localhost")).toBeNull();
});

test("yöntem adları terimle yazılır, tek başına 'bölme' yok", () => {
  expect(yolBilgisi("bol:1", m)).toMatchObject({ ad: "Paket bölme", tek: "TLS ClientHello, 1. bayttan iki TCP paketi" });
  expect(yolBilgisi("dogrudan", m).ad).toBe("Şifreli DNS");
  expect(yolBilgisi("bol:2;h=diger-ip", m).ad).toBe("Başka IP + Paket bölme");
  expect(yolBilgisi("kardes", m).ad).toBe("Kardeş adres");
});

test("kontrol sonucu metinleri", () => {
  const k = (t: Partial<TaniSonuc>) => { const x = kontrolMetni({ ad: "x.com", sonuc: "acildi", ...t } as TaniSonuc, m); return x.bas + " " + x.metin; };
  expect(k({ sonuc: "acildi", tur: "sni-sessiz", yontem: "bol:1" })).toBe("x.com engelliydi, artık açılıyor SNI engeli, Paket bölme ile açıldı.");
  expect(k({ sonuc: "engelsiz" })).toBe("x.com engelli değil Doğrudan açılıyor, Aralık'ın bir şey yapması gerekmiyor.");
  expect(k({ sonuc: "acilamadi", tur: "ip" })).toBe("x.com engelli ve Aralık henüz açamıyor IP engeli. Bu engel için tünel gerekir, ilk sürümde yok.");
  expect(k({ sonuc: "acilamadi", tur: "sni-rst" })).toBe("x.com engelli ve Aralık henüz açamıyor SNI engeli.");
  expect(k({ sonuc: "kapali" })).toBe("x.com cevap vermiyor Hiçbir yoldan ulaşılamadı. Site kapalı görünüyor, daha sonra yeniden deneyin.");
  expect(k({ sonuc: "bilinmiyor" })).toBe("Sebebi anlaşılamadı Yeniden deneyin.");
});

test("son kullanılan 4 site, son kullanıma göre", async () => {
  const { v } = await kur();
  const adlar = [...v.querySelectorAll('[data-syf="liste"] .srow .nm')].map((x) => x.textContent);
  expect(adlar).toEqual(["Discord", "T24", "Bitly", "Roblox"]);
});

test("zaten listede ve hariç olan adres motora sorulmaz", async () => {
  const { a, v } = await kur();
  const kutu = within(v).getByRole("textbox", { name: m.adresYer });
  await userEvent.type(kutu, "https://discord.com/channels{Enter}");
  expect(sonuc(v)).toContain("Discord zaten listede");
  await userEvent.clear(kutu);
  await userEvent.type(kutu, "www.okul.example{Enter}");
  expect(sonuc(v)).toContain("okul.example hariç tutuluyor");
  expect(a.kontrol).not.toHaveBeenCalled();
});

test("kontrol: engelliydi, açıldı; ikinci kontrol başlamaz", async () => {
  const { a, v } = await kur();
  let bitir!: (t: TaniSonuc) => void;
  a.kontrol.mockImplementation(() => new Promise((r) => { bitir = r; }));
  const kutu = within(v).getByRole("textbox", { name: m.adresYer });
  await userEvent.type(kutu, "TunnelBear.com{Enter}");
  expect(sonuc(v)).toContain("tunnelbear.com kontrol ediliyor");
  await userEvent.type(kutu, "{Enter}");
  expect(a.kontrol).toHaveBeenCalledTimes(1);
  a.siteYaz([site("TunnelBear", ["tunnelbear.com"]), ...ORNEK]);
  await act(async () => bitir({ ad: "tunnelbear.com", sonuc: "acildi", tur: "sni-sessiz", yontem: "bol:1" }));
  expect(sonuc(v)).toContain("tunnelbear.com engelliydi, artık açılıyor");
  await userEvent.click(within(v).getByRole("button", { name: m.goster }));
  await waitFor(() => expect(v.querySelector('[data-syf="ayrinti"]')).toHaveClass("on"));
  expect(v.querySelector('[data-syf="ayrinti"] .dad')!.textContent).toBe("TunnelBear");
});

test("Aralık açık değilken kontrol düğmesi kapalı", async () => {
  const { v } = await kur("kapali");
  await userEvent.type(within(v).getByRole("textbox", { name: m.adresYer }), "x.com");
  expect(within(v).getByRole("button", { name: m.kontrolEt })).toBeDisabled();
  expect(sonuc(v)).toContain(m.aralikKapaliKontrol);
});

test("tüm liste alfabetik, arama ve hepsini sil bir kez sorar", async () => {
  const { a, v } = await kur();
  await userEvent.click(within(v).getByRole("button", { name: /Tüm siteleri gör/ }));
  const tum = v.querySelector('[data-syf="tum"]') as HTMLElement;
  expect([...tum.querySelectorAll(".srow .nm")].map((x) => x.textContent)).toEqual(["Ağaç", "Bitly", "Çiçek", "Discord", "Roblox", "T24"]);
  await userEvent.type(within(tum).getByRole("textbox", { name: m.listedeAra }), "discordapp");
  expect([...tum.querySelectorAll(".srow .nm")].map((x) => x.textContent)).toEqual(["Discord"]);
  await userEvent.click(within(tum).getByRole("button", { name: m.hepsiniSil }));
  expect(tum.querySelector(".dip")!.textContent).toContain("6 site silinecek. Geri alınamaz.");
  expect(a.hepsiniSil).not.toHaveBeenCalled();
  await userEvent.click(within(tum).getByRole("button", { name: m.sil }));
  expect(a.hepsiniSil).toHaveBeenCalledTimes(1);
});

test("ayrıntı: terimler, bu ağda denenmedi, Esc gelinen satıra döner", async () => {
  const { v } = await kur();
  await userEvent.click(within(v).getByRole("button", { name: /Tüm siteleri gör/ }));
  const satir = within(v.querySelector('[data-syf="tum"]') as HTMLElement).getByRole("button", { name: /Ağaç/ });
  await userEvent.click(satir);
  const ay = v.querySelector('[data-syf="ayrinti"]') as HTMLElement;
  await waitFor(() => expect(ay).toHaveClass("on"));
  expect(ay.textContent).toContain("Neden açılmıyordu: DNS engeli");
  expect(ay.textContent).toContain("Nasıl açılıyor: Şifreli DNS");
  expect(ay.textContent).toContain(m.buAgdaDenenmedi);
  await userEvent.keyboard("{Escape}");
  await waitFor(() => expect(v.querySelector('[data-syf="tum"]')).toHaveClass("on"));
  await waitFor(() => expect(document.activeElement).toBe(satir));
});

test("hariç tutma geri alınabilir", async () => {
  const { a, v } = await kur();
  await userEvent.click(within(v).getAllByRole("button", { name: /Discord/ })[0]);
  await userEvent.click(within(v.querySelector('[data-syf="ayrinti"]') as HTMLElement).getByRole("button", { name: m.haricTut }));
  expect(a.haricTut).toHaveBeenCalledWith("cdn.discordapp.com");
  await waitFor(() => expect(sonuc(v)).toContain("Discord hariç tutuldu"));
  await userEvent.click(within(v).getByRole("button", { name: m.geriAl }));
  expect(a.haricSil).toHaveBeenCalledWith(["cdn.discordapp.com"]);
});

test("hariç tutulanlar listesi ve çıkarma", async () => {
  const { a, v } = await kur();
  await userEvent.click(within(v).getByRole("button", { name: /Hariç tutulanlar/ }));
  await userEvent.click(within(v).getByRole("button", { name: "okul.example hariç tutulanlardan çıkar" }));
  expect(a.haricSil).toHaveBeenCalledWith(["okul.example"]);
});

test("alt sayfa açılırken yazmaya başlayanın odağı alınmaz", async () => {
  const { v } = await kur();
  act(() => within(v).getByRole("button", { name: /Tüm siteleri gör/ }).click());
  const kutu = within(v.querySelector('[data-syf="tum"]') as HTMLElement).getByRole("textbox", { name: m.listedeAra });
  act(() => kutu.focus());
  await new Promise((r) => setTimeout(r, 60));
  expect(document.activeElement).toBe(kutu);
});

test("yalnız alt adı kayıtlı olan site listede sayılmaz", () => {
  const l = [site("Google Sites", ["sites.google.com"]), site("Roblox", ["www.roblox.com"]), site("T24", ["t24.com.tr"])];
  expect(siteBul(l, "google.com")).toBeUndefined();
  expect(siteBul(l, "sites.google.com")!.ad).toBe("Google Sites");
  expect(siteBul(l, "roblox.com")!.ad).toBe("Roblox");
  expect(siteBul(l, "m.t24.com.tr")!.ad).toBe("T24");
});

async function discorduHaricTut(v: HTMLElement) {
  await userEvent.click(within(v).getAllByRole("button", { name: /Discord/ })[0]);
  await userEvent.click(within(v.querySelector('[data-syf="ayrinti"]') as HTMLElement).getByRole("button", { name: m.haricTut }));
}

test("hariç tutma yarıda kalırsa liste gerçek hali gösterir", async () => {
  const { a, v } = await kur();
  a.haricTut.mockRejectedValue(new Error("servis durdu"));
  a.haricYaz([{ ad: "Discord", alan: "discord.com", adlar: ["discord.com"] }]);
  await discorduHaricTut(v);
  await waitFor(() => expect(sonuc(v)).toContain(m.islemHatasi));
  expect(v.querySelector('[data-syf="liste"]')).toHaveClass("on"); // yazı ancak burada görünür
  await userEvent.click(within(v).getByRole("button", { name: /Hariç tutulanlar/ }));
  expect(await within(v).findByRole("button", { name: "Discord hariç tutulanlardan çıkar" })).toBeInTheDocument();
});

test("yeni eklenen ad yoksa geri al düğmesi çıkmaz", async () => {
  const { a, v } = await kur();
  a.haricTut.mockResolvedValue([]);
  await discorduHaricTut(v);
  await waitFor(() => expect(sonuc(v)).toContain("Discord hariç tutuldu"));
  expect(within(v).queryByRole("button", { name: m.geriAl })).toBeNull();
});

test("geri alma olmazsa söylenir", async () => {
  const { a, v } = await kur();
  a.haricSil.mockRejectedValue(new Error("servis durdu"));
  await discorduHaricTut(v);
  await userEvent.click(await within(v).findByRole("button", { name: m.geriAl }));
  await waitFor(() => expect(sonuc(v)).toContain(m.islemHatasi));
});

// Klavyeyle: işlemden sonra basılan düğme gizlenir, odak boşa düşmemeli.
test("hariç tutunca odak 'Geri al'a, silince listeye gider", async () => {
  const { v } = await kur();
  await discorduHaricTut(v);
  await waitFor(() => expect(document.activeElement).toBe(within(v).getByRole("button", { name: m.geriAl })));
  await userEvent.keyboard("{Enter}");
  await waitFor(() => expect(document.activeElement).toBe(v.querySelector('[data-syf="liste"] .srow')));
  await new Promise((r) => setTimeout(r, 600)); // çift tıklama kilidi
  await userEvent.click(within(v).getAllByRole("button", { name: /Discord/ })[0]);
  await userEvent.click(within(v.querySelector('[data-syf="ayrinti"]') as HTMLElement).getByRole("button", { name: m.kaydiSil }));
  await waitFor(() => expect(sonuc(v)).toContain("Discord"));
  await waitFor(() => expect(document.activeElement).toBe(v.querySelector('[data-syf="liste"] .srow')));
});
