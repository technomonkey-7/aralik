import { act, render, screen, waitFor } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { Uygulama } from "../App";
import { sozluk } from "../dil";
import { sahteArka } from "./sahteArka";

function karanlik(koyu: boolean) {
  const dinle = new Set<(e: { matches: boolean }) => void>();
  const mq = { matches: koyu, addEventListener: (_: string, f: (e: { matches: boolean }) => void) => dinle.add(f), removeEventListener: (_: string, f: (e: { matches: boolean }) => void) => dinle.delete(f) };
  window.matchMedia = ((q: string) => (q.includes("dark") ? mq : { matches: false, addEventListener() {}, removeEventListener() {} })) as unknown as typeof window.matchMedia;
  return (k: boolean) => { mq.matches = k; dinle.forEach((f) => f({ matches: k })); };
}

test("sözlüklerin anahtarları aynı", () => {
  expect(Object.keys(sozluk.en).sort()).toEqual(Object.keys(sozluk.tr).sort());
});

test("tema sistem iken Windows'u izler", async () => {
  const degis = karanlik(true);
  const a = sahteArka({ ayar: { tema: "sistem" } });
  render(<Uygulama arka={a} gorunum="panel" />);
  await waitFor(() => expect(document.documentElement.dataset.tema).toBe("koyu"));
  act(() => degis(false));
  expect(document.documentElement.dataset.tema).toBe("acik");
});

test("dil değişince bütün metinler değişir", async () => {
  karanlik(true);
  const a = sahteArka({ ayar: { dil: "en" } });
  render(<Uygulama arka={a} gorunum="panel" />);
  expect(await screen.findByRole("tab", { name: "Sites" })).toBeInTheDocument();
  act(() => a.yayinla("ayar", { tema: "koyu", dil: "tr" }));
  expect(await screen.findByRole("tab", { name: "Siteler" })).toBeInTheDocument();
  expect(document.documentElement.lang).toBe("tr");
});

test("sekmeye basınca görünüm değişir", async () => {
  karanlik(true);
  const a = sahteArka();
  const { container } = render(<Uygulama arka={a} gorunum="panel" />);
  await userEvent.click(await screen.findByRole("tab", { name: "Siteler" }));
  expect(screen.getByRole("tab", { name: "Siteler" })).toHaveAttribute("aria-selected", "true");
  expect(container.querySelector('[data-view="siteler"]')).toHaveClass("on");
  expect(container.querySelector('[data-view="ana"]')).not.toHaveClass("on");
});

test("Esc ana sayfada paneli kapatır", async () => {
  karanlik(true);
  const a = sahteArka();
  render(<Uygulama arka={a} gorunum="panel" />);
  await screen.findByRole("tab", { name: "Ana" });
  await userEvent.keyboard("{Escape}");
  expect(a.paneliKapat).toHaveBeenCalledTimes(1);
});

test("tam pencere düğmesi", async () => {
  karanlik(true);
  const a = sahteArka();
  render(<Uygulama arka={a} gorunum="panel" />);
  await userEvent.click(await screen.findByRole("button", { name: "Tam pencerede aç" }));
  expect(a.tamPencere).toHaveBeenCalled();
});
