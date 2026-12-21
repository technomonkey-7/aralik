import { useState } from "react";
import { useUyg } from "../durum";

// Dip listenin altındaki not ve "Hepsini sil"dir; silmeden önce aynı yerde bir kez sorar.
export function Dip({ sil }: { sil: () => void }) {
  const { d, m } = useUyg();
  const [onay, setOnay] = useState(false);
  const n = d.siteler.length;
  return (
    <div className="dip">
      {onay && n ? (
        <>
          <p>{m.silinecek(n)}</p>
          <button type="button" onClick={() => setOnay(false)}>{m.vazgec}</button>
          <button type="button" className="kr" onClick={() => { setOnay(false); sil(); }}>{m.sil}</button>
        </>
      ) : (
        <>
          <p>{m.dipNot}</p>
          {n > 0 && <button type="button" onClick={() => setOnay(true)}>{m.hepsiniSil}</button>}
        </>
      )}
    </div>
  );
}
