import type { YayinSunucu } from "../arka";
import { useUyg } from "../durum";
import { Fav } from "../siteler/SiteSatiri";
import { Mini, servisVar } from "./parcalar";

// IPTV sayfasının parçaları: anahtar ve durum, şekil, anlatım, kurulum adımları.
// Panel hepsini alt alta, tam pencere iki sütunda gösterir.

// useIptv anahtardır: basınca hemen değişir, motor kabul etmezse geri döner.
export function useIptv() {
  const { d, arka, ekranYaz } = useUyg();
  const acik = d.ekran?.iptv ?? true;
  const degis = () => {
    ekranYaz({ iptv: !acik });
    arka.iptvYaz(!acik).catch(() => ekranYaz({ iptv: acik }));
  };
  return { acik, degis };
}

// gosterilecek durum satırındaki sunuculardır: engelliler, yoksa son görülen.
const gosterilecek = (l: YayinSunucu[]) => {
  const engelli = l.filter((x) => x.engelli);
  return engelli.length ? engelli.slice(0, 3) : l.slice(0, 1);
};

function YayinDurumu() {
  const { d, m } = useUyg();
  const { acik } = useIptv();
  const yazi = (b: string, alt: string) => <div className="sat"><span className="t">{b}<small>{alt}</small></span></div>;
  if (!acik) return yazi(m.yayinDokunmaz, m.yayinDokunmazAlt);
  if (d.ekran?.hal !== "acik") return yazi(m.yayinAralikKapali, m.yayinAralikKapaliAlt);
  if (!d.yayinlar.length) return yazi(m.yayinYok, m.yayinYokAlt);
  return gosterilecek(d.yayinlar).map((s) => (
    <div className="sat" key={s.ad}><Fav s={s} /><span className="t uzun">{s.ad}<small>{s.engelli ? m.yayinEngelli : m.yayinTemiz}</small></span></div>
  ));
}

const Ekranlik = ({ dolu }: { dolu?: boolean }) => (
  <span className={"cihaz" + (dolu ? " dolu" : "")}><svg viewBox="0 0 20 20"><rect x="2" y="4" width="16" height="10.5" rx="2" /><path d="M7 17.5h6" /></svg></span>
);

// IptvUst anahtar, durum, şekil ve anlatımdır. oynat: cevap filtreden bir kez geçer.
export function IptvUst({ oynat }: { oynat: boolean }) {
  const { d, m } = useUyg();
  const { acik, degis } = useIptv();
  const s = gosterilecek(d.yayinlar)[0] ?? { ad: m.iptv, renk: "#0a6f91" };
  return (
    <>
      <div className="kume">
        <div className="sat"><span className="t">{m.yayinAc}<small>{m.yayinAcAlt}</small></span><Mini ad={m.yayinAc} acik={acik} belirsiz={!servisVar(d.ekran?.hal)} degis={degis} /></div>
        <div aria-live="polite"><YayinDurumu /></div>
      </div>
      <div className={"sek" + (oynat && acik ? " oynat" : "") + (acik ? "" : " kapali")} aria-hidden="true">
        <span>{m.normalde}</span>
        <div className="yol ters"><span className="wall" /><Ekranlik /><span className="not">{m.yayinNot}</span><span className="pk dur">{m.yayinPaket}</span><Fav s={s} yok /></div>
        <span className="ile">{m.aralikIle}</span>
        <div className="yol ters ile"><span className="wall" /><Ekranlik dolu /><span className="parca">{[...m.yayinPaket].map((h, i) => <i key={i}>{h}</i>)}</span><Fav s={s} /></div>
      </div>
      <div className="anl">
        <h4><span>{m.neden}</span>{m.yayinNeden}</h4><p>{m.yayinNedenUzun}</p>
        <h4><span>{m.nasil}</span>{m.yayinNasil}</h4><p>{m.yayinNasilUzun}</p>
        <p className="tek">{m.yayinTek}</p>
      </div>
    </>
  );
}

export function IptvKur() {
  const { m } = useUyg();
  return (
    <>
      <h4 className="gor">{m.yayinKur}</h4>
      <ol className="adim">{m.yayinAdimlar.map(([b, alt]) => <li key={b}><b>{b}</b><span>{alt}</span></li>)}</ol>
      <h4 className="gor">{m.yayinOlmazsaBas}</h4>
      <ul className="madde">{m.yayinOlmazsa.map((x) => <li key={x}>{x}</li>)}</ul>
    </>
  );
}
