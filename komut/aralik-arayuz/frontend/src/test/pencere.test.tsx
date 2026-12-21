import { act, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Uygulama } from "../App";
import { sozluk } from "../dil";
import { sahteArka, site } from "./sahteArka";

const m = sozluk.tr;
const dk = (n: number) => new Date(Date.now() - n * 60000).toISOString();
const ORNEK = [...Array(10)].map((_, i) => site(`Site${i}`, [`s${i}.example`], { sonKullanim: dk(10 - i) }));

async function kur(ek: Parameters<typeof sahteArka>[0] = {}) {
  const a = sahteArka({ siteler: ORNEK, haricler: [{ ad: "okul.example", alan: "okul.example", adlar: ["okul.example"] }], ...ek });
  const r = render(<Uygulama arka={a} gorunum="pencere" />);
  await waitFor(() => expect(r.container.querySelectorAll('[data-view="siteler"] .srow').length).toBeGreaterThan(0));
  const v = (ad: string) => r.container.querySelector(`[data-view="${ad}"]`) as HTMLElement;
  return { a, v, ...r };
}

test("Ana'da son 8 site ve DNS özeti", async () => {
  const { v } = await kur();
  const adlar = [...v("ana").querySelectorAll(".sonl .nm")].map((x) => x.textContent);
  expect(adlar).toEqual(["Site9", "Site8", "Site7", "Site6", "Site5", "Site4", "Site3", "Site2"]);
  expect(v("ana").textContent).toContain(m.dnsUzunSifreli);
});

test("Siteler: liste ve ayrıntı yan yana, kutu hem süzer hem kontrol eder", async () => {
  const { a, v } = await kur();
  await userEvent.click(screen.getByRole("tab", { name: m.siteler }));
  const s = v("siteler");
  expect(s.querySelector(".dty .dad")!.textContent).toBe("Site0");
  await userEvent.click(within(s).getByRole("button", { name: /Site5/ }));
  expect(s.querySelector(".dty .dad")!.textContent).toBe("Site5");
  const kutu = within(s).getByRole("textbox", { name: m.araYaDaKontrol });
  await userEvent.type(kutu, "s3");
  expect([...s.querySelectorAll(".tum .nm")].map((x) => x.textContent)).toEqual(["Site3"]);
  expect(s.querySelector(".lhs")!.textContent).toBe(m.suzulmus(1, 10));
  await userEvent.clear(kutu);
  await userEvent.type(kutu, "yeni.example{Enter}");
  expect(a.kontrol).toHaveBeenCalledWith("yeni.example");
  await waitFor(() => expect(s.querySelector(".res")!.textContent).toContain("engelli değil"));
});

test("hariç tutulanlar sağda açılır", async () => {
  const { v } = await kur();
  await userEvent.click(screen.getByRole("tab", { name: m.siteler }));
  await userEvent.click(within(v("siteler")).getByRole("button", { name: /Hariç tutulanlar/ }));
  expect(v("siteler").querySelector('[data-ic="haric"]')).toHaveClass("on");
});

