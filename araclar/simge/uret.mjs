// Görev çubuğu simgelerini üretir: 4 durum × 2 görev çubuğu teması, her biri
// 16/20/24/32 piksellik PNG'leri taşıyan tek .ico (Windows %100-200 ölçek).
// Çıktı depoda durur: internal/arayuz/simge/<durum>-<koyu|acik>.ico
// Çalıştır: komut/aralik-arayuz/frontend içinde `npm run simge`.
import { writeFileSync, mkdirSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";
import { createRequire } from "node:module";
import { simgeCiz } from "../../komut/aralik-arayuz/frontend/src/kabuk/cizim.js";

const kok = join(dirname(fileURLToPath(import.meta.url)), "..", "..");
const require = createRequire(join(kok, "komut/aralik-arayuz/frontend/package.json"));
const { Resvg } = require("@resvg/resvg-js");

const BOYLAR = [16, 20, 24, 32];
const DURUMLAR = ["acik", "kapali", "vpn", "hata"];

function png(svg, px) {
  return new Resvg(svg, { fitTo: { mode: "width", value: px }, shapeRendering: 2 }).render().asPng();
}

function ico(pngler) {
  const bas = Buffer.alloc(6 + 16 * pngler.length);
  bas.writeUInt16LE(0, 0);
  bas.writeUInt16LE(1, 2);
  bas.writeUInt16LE(pngler.length, 4);
  let yer = bas.length;
  pngler.forEach(([px, veri], i) => {
    const o = 6 + 16 * i;
    bas.writeUInt8(px === 256 ? 0 : px, o);
    bas.writeUInt8(px === 256 ? 0 : px, o + 1);
    bas.writeUInt16LE(1, o + 4); // düzlem
    bas.writeUInt16LE(32, o + 6); // bit
    bas.writeUInt32LE(veri.length, o + 8);
    bas.writeUInt32LE(yer, o + 12);
    yer += veri.length;
  });
  return Buffer.concat([bas, ...pngler.map(([, v]) => v)]);
}

const cikti = join(kok, "internal/arayuz/simge");
mkdirSync(cikti, { recursive: true });
for (const durum of DURUMLAR) {
  for (const koyu of [true, false]) {
    const pngler = BOYLAR.map((px) => [px, png(simgeCiz("kapi", durum, koyu, px), px)]);
    const ad = `${durum}-${koyu ? "koyu" : "acik"}.ico`;
    writeFileSync(join(cikti, ad), ico(pngler));
    console.log(ad);
  }
}

// Programın kendi simgesi (Explorer, Başlat menüsü, kurulum): koyu karo üstünde
// açık kapı; açık ve koyu zeminde aynı okunur. Çıktı: kurulum/simge/aralik.ico
function karo(px) {
  const pay = px <= 24 ? 1.2 : 2.6; // küçük boyda kapı büyür
  const ic = simgeCiz("kapi", "acik", true, px).replace(/<svg[^>]*>|<\/svg>/g, "");
  const o = (16 - 2 * pay) / 16;
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="${px}" height="${px}"><rect width="16" height="16" rx="3.4" fill="#1d1b19"/><g transform="translate(${pay} ${pay}) scale(${o})">${ic}</g></svg>`;
}
const uyg = join(kok, "kurulum/simge");
mkdirSync(uyg, { recursive: true });
writeFileSync(join(uyg, "aralik.ico"), ico([16, 20, 24, 32, 40, 48, 64, 128, 256].map((px) => [px, png(karo(px), px)])));
// Sihirbazın resimleri: yanda büyük kapı ve yere düşen ışık, üstte karo. %100, 150, 200 ekran ölçeği için.
const ic = simgeCiz("kapi", "acik", true, 64).replace(/<svg[^>]*>|<\/svg>/g, "");
const yan = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 164 314"><defs><linearGradient id="i" x1="0" y1="0" x2="0" y2="1"><stop offset="0" stop-color="#ffb24d" stop-opacity=".45"/><stop offset="1" stop-color="#ffb24d" stop-opacity="0"/></linearGradient></defs><rect width="164" height="314" fill="#171513"/><path d="M71 196h42l26 70H58Z" fill="url(#i)"/><g transform="translate(34 100) scale(6)">${ic}</g></svg>`;
const ust = `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 58 58"><g transform="translate(8 8) scale(2.625)">${karo(64).replace(/<svg[^>]*>|<\/svg>/g, "")}</g></svg>`; // kenara yapışmasın
for (const [ad, olcek] of [["100", 1], ["150", 1.5], ["200", 2]]) {
  writeFileSync(join(uyg, `yan-${ad}.png`), png(yan, Math.round(164 * olcek)));
  writeFileSync(join(uyg, `ust-${ad}.png`), png(ust, Math.round(58 * olcek)));
}
if (process.argv[2]) writeFileSync(process.argv[2], png(karo(256), 256)); // gözle bakmak için
console.log("aralik.ico");
