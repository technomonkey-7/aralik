// Görev çubuğu simgesinin çizimi (tasarım taslağından). 16'lık ızgara: 18 piksele kadar
// piksele oturan kalın çizim, üstünde ince ayrıntı. koyu = koyu görev çubuğu.
const KIR = '#e5484d';
let maskeNo = 0;
// Rozet varken kapı kolu çizilmez: maskenin kenarından küçük bir parçası taşıyor.
const kolsuz = (svg) => svg.replace(/<path d="M9 7h1v2H9Z"[^>]*\/>|<rect x="9.3"[^>]*\/>/, "");

export const simgeCiz = (tur, hal, koyu, px) => {
  const c = koyu ? '#f6f6f6' : '#1b1b1b', h = koyu ? '#b0b0b0' : '#5f5f5f', amb = koyu ? '#ffb02e' : '#f59a0c', kucuk = px <= 18;
  // kapı: öne açılan kanat, yakın kenarı uzun; arkasında ışık, sağda pervaz, altta yer çizgisi
  const acik = {
    kapi: kucuk
      ? `<path d="M0 13h16v1H0Z" fill="${h}"/><path d="M6 2h7v11H6Z" fill="${amb}"/><path d="M6 1h8v12h-1V2H6Z" fill="${h}"/><path d="M1 2.5 6 0v16l-5-2.5Z" fill="${c}"/><path d="M4 7h1v2H4Z" fill="${koyu ? '#1b1b1b' : '#fff'}"/>`
      : `<path d="M.8 13.3h14.4" stroke="${h}" stroke-width="1.1" stroke-linecap="round"/><path d="M6 2.2h7v10.6H6Z" fill="${amb}"/><path d="M6 1.9h6.4a1 1 0 0 1 1 1v10.4" fill="none" stroke="${h}" stroke-width="1.1"/><path d="M1.7 3.3a.8.8 0 0 1 .5-.75L6.6.7a.6.6 0 0 1 .8.55v13.6a.6.6 0 0 1-.8.55l-4.4-1.6a.8.8 0 0 1-.5-.75Z" fill="${c}"/><rect x="5.1" y="7.2" width=".95" height="1.9" rx=".47" fill="${koyu ? '#1f2023' : '#fff'}"/>`,
  }, kapali = {
    kapi: kucuk
      ? `<path d="M0 13h16v1H0Z" fill="${h}"/><path d="M3 1h10v12H3Zm2 2v10h6V3Z" fill="${h}" fill-rule="evenodd"/><path d="M9 7h1v2H9Z" fill="${h}"/>`
      : `<path d="M.8 13.3h14.4" stroke="${h}" stroke-width="1.1" stroke-linecap="round"/><path d="M3.7 13.3V2.9a1 1 0 0 1 1-1h6.6a1 1 0 0 1 1 1v10.4" fill="none" stroke="${h}" stroke-width="1.2"/><rect x="9.3" y="7.2" width=".95" height="1.9" rx=".47" fill="${h}"/>`,
  };
  let ic;
  if (hal === 'acik') ic = acik[tur];
  else if (hal === 'vpn' || hal === 'hata') {
    const id = 'sm' + (++maskeNo);
    const roz = hal === 'hata' ? `<circle cx="12" cy="12" r="4" fill="${KIR}"/><path d="M11.5 9.5h1v3h-1Zm0 4h1v1h-1Z" fill="#fff"/>`
      : `<circle cx="12" cy="12" r="4" fill="${amb}"/><path d="M10 10h1.3v4H10Zm2.7 0H14v4h-1.3Z" fill="#1b1204"/>`;
    ic = `<mask id="${id}"><rect width="16" height="16" fill="#fff"/><circle cx="12" cy="12" r="5" fill="#000"/></mask><g mask="url(#${id})">${kolsuz(kapali[tur])}</g>${roz}`;
  } else ic = kapali[tur];
  return `<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 16 16" width="${px}" height="${px}">${ic}</svg>`;
};
