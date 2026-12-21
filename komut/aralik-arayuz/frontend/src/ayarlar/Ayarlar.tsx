import { useUyg } from "../durum";
import { Geri, Ileri } from "../kabuk/ikon";
import type { Yigin } from "../kabuk/yigin";
import { IptvKur, IptvUst, useIptv } from "./Iptv";
import { BaslaSat, CikSat, DnsSat, GorTablo, HatSat, TaniKume, TemaDilSat, useDns, useTani } from "./parcalar";

// Ayarlar panelin Ayarlar sekmesidir: üstte özellikler, altta uygulamanın
// ayarları. Kayıtlı siteler Siteler'in tam listesini açar.
export function Ayarlar({ yigin, sitelereGit }: { yigin: Yigin; sitelereGit: () => void }) {
  const { d, m } = useUyg();
  const { sifreli } = useDns();
  const iptv = useIptv();
  const t = useTani();
  const bas = (b: string) => (
    <div className="dh"><button type="button" className="geri" aria-label={m.geri} onClick={() => yigin.don()}><Geri /></button><b>{b}</b></div>
  );
  const sat = (syf: string, ad: string, deger = "", vurgu = false) => (
    <button type="button" className="sat" onClick={() => yigin.git(syf)}><span className="t">{ad}</span><span className={"d" + (vurgu ? " on" : "")}>{deger}</span><Ileri /></button>
  );
  return (
    <>
      <div className={yigin.sinif("liste")} data-syf="liste" style={{ paddingTop: 4 }}>
        <h4 className="bolum">{m.ozellikler}</h4>
        <div className="kume">
          {sat("iptv", m.iptv, iptv.acik ? m.acikKisa : m.kapaliKisa, iptv.acik)}
          {sat("dns", m.dnsGizlilik, sifreli ? m.sifreli : m.aginDns, sifreli)}
        </div>
        <div className="kume">
          {sat("genel", m.genel, m.genelAlt)}
          <button type="button" className="sat" onClick={sitelereGit}><span className="t">{m.kayitliSiteler}</span><span className="d say">{d.siteler.length}</span><Ileri /></button>
          {sat("tani", m.sorunBildir)}
          <CikSat />
        </div>
      </div>
      <div className={yigin.sinif("iptv")} data-syf="iptv">
        {bas(m.iptv)}
        <div className="iptv" tabIndex={0} role="region" aria-label={m.iptv}>
          <IptvUst oynat={yigin.ust === "iptv"} />
          <IptvKur />
        </div>
      </div>
      <div className={yigin.sinif("dns") + " pg dnsp"} data-syf="dns" data-dns={sifreli ? "sifreli" : "ag"}>
        {bas(m.dnsGizlilik)}
        <DnsSat />
        <h4 className="gor">{m.neGorur}</h4>
        <GorTablo />
      </div>
      <div className={yigin.sinif("genel")} data-syf="genel">
        {bas(m.genel)}
        <div className="kume"><BaslaSat /></div>
        <div className="kume"><TemaDilSat /></div>
      </div>
      <div className={yigin.sinif("tani")} data-syf="tani">
        {bas(m.sorunBildir)}
        <p className="yz">{m.taniAciklama}</p>
        <HatSat />
        <TaniKume siteler={t.siteler} degis={() => t.setSiteler(!t.siteler)} />
        <div className="son"><p className="haber" aria-live="polite">{t.haber}</p><button type="button" className="ana-b" onClick={() => void t.kaydet()}>{m.dosyayiKaydet}</button></div>
      </div>
    </>
  );
}
