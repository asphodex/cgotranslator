const paths = {
  unfold: 'M7 8l5-5 5 5M7 16l5 5 5-5',
  collapse: 'M7 3l5 5 5-5M7 21l5-5 5 5',
  folder: 'M3 19V5a1 1 0 0 1 1-1h5l2 3h8a2 2 0 0 1 2 2v1M3 19l3-8h16l-3 9H4a1 1 0 0 1-1-1',
  book: 'M12 6Q8 3 2 5v14q6-2 10 1 4-3 10-1V5q-6-2-10 1v14',
  down: 'm6 9 6 6 6-6',
  play: 'M6 4Q6 2 8 3l13 8q1.5 1 0 2L8 21q-2 1-2-1Z',
  pause: 'M6 4h3v16H6zM15 4h3v16h-3z',
  next: 'M5 5v14l11-7zM19 5v14',
  prev: 'M19 5v14L8 12zM5 5v14',
  moon: 'M21 13A9 9 0 0 1 11 3a9 9 0 1 0 10 10Z',
  sun: 'M17 12a5 5 0 1 0-10 0 5 5 0 0 0 10 0M12 2v2m0 16v2M2 12h2m16 0h2M5 5l1 1m12 12 1 1M5 19l1-1M18 6l1-1',
  gear: 'M10 2h4l.7 2.5 2.2 1.3 2.5-.7 2 3.5-1.8 1.8v3.2l1.8 1.8-2 3.5-2.5-.7-2.2 1.3L14 22h-4l-.7-2.5-2.2-1.3-2.5.7-2-3.5 1.8-1.8v-3.2L2.6 8.6l2-3.5 2.5.7 2.2-1.3ZM15.5 12a3.5 3.5 0 1 1-7 0 3.5 3.5 0 1 1 7 0',
  copy: 'M10 9h10q1 0 1 1v10q0 1-1 1H10q-1 0-1-1V10q0-1 1-1M15 6V4q0-1-1-1H4q-1 0-1 1v10q0 1 1 1h2',
  trash: 'M3 6h18M9 6V3h6v3M5 6l1 14q0 1 1 1h10q1 0 1-1l1-14M10 10v7m4-7v7',
  save: 'M12 3v12m-5-5 5 5 5-5M4 15v4q0 2 2 2h12q2 0 2-2v-4',
  swap: 'M3 8h17l-5-5m6 13H4l5 5',
  tree: 'M9 3h6v5H9zM3 16h6v5H3zm12 0h6v5h-6zM12 8v4M6 16v-4h12v4',
  ir: 'm12 3 10 5-10 5L2 8zM2 12l10 5 10-5M2 16l10 5 10-5',
  tokens: 'M8 3H6v6l-3 3 3 3v6h2M16 3h2v6l3 3-3 3v6h-2M11 12h2',
  alert: 'M10.3 4a2 2 0 0 1 3.4 0l8 14a2 2 0 0 1-1.7 3H4a2 2 0 0 1-1.7-3ZM12 9v4m0 4h.01',
  console: 'm4 6 6 6-6 6m9 0h7',
  text: 'M4 5h16M4 10h11M4 15h16M4 20h9',
  expand: 'M3 9V3h6m6 0h6v6m0 6v6h-6m-6 0H3v-6',
  shrink: 'M9 3v6H3m12-6v6h6M3 15h6v6m6 0v-6h6',
  minus: 'M5 12h14',
  plus: 'M5 12h14M12 5v14',
  fit: 'M3 8V3h5m8 0h5v5m0 8v5h-5m-8 0H3v-5M8 8h8v8H8z',
  check: 'M22 12a10 10 0 1 0-20 0 10 10 0 1 0 20 0M7 12l3 3 7-7',
  clock: 'M22 12a10 10 0 1 0-20 0 10 10 0 1 0 20 0M12 6v6l4 2',
  file: 'M6 2h8l5 5v15H5V2ZM14 2v6h5M9 12h6m-6 4h6',
};
export function icon(name) {
  const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
  svg.setAttribute('viewBox', '0 0 24 24');
  svg.setAttribute('aria-hidden', 'true');
  const path = document.createElementNS(svg.namespaceURI, 'path');
  path.setAttribute('d', paths[name]);
  if (name === 'play' || name === 'pause') path.setAttribute('fill', 'currentColor');
  svg.append(path);
  return svg;
}
export function setIcon(el, name, title) {
  el.querySelector('svg')?.remove();
  el.prepend(icon(name));
  if (title) el.title = title;
}
document.querySelectorAll('[data-icon]').forEach((el) => setIcon(el, el.dataset.icon));
