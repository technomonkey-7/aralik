import { useUyg } from "../durum";
import { IptvKur, IptvUst, useIptv } from "./Iptv";
import { BaslaSat, DnsSat, GorTablo, HatSat, TaniKume, TemaDilSat, useDns, useTani } from "./parcalar";

const SAYFALAR = ["iptv", "dns", "genel", "tani"] as const;
export type AyarSayfasi = (typeof SAYFALAR)[number];
export const ayarSayfasi = (s: string | undefined): s is AyarSayfasi => SAYFALAR.includes(s as AyarSayfasi);

// AyarlarGenis tam penceredeki Ayarlar'dır: Siteler'deki gibi solda liste,
// sağda seçilen sayfa. gorunur: sekme açık (şekil ancak görünürken oynar).
export function AyarlarGenis({ sayfa, sec, gorunur }: { sayfa: AyarSayfasi; sec: (s: AyarSayfasi) => void; gorunur: boolean }) {
  const { d, m, arka } = useUyg();
  const { sifreli } = useDns();
  const iptv = useIptv();
  const t = useTani();
  const ad: Record<AyarSayfasi, string> = { iptv: m.iptv, dns: m.dnsGizlilik, genel: m.genel, tani: m.sorunBildir };
  const sat = (s: AyarSayfasi, deger = "", vurgu = false) => (
    <button type="button" className="srow" aria-current={sayfa === s ? "true" : undefined} onClick={() => sec(s)}><span className="nm">{ad[s]}</span><span className={"how" + (vurgu ? " on" : "")}>{deger}</span></button>
  );
  return (
    <div className="wdt">
      <div className="lst">
        <h4 className="bolum">{m.ozellikler}</h4>
        <div className="grup">{sat("iptv", iptv.acik ? m.acikKisa : m.kapaliKisa, iptv.acik)}{sat("dns", sifreli ? m.sifreli : m.aginDns, sifreli)}</div>
        <h4 className="bolum">{m.uygulama}</h4>
        <div className="grup">{sat("genel")}{sat("tani")}</div>
        <div className="grup dibi">
          <button type="button" className="srow" title={m.cikAlt} onClick={() => void arka.cik()}><span className="nm">{m.cik}</span></button>
          {d.ekran?.surum && <p className="sur">{m.surum(d.ekran.surum)}</p>}
        </div>
      </div>
      <div className="sag" key={sayfa}>
        <h3>{ad[sayfa]}</h3>
        {sayfa === "iptv" && <div className="iki2"><div><IptvUst oynat={gorunur} /></div><div><IptvKur /></div></div>}
        {sayfa === "dns" && <div className="dar" data-dns={sifreli ? "sifreli" : "ag"}><DnsSat /><h4 className="gor">{m.neGorur}</h4><GorTablo /></div>}
        {sayfa === "genel" && <div className="dar"><div className="kume"><BaslaSat /></div><div className="kume"><TemaDilSat /></div></div>}
        {sayfa === "tani" && (
          <div className="dar">
            <p className="yz">{m.taniAciklama}</p>
            <HatSat />
            <TaniKume siteler={t.siteler} degis={() => t.setSiteler(!t.siteler)} />
            <button type="button" className="ana-b" onClick={() => void t.kaydet()}>{m.dosyayiKaydet}</button>
            <p className="haber" aria-live="polite">{t.haber}</p>
          </div>
        )}
      </div>
    </div>
  );
}
