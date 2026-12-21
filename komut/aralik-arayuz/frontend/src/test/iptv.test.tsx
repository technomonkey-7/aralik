import { act, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Uygulama } from "../App";
import { sozluk } from "../dil";
import { sahteArka } from "./sahteArka";

const m = sozluk.tr;
const T = { ad: "yayin.example", renk: "#0a6f91", engelli: true };

async function kur(ek: Parameters<typeof sahteArka>[0] = {}) {
  const a = sahteArka(ek);
  const r = render(<Uygulama arka={a} gorunum="panel" />);
  await userEvent.click(await screen.findByRole("tab", { name: m.ayarlar }));
  const v = r.container.querySelector('[data-view="ayarlar"]') as HTMLElement;
  await userEvent.click(within(v).getByRole("button", { name: /^IPTV/ }));
  const s = v.querySelector('[data-syf="iptv"]') as HTMLElement;
  await waitFor(() => expect(s).toHaveClass("on"));
  return { a, v, s, ...r };
}

test("Ayarlar'da Özellikler bölümünden açılır; anahtar motora söyler", async () => {
  const { a, v, s } = await kur({ yayinlar: [T] });
  expect(within(v).getByText(m.ozellikler)).toBeInTheDocument();
  expect(within(s).getByText("yayin.example")).toBeInTheDocument();
  expect(s.textContent).toContain(m.yayinEngelli);
  const sw = within(s).getByRole("switch", { name: m.yayinAc });
  expect(sw).toHaveAttribute("aria-checked", "true");
  await userEvent.click(sw);
  expect(a.iptvYaz).toHaveBeenCalledWith(false);
  expect(sw).toHaveAttribute("aria-checked", "false");
  expect(s.textContent).toContain(m.yayinDokunmaz);
  expect(within(v).getByRole("button", { name: /^IPTV/ }).textContent).toContain(m.kapaliKisa);
});

test("motor kabul etmezse anahtar geri döner", async () => {
  const { a, s } = await kur();
  a.iptvYaz.mockRejectedValue(new Error("servis durdu"));
  const sw = within(s).getByRole("switch", { name: m.yayinAc });
  await userEvent.click(sw);
  await waitFor(() => expect(sw).toHaveAttribute("aria-checked", "true"));
});

test("durum satırı", async () => {
  const { a, s } = await kur();
  expect(s.textContent).toContain(m.yayinYok);
  // Motor sunucuyu görünce liste kendiliğinden yenilenir.
  a.yayinYaz([{ ...T, engelli: false }]);
  act(() => a.yayinla("ekran", { hal: "acik", sayi: 0, gizliDns: true, iptv: true, yayin: 1, yayinEngelli: 0 }));
  await waitFor(() => expect(s.textContent).toContain(m.yayinTemiz));
  a.yayinYaz([T, { ...T, ad: "temiz.example", engelli: false }]);
  act(() => a.yayinla("ekran", { hal: "acik", sayi: 0, gizliDns: true, iptv: true, yayin: 2, yayinEngelli: 1 }));
  await waitFor(() => expect(s.textContent).toContain(m.yayinEngelli));
  expect(s.textContent).not.toContain("temiz.example"); // engelli varken engelsizler kalabalık eder
  act(() => a.yayinla("ekran", { hal: "kapali", sayi: 0, gizliDns: true, iptv: true, yayin: 2, yayinEngelli: 1 }));
  await waitFor(() => expect(s.textContent).toContain(m.yayinAralikKapali));
});

test("servis yokken anahtar değiştirilemez", async () => {
  const { s } = await kur({ ekran: { hal: "servis-yok", iptv: false } });
  expect(within(s).getByRole("switch", { name: m.yayinAc })).toBeDisabled();
});

test("kurulum adımları ve olmazsa listesi", async () => {
  const { s } = await kur();
  expect(within(s).getAllByRole("listitem").length).toBe(m.yayinAdimlar.length + m.yayinOlmazsa.length);
  expect(sozluk.en.yayinAdimlar.length).toBe(m.yayinAdimlar.length);
  expect(sozluk.en.yayinOlmazsa.length).toBe(m.yayinOlmazsa.length);
});

test("tam pencere IPTV sayfasından açılınca orada açılır", async () => {
  const { a } = await kur();
  await userEvent.click(screen.getByRole("button", { name: m.tamPencere }));
  expect(a.tamPencere).toHaveBeenCalledWith("ayarlar:iptv");
});
