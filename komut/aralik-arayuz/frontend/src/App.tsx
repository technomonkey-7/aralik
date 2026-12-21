import type { Arka } from "./arka";
import { Saglayici } from "./durum";
import { Panel } from "./kabuk/Panel";
import { Pencere } from "./pencere/Pencere";

export function Uygulama({ arka, gorunum }: { arka: Arka; gorunum: "panel" | "pencere" }) {
  return <Saglayici arka={arka}>{gorunum === "panel" ? <Panel /> : <Pencere />}</Saglayici>;
}
