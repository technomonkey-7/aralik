import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Uygulama } from "../App";
import type { HatSonucu } from "../arka";
import { sozluk } from "../dil";
import { sahteArka, site } from "./sahteArka";

const m = sozluk.tr;

async function kur(ek: Parameters<typeof sahteArka>[0] = {}) {
  const a = sahteArka({ siteler: [site("Discord", ["discord.com"]), site("T24", ["t24.com.tr"])], ...ek });
  const r = render(<Uygulama arka={a} gorunum="panel" />);
  await userEvent.click(await screen.findByRole("tab", { name: m.ayarlar }));
  const v = r.container.querySelector('[data-view="ayarlar"]') as HTMLElement;
  return { a, v, ...r };
}

test("DNS anahtarı 'ne görür' listesini çevirir ve motora söyler", async () => {
  const { a, v } = await kur();
  await userEvent.click(within(v).getByRole("button", { name: /DNS ve gizlilik/ }));
  const s = v.querySelector('[data-syf="dns"]') as HTMLElement;
  await waitFor(() => expect(s).toHaveClass("on"));
  expect(s).toHaveAttribute("data-dns", "sifreli");
  expect(within(s).getByText(m.dnsAltSifreli)).not.toHaveAttribute("aria-hidden");
  await userEvent.click(within(s).getByRole("switch", { name: m.sifreliDns }));
  expect(a.dns).toHaveBeenCalledWith(false);
  expect(s).toHaveAttribute("data-dns", "ag");
  expect(within(s).getByText(m.dnsAltSifreli)).toHaveAttribute("aria-hidden", "true");
});

test("Kayıtlı siteler Siteler'in tam listesini açar", async () => {
  const { v, container } = await kur();
  await userEvent.click(within(v).getByRole("button", { name: /Kayıtlı siteler/ }));
  await waitFor(() => expect(container.querySelector('[data-view="siteler"]')).toHaveClass("on"));
  await waitFor(() => expect(container.querySelector('[data-syf="tum"]')).toHaveClass("on"));
});

test("tanı: site adları açık başlar ama kapatılabilir, dosya yeri söylenir", async () => {
  const { a, v } = await kur();
  await userEvent.click(within(v).getByRole("button", { name: m.sorunBildir }));
  const t = v.querySelector('[data-syf="tani"]') as HTMLElement;
  const sw = within(t).getByRole("switch", { name: m.siteAdlari });
  expect(sw).toHaveAttribute("aria-checked", "true");
  await userEvent.click(within(t).getByRole("button", { name: m.dosyayiKaydet }));
  expect(a.taniKaydet).toHaveBeenCalledWith(true);
  expect(await within(t).findByText(/Kaydedildi: C:\\Users/)).toBeInTheDocument();
  await userEvent.click(sw);
  await userEvent.click(within(t).getByRole("button", { name: m.dosyayiKaydet }));
  expect(a.taniKaydet).toHaveBeenLastCalledWith(false);
});

test("hat testi sürerken düğme bekler, sonuç engel türüne göre toplanır", async () => {
  const { a, v } = await kur();
  let bitir = (_: HatSonucu[]) => {};
  a.hatTesti.mockImplementationOnce(() => new Promise((r) => { bitir = r; }));
  await userEvent.click(within(v).getByRole("button", { name: m.sorunBildir }));
  const t = v.querySelector('[data-syf="tani"]') as HTMLElement;
  const b = within(t).getByRole("button", { name: m.hatTestBas });
  await userEvent.click(b);
  expect(b).toBeDisabled();
  expect(within(t).getByText(m.hatTestSuruyor)).toBeInTheDocument();
  act(() => bitir([
    { ad: "discord.com", tur: "dns" }, { ad: "www.roblox.com", tur: "dns" }, { ad: "pastebin.com", tur: "sni-sessiz" }, { ad: "a.test", tur: "sni-rst" },
    { ad: "www.wikipedia.org", tur: "acik" }, { ad: "b.test", tur: "bilinmiyor" }, { ad: "c.test", tur: "site-kapali" },
  ]));
  expect(await within(t).findByText(m.hatSonuc("2 DNS engeli, 2 SNI engeli, 1 engelsiz, 2 anlaşılamadı"))).toBeInTheDocument();
  expect(b).toBeEnabled();
  a.hatTesti.mockRejectedValueOnce(new Error("servis yok"));
  await userEvent.click(b);
  expect(await within(t).findByText(m.hatTestHata)).toBeInTheDocument();
});