test("Ayarlar: solda liste, sağda seçilen sayfa", async () => {
  const { v } = await kur();
  await userEvent.click(screen.getByRole("tab", { name: m.ayarlar }));
  const s = v("ayarlar");
  expect(within(s).getByRole("switch", { name: m.basla })).toBeInTheDocument(); // Genel ile açılır
  for (const [sayfa, anahtar] of [[/^IPTV/, m.yayinAc], [/^DNS ve gizlilik/, m.sifreliDns], [/^Sorun bildir/, m.siteAdlari]] as const) {
    const b = within(s).getByRole("button", { name: sayfa });
    await userEvent.click(b);
    expect(b).toHaveAttribute("aria-current", "true");
    expect(within(s).getAllByRole("switch").map((x) => x.getAttribute("aria-label"))).toEqual([anahtar]);
  }
  expect(within(s).getByRole("button", { name: /Aralık'tan çık/ })).toBeInTheDocument();
});

test("Ana'daki DNS özeti DNS sayfasını açar", async () => {
  const { v } = await kur();
  await userEvent.click(within(v("ana")).getByRole("button", { name: /DNS ve gizlilik/ }));
  await waitFor(() => expect(v("ayarlar")).toHaveClass("on"));
  expect(within(v("ayarlar")).getByRole("switch", { name: m.sifreliDns })).toBeInTheDocument();
});

test("Ana'daki Sorun bildir tanı sayfasını açar", async () => {
  const { v } = await kur({ ekran: { hal: "hata", kod: "kart" } });
  await userEvent.click(within(v("ana")).getByRole("button", { name: m.sorunBildir }));
  await waitFor(() => expect(v("ayarlar")).toHaveClass("on"));
  expect(within(v("ayarlar")).getByRole("switch", { name: m.siteAdlari })).toBeInTheDocument();
});

test("panelin IPTV sayfasından gelince IPTV açılır", async () => {
  const { a, v } = await kur();
  act(() => a.yayinla("pencere-git", "ayarlar:iptv"));
  await waitFor(() => expect(v("ayarlar")).toHaveClass("on"));
  expect(within(v("ayarlar")).getByRole("switch", { name: m.yayinAc })).toBeInTheDocument();
});

test("pencere düğmeleri; kapatmak motoru kapatmaz", async () => {
  const { a } = await kur();
  await userEvent.click(screen.getByRole("button", { name: m.kucult }));
  await userEvent.click(screen.getByRole("button", { name: m.buyut }));
  await userEvent.click(screen.getByRole("button", { name: m.paneleDon }));
  await userEvent.click(screen.getByRole("button", { name: m.pencereyiKapat }));
  expect(a.pencereKucult).toHaveBeenCalledTimes(1);
  expect(a.pencereBuyut).toHaveBeenCalledTimes(1);
  expect(a.paneleDon).toHaveBeenCalledTimes(1);
  expect(a.pencereKapat).toHaveBeenCalledTimes(1);
  expect(a.kapat).not.toHaveBeenCalled();
  expect(a.cik).not.toHaveBeenCalled();
});

test("panelden açılınca aynı sekmede açılır", async () => {
  const { a, v } = await kur();
  act(() => a.yayinla("pencere-git", "ayarlar"));
  await waitFor(() => expect(v("ayarlar")).toHaveClass("on"));
});

test("Ana'da siteye basınca Siteler'de o site seçili açılır", async () => {
  const { v } = await kur();
  await userEvent.click(within(v("ana")).getByRole("button", { name: /Site7/ }));
  await waitFor(() => expect(v("siteler")).toHaveClass("on"));
  expect(v("siteler").querySelector(".dty .dad")!.textContent).toBe("Site7");
});

describe("Siteler'in ara çubuğu", () => {
  beforeEach(() => localStorage.clear());
  const ac = async () => {
    const k = await kur();
    await userEvent.click(screen.getByRole("tab", { name: m.siteler }));
    const cubuk = screen.getByRole("separator", { name: m.listeGenisligi });
    const kap = k.v("siteler").querySelector(".wsit") as HTMLElement;
    // jsdom yerleşim yapmaz: liste 336, sayfa 1200 px genişlikte sayılır.
    (kap.querySelector(".lst") as HTMLElement).getBoundingClientRect = () => ({ left: 0, width: parseFloat(kap.style.getPropertyValue("--lst")) || 336 }) as DOMRect;
    kap.getBoundingClientRect = () => ({ left: 0, width: 1200 }) as DOMRect;
    return { ...k, cubuk, en: () => kap.style.getPropertyValue("--lst") };
  };
  const tasi = (cubuk: HTMLElement, x0: number, x1: number) => {
    fireEvent.pointerDown(cubuk, { pointerId: 1, button: 0, clientX: x0 });
    fireEvent.pointerMove(cubuk, { pointerId: 1, clientX: x1 });
    fireEvent.pointerUp(cubuk, { pointerId: 1, clientX: x1 });
  };

  test("sürükleyince liste genişler ve genişlik hatırlanır", async () => {
    const { cubuk, en, unmount } = await ac();
    expect(en()).toBe("");
    tasi(cubuk, 338, 438);
    expect(en()).toBe("436px");
    unmount();
    expect((await ac()).en()).toBe("436px");
  });

  test("sınırların dışına çıkmaz", async () => {
    const { cubuk, en } = await ac();
    tasi(cubuk, 338, 5);
    expect(en()).toBe("260px");
    tasi(cubuk, 262, 1190);
    expect(en()).toBe("560px");
  });

  test("bırakınca fareyi izlemez", async () => {
    const { cubuk, en } = await ac();
    tasi(cubuk, 338, 388);
    fireEvent.pointerMove(cubuk, { pointerId: 1, clientX: 500 });
    expect(en()).toBe("386px");
  });

  test("ok tuşlarıyla oynar, çift tık ilk genişliğe döner", async () => {
    const { cubuk, en } = await ac();
    cubuk.focus();
    await userEvent.keyboard("{ArrowRight}");
    expect(en()).toBe("352px");
    await userEvent.keyboard("{ArrowLeft}{ArrowLeft}");
    expect(en()).toBe("320px");
    await userEvent.dblClick(cubuk);
    expect(en()).toBe("");
    expect(localStorage.getItem("aralik.liste")).toBeNull();
  });

  test("bozuk kayıt yok sayılır", async () => {
    localStorage.setItem("aralik.liste", "abc");
    expect((await ac()).en()).toBe("");
  });
});

// Aynı düğmeler seçim değişince başka siteye ait olur: yanlış site silinmemeli.
test("işlem olmazsa seçili site değişmez", async () => {
  const { a, v } = await kur();
  a.haricTut.mockRejectedValue(new Error("servis durdu"));
  await userEvent.click(screen.getByRole("tab", { name: m.siteler }));
  const s = v("siteler");
  await userEvent.click(within(s).getByRole("button", { name: /Site5/ }));
  await userEvent.click(within(s).getByRole("button", { name: m.haricTut }));
  await waitFor(() => expect(s.querySelector(".res")!.textContent).toContain(m.islemHatasi));
  expect(s.querySelector(".dty .dad")!.textContent).toBe("Site5");
});

test("kaydı sil'e çift tıklamak sıradaki siteyi silmez", async () => {
  const { a, v } = await kur();
  let l = ORNEK;
  a.siteler.mockImplementation(async () => l);
  a.unut.mockImplementation((async (alan: string) => { l = l.filter((x) => x.alan !== alan); }) as never);
  await userEvent.click(screen.getByRole("tab", { name: m.siteler }));
  const s = v("siteler");
  await userEvent.click(within(s).getByRole("button", { name: /Site5/ }));
  const sil = within(s).getByRole("button", { name: m.kaydiSil });
  await userEvent.click(sil);
  await waitFor(() => expect(s.querySelector(".dty .dad")!.textContent).toBe("Site0"));
  await userEvent.click(sil);
  expect(a.unut).toHaveBeenCalledTimes(1);
  await new Promise((r) => setTimeout(r, 700));
  await userEvent.click(sil);
  expect(a.unut).toHaveBeenCalledTimes(2);
});

test("tam pencerede işlemden sonra odak sıradaki sitenin düğmesinde kalmaz", async () => {
  const { a, v } = await kur();
  await userEvent.click(screen.getByRole("tab", { name: m.siteler }));
  const s = v("siteler");
  const tut = within(s).getByRole("button", { name: m.haricTut });
  await userEvent.click(tut);
  await waitFor(() => expect(document.activeElement).toBe(within(s).getByRole("button", { name: m.geriAl })));
  await new Promise((r) => setTimeout(r, 600));
  a.haricTut.mockRejectedValue(new Error("servis durdu"));
  await userEvent.click(tut);
  await waitFor(() => expect(s.querySelector(".res")!.textContent).toContain(m.islemHatasi));
  await new Promise((r) => setTimeout(r, 60));
  expect(document.activeElement).toBe(tut); // olmadıysa aynı site için yeniden denenebilir
});
