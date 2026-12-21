import { simgeCiz } from "./cizim.js";
import { useUyg } from "../durum";

// Marka panelin ve pencerenin sol üstündeki simge ve addır; simge durumu gösterir.
export function Marka() {
  const { d, koyu, m } = useUyg();
  const h = d.ekran?.hal;
  const hal = h === "acik" ? "acik" : h === "vpn" || h === "ag-yok" ? "vpn" : h === "hata" || h === "servis-yok" || h === "izin-yok" ? "hata" : "kapali";
  return (
    <span className="brand">
      <span className="mrk" dangerouslySetInnerHTML={{ __html: simgeCiz("kapi", hal, koyu, 20) }} />
      {m.marka}
    </span>
  );
}
