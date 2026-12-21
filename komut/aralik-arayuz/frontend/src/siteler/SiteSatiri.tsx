import type { Site } from "../arka";
import { useUyg } from "../durum";
import { Ileri } from "../kabuk/ikon";
import { yolBilgisi } from "./terim";

// Fav sitenin baş harfidir; renk adından üretilir, logo indirilmez.
export function Fav({ s, yok }: { s: Pick<Site, "ad" | "renk">; yok?: boolean }) {
  return <span className={"fav" + (yok ? " yok" : "")} style={{ background: s.renk }}>{s.ad[0]?.toLocaleUpperCase("tr")}</span>;
}

export function SiteSatiri({ s, yeni, secili, onSec }: { s: Site; yeni?: boolean; secili?: boolean; onSec: (s: Site) => void }) {
  const { m } = useUyg();
  return (
    <button type="button" className={"srow" + (yeni ? " yeni" : "")} aria-current={secili ? "true" : undefined} onClick={() => onSec(s)}>
      <Fav s={s} /><span className="nm">{s.ad}</span><span className="how">{yolBilgisi(s.yontem, m).ad}</span><Ileri />
    </button>
  );
}
