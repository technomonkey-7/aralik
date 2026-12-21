import type { FormEvent } from "react";
import { useUyg } from "../durum";
import type { Mesaj } from "./terim";

export type Bildiri = Mesaj & { dugme?: { yazi: string; is: () => void } };

// Kontrol adres kutusu ve altındaki sonuç yeridir.
export function Kontrol(p: { yer: string; deger: string; degis: (v: string) => void; gonder: () => void; bekle: boolean; mesaj: Bildiri | null }) {
  const { d, m } = useUyg();
  const acik = d.ekran?.hal === "acik";
  const gonder = (e: FormEvent) => { e.preventDefault(); if (acik) p.gonder(); };
  const mesaj = p.mesaj ?? (!acik && p.deger.trim() ? { bas: m.aralikKapaliKontrol, metin: "" } : null);
  return (
    <>
      <form className={"chk" + (p.bekle ? " bekle" : "")} noValidate onSubmit={gonder}>
        <input className="adr" type="text" inputMode="url" autoComplete="off" spellCheck={false} placeholder={p.yer} aria-label={p.yer} value={p.deger} onChange={(e) => p.degis(e.target.value)} />
        <button type="submit" disabled={!acik}>{m.kontrolEt}</button>
        <span className="beam" />
      </form>
      <div className={"res" + (mesaj ? " ac" : "")} aria-live="polite">
        <div>
          <div className="in">
            {mesaj && <p><b>{mesaj.bas}</b>{mesaj.metin && " " + mesaj.metin}</p>}
            {mesaj && "dugme" in mesaj && mesaj.dugme && <button type="button" onClick={(e) => { e.stopPropagation(); mesaj.dugme!.is(); }}>{mesaj.dugme.yazi}</button>}
          </div>
        </div>
      </div>
    </>
  );
}
