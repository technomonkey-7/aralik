// Üç programa giren parçaların lisanslarını tek dosyada toplar (GPL-3.0 ve öbürlerinin şartı).
//   node araclar/lisanslar.mjs <çıktı dosyası>
// Lisansı bulunamayan parça hatadır: eksik listeyle paket çıkmasın.
import { execFileSync } from "node:child_process";
import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { fileURLToPath } from "node:url";

const kok = join(dirname(fileURLToPath(import.meta.url)), "..");
const on = join(kok, "komut/aralik-arayuz/frontend");
const go = (...a) => execFileSync("go", a, { cwd: kok, encoding: "utf8", maxBuffer: 1 << 26 });
const parcalar = new Map(); // ad → { surum, klasor }

const bicim = "{{with .Module}}{{if not .Main}}{{with .Replace}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{else}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}{{end}}";
for (const [etiket, paket] of [["with_gvisor,with_external_windivert", "./komut/aralik-motor"], ["", "./komut/aralik"], ["production", "./komut/aralik-arayuz"]]) {
  for (const s of go("list", "-deps", "-tags", etiket, "-f", bicim, paket).split(/\r?\n/)) {
    const [ad, surum, klasor] = s.split("\t");
    if (klasor) parcalar.set(ad, { surum, klasor });
  }
}
parcalar.set("Go (dil ve standart kitaplık)", { surum: go("env", "GOVERSION").trim(), klasor: go("env", "GOROOT").trim() });
for (const ad of ["@wailsio/runtime", "react", "react-dom", "scheduler", "tailwindcss"]) {
  const klasor = join(on, "node_modules", ad);
  parcalar.set(ad, { surum: JSON.parse(readFileSync(join(klasor, "package.json"), "utf8")).version, klasor });
}

const lisansMi = (d) => /^(licen[cs]e|copying|notice|unlicense)/i.test(d) && !/\.(go|js|ts)$/i.test(d);
const eksik = [];
const metin = (ad, { klasor }) => {
  let l = readdirSync(klasor).filter(lisansMi).map((d) => readFileSync(join(klasor, d), "utf8").trim());
  if (!l.length && ad === "@wailsio/runtime") l = [...parcalar].filter(([a]) => a.startsWith("github.com/wailsapp/wails")).map(([a, p]) => metin(a, p));
  if (!l.length) eksik.push(ad);
  return l.join("\n\n");
};
const bolum = (ad, govde) => `${"=".repeat(78)}\n${ad}\n${"=".repeat(78)}\n\n${govde}\n`;
const cikti = [
  "Aralık GPL-3.0 ile dağıtılır; tam metin LICENSE.txt dosyasındadır.\nİçinde aşağıdaki parçalar vardır; her birinin kendi lisansı altındadır.\n\nAralık is distributed under GPL-3.0; see LICENSE.txt.\nIt contains the components below, each under its own licence.\n",
  ...[...parcalar].sort(([a], [b]) => a.localeCompare(b, "en")).map(([ad, p]) => bolum(`${ad} ${p.surum}`, metin(ad, p))),
  bolum("Wintun (wintun.dll, https://www.wintun.net)", readFileSync(join(kok, "kurulum/lisans/wintun.txt"), "utf8").trim()),
  bolum("Instrument Sans", readFileSync(join(on, "public/yazi/OFL.txt"), "utf8").trim()),
].join("\n");
if (eksik.length) { console.error("lisansı bulunamayan parçalar:\n  " + eksik.join("\n  ")); process.exit(1); }
if (!existsSync(dirname(process.argv[2]))) { console.error("çıktı klasörü yok"); process.exit(1); }
writeFileSync(process.argv[2], cikti.replace(/\r?\n/g, "\r\n"));
console.log(`${parcalar.size + 2} parça`);
