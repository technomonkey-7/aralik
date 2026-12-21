import { useUyg } from "../durum";

export function HaricListe() {
  const { d, arka, m, yenile } = useUyg();
  return (
    <>
      <p className="hp">{m.haricAciklama}</p>
      <div className="srows hrows">
        {d.haricler.length ? d.haricler.map((h) => (
          <div className="hrow" key={h.alan}>
            <span>{h.ad}</span>
            <button type="button" className="cik" aria-label={m.cikarEtiket(h.ad)} onClick={() => void arka.haricSil(h.adlar).then(yenile, yenile)}>{m.cikar}</button>
          </div>
        )) : <p className="hp">{m.haricYok}</p>}
      </div>
    </>
  );
}