test("Aralık kapalıyken hat testi başlatılamaz", async () => {
  const { v } = await kur({ ekran: { hal: "kapali" } });
  await userEvent.click(within(v).getByRole("button", { name: m.sorunBildir }));
  expect(within(v.querySelector('[data-syf="tani"]') as HTMLElement).getByRole("button", { name: m.hatTestBas })).toBeDisabled();
});

test("Ana'daki Sorun bildir tanı sayfasını açar", async () => {
  const a = sahteArka({ ekran: { hal: "hata", kod: "kart" } });
  const { container } = render(<Uygulama arka={a} gorunum="panel" />);
  const ana = container.querySelector('[data-view="ana"]') as HTMLElement;
  await userEvent.click(await within(ana).findByRole("button", { name: m.sorunBildir }));
  await waitFor(() => expect(container.querySelector('[data-syf="tani"]')).toHaveClass("on"));
});

test("Aralık'tan çık onay sormadan Cik çağırır", async () => {
  const { a, v } = await kur();
  await userEvent.click(within(v).getByRole("button", { name: /Aralık'tan çık/ }));
  expect(a.cik).toHaveBeenCalledTimes(1);
});

test("başlangıç, tema ve dil", async () => {
  const { a, v } = await kur({ baslangic: true });
  await userEvent.click(within(v).getByRole("button", { name: /^Genel/ }));
  const b = await within(v).findByRole("switch", { name: m.basla });
  await waitFor(() => expect(b).toHaveAttribute("aria-checked", "true"));
  await userEvent.click(b);
  expect(a.baslangicYaz).toHaveBeenCalledWith(false);
  await userEvent.click(within(v).getByRole("radio", { name: m.temaAcik }));
  expect(a.ayarYaz).toHaveBeenLastCalledWith(expect.objectContaining({ tema: "acik" }));
  await userEvent.click(within(v).getByRole("radio", { name: "English" }));
  expect(a.ayarYaz).toHaveBeenLastCalledWith(expect.objectContaining({ dil: "en" }));
  expect(await screen.findByRole("tab", { name: "Settings" })).toBeInTheDocument();
});

test("tema seçimi okla değişir", async () => {
  const { a, v } = await kur();
  const koyu = within(v).getByRole("radio", { name: m.temaKoyu });
  koyu.focus();
  await userEvent.keyboard("{ArrowRight}");
  expect(a.ayarYaz).toHaveBeenLastCalledWith(expect.objectContaining({ tema: "acik" }));
  expect(document.activeElement).toBe(within(v).getByRole("radio", { name: m.temaAcik }));
});

test("çıkış hatası söylenir", async () => {
  const a = sahteArka();
  render(<Uygulama arka={a} gorunum="panel" />);
  await screen.findByRole("tab", { name: m.ana });
  a.yayinla("cikis-hatasi", "motor 10 saniyede durmadı");
  expect(await screen.findByText(m.cikisHatasi)).toBeInTheDocument();
});

test("başlangıç ayarı bilinmiyorken anahtar açık görünmez; motor gelince okunur", async () => {
  const a = sahteArka({ ekran: { hal: "servis-yok" }, baslangic: false });
  a.baslangic.mockRejectedValue(new Error("servis yok"));
  a.haricler.mockRejectedValue(new Error("servis yok"));
  const r = render(<Uygulama arka={a} gorunum="panel" />);
  await userEvent.click(await screen.findByRole("tab", { name: m.ayarlar }));
  const b = within(r.container.querySelector('[data-view="ayarlar"]') as HTMLElement).getByRole("switch", { name: m.basla });
  expect(b).toBeDisabled();
  expect(b).toHaveAttribute("aria-checked", "false");
  a.baslangic.mockResolvedValue(false);
  a.haricler.mockResolvedValue([{ ad: "okul.example", alan: "okul.example", adlar: ["okul.example"] }]);
  act(() => a.yayinla("ekran", { hal: "kapali", sayi: 0, gizliDns: true }));
  await waitFor(() => expect(b).toBeEnabled());
  expect(b).toHaveAttribute("aria-checked", "false");
  expect(a.haricler).toHaveBeenCalled();
  await userEvent.click(b);
  expect(a.baslangicYaz).toHaveBeenCalledWith(true);
});

test("öbür pencerede değişen başlangıç ayarı burada da değişir", async () => {
  const { a, v } = await kur({ baslangic: true });
  const b = within(v).getByRole("switch", { name: m.basla });
  await waitFor(() => expect(b).toHaveAttribute("aria-checked", "true"));
  a.baslangic.mockResolvedValue(false);
  act(() => a.yayinla("siteler"));
  await waitFor(() => expect(b).toHaveAttribute("aria-checked", "false"));
});
