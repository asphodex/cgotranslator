import { icon, setIcon } from './icons.js';
const $ = (id) => document.getElementById(id);
const canvas = $('canvas'),
  scene = $('scene'),
  details = $('details');
const palette = [
  ['#285ed8', '#96bcff'],
  ['#7540cb', '#cba7ff'],
  ['#047c69', '#6cdfbf'],
  ['#ac5d0b', '#ffc17f'],
  ['#b03772', '#ffa4c3'],
  ['#2167ab', '#8dc9ff'],
];
function category(kind) {
  if (/^(File|Program)$/.test(kind)) return 0;
  if (/Decl$|Spec$/.test(kind)) return 1;
  if (/Type|Ident/.test(kind)) return 2;
  if (/Param|Field|Lit/.test(kind)) return 3;
  if (/Expr|Return|Print|Scan/.test(kind)) return 4;
  return 5;
}
function label(n) {
  const p = n.Props || {};
  const val =
    p.Name ||
    p.Names ||
    p.Op ||
    p.Tok ||
    p.Value ||
    p.Sel ||
    p.Field ||
    p.Specs?.slice(1, -1) ||
    p.Package ||
    p.Path ||
    p.Format ||
    '';
  return val.length > 16 ? val.slice(0, 15) + '…' : val;
}
export function viewer(locate) {
  let nodes = [],
    selected = -1,
    timer,
    zoom = 1,
    x = 0,
    y = 0,
    width = 0,
    height = 0;
  function transform() {
    scene.style.transform = 'translate(' + x + 'px,' + y + 'px) scale(' + zoom + ')';
    $('percent').textContent = Math.round(zoom * 100) + '%';
  }
  function fit(all = true) {
    if (!width || !canvas.clientWidth) return;
    zoom = Math.max(
      all ? 0.01 : 0.8,
      Math.min(1.25, (canvas.clientWidth - 42) / width, (canvas.clientHeight - 36) / height),
    );
    x = (canvas.clientWidth - width * zoom) / 2;
    y = Math.max(12, (canvas.clientHeight - height * zoom - 6) / 2);
    transform();
  }
  function scale(z, cx = canvas.clientWidth / 2, cy = canvas.clientHeight / 2) {
    z = Math.max(0.08, Math.min(3, z));
    x = cx - ((cx - x) * z) / zoom;
    y = cy - ((cy - y) * z) / zoom;
    zoom = z;
    transform();
  }
  $('fit').onclick = () => fit();
  $('minus').onclick = () => scale(zoom / 1.2);
  $('plus').onclick = () => scale(zoom * 1.2);
  $('percent').onclick = () => scale(1);
  new ResizeObserver(() => fit(false)).observe(canvas);
  canvas.onwheel = (e) => {
    e.preventDefault();
    const b = canvas.getBoundingClientRect();
    scale(zoom * Math.exp(-0.0015 * e.deltaY), e.clientX - b.left, e.clientY - b.top);
  };
  let drag = null;
  canvas.onpointerdown = (e) => {
    if (e.target.closest('button')) return;
    canvas.setPointerCapture(e.pointerId);
    drag = { x: e.clientX - x, y: e.clientY - y };
  };
  canvas.onpointermove = (e) => {
    if (!drag) return;
    x = e.clientX - drag.x;
    y = e.clientY - drag.y;
    transform();
  };
  canvas.onlostpointercapture = () => (drag = null);

  function select(i) {
    scene.querySelector('.selected')?.classList.remove('selected');
    selected = i;
    const n = nodes[i];
    details.hidden = !n;
    if (!n) {
      locate(0);
      return;
    }
    n.el.classList.add('selected');
    const close = document.createElement('button');
    close.textContent = '×';
    close.title = 'Снять выделение';
    close.onclick = () => {
      stop();
      select(-1);
    };
    const head = document.createElement('strong');
    head.textContent = i + 1 + ' / ' + nodes.length + '  ·  ' + n.Kind;
    const info = document.createElement('pre');
    info.textContent = [
      n.Role,
      n.Line ? 'Стр ' + n.Line + ', столбец ' + n.Column : '',
      ...Object.entries(n.Props || {}).map(([k, v]) => k + ' = ' + v),
    ]
      .filter(Boolean)
      .join('\n');
    details.replaceChildren(close, head, info);
    locate(n.Line, n.Column);
    const left = x + n.cx * zoom,
      top = y + n.top * zoom;
    if (
      left - (n.w * zoom) / 2 < 0 ||
      left + (n.w * zoom) / 2 > canvas.clientWidth ||
      (left < details.offsetWidth + 25 && top + 40 > canvas.clientHeight - details.offsetHeight - 25)
    ) {
      x = canvas.clientWidth / 2 - n.cx * zoom;
    }
    if (top < 0 || top + 60 > canvas.clientHeight) y = canvas.clientHeight * 0.38 - n.top * zoom;
    transform();
  }
  function render() {
    const visible = [];
    height = 0;
    // Allocate non-overlapping intervals bottom up, then center the children.
    for (const n of nodes) {
      const parent = nodes[n.Parent];
      n.visible = !parent || (parent.visible && !parent.closed);
      if (!n.visible) continue;
      n.top = n.depth * 68;
      n.branch = 0;
      visible.push(n);
      height = Math.max(height, n.top + 43);
    }
    for (let i = visible.length - 1; i >= 0; i--) {
      const n = visible[i];
      n.space = Math.max(n.w + 21, n.branch);
      if (i > 0) nodes[n.Parent].branch += n.space;
    }
    width = nodes[0].space;
    nodes[0].cx = width / 2;
    for (const n of visible) {
      if (n.closed) continue;
      let at = n.cx - n.branch / 2;
      for (const c of n.children) {
        c.cx = at + c.space / 2;
        at += c.space;
      }
    }
    const svg = document.createElementNS('http://www.w3.org/2000/svg', 'svg');
    const fragment = document.createDocumentFragment();
    fragment.append(svg);
    for (const n of visible) {
      const parent = nodes[n.Parent];
      if (parent) {
        const path = document.createElementNS(svg.namespaceURI, 'path');
        const mid = n.top - 16;
        path.setAttribute(
          'd',
          'M' +
            parent.cx +
            ' ' +
            (parent.top + 35) +
            ' C' +
            parent.cx +
            ' ' +
            (mid + 7) +
            ' ' +
            n.cx +
            ' ' +
            (mid - 7) +
            ' ' +
            n.cx +
            ' ' +
            n.top,
        );
        svg.append(path);
      }
      const el = (n.el = document.createElement('div'));
      el.className = 'node';
      el.style.left = n.cx - n.w / 2 + 'px';
      el.style.top = n.top + 'px';
      el.style.width = n.w + 'px';
      el.style.height = '35px';
      el.style.setProperty(
        '--color',
        palette[category(n.Kind)][Number(document.documentElement.classList.contains('dark'))],
      );
      const button = document.createElement('button');
      button.textContent = n.Kind;
      if (!parent) button.prepend(icon('file'));
      if (n.label) {
        const value = document.createElement('span');
        value.textContent = n.label;
        button.append(value);
      }
      button.title = [
        n.Role,
        n.Line ? 'Строка ' + n.Line : '',
        ...Object.entries(n.Props || {}).map(([k, v]) => k + ' = ' + v),
      ]
        .filter(Boolean)
        .join('\n');
      button.onclick = () => {
        stop();
        select(n.i === selected ? -1 : n.i);
      };
      el.append(button);
      if (n.children.length) {
        const fold = document.createElement('button');
        fold.className = 'fold' + (n.closed ? '' : ' open');
        fold.textContent = n.closed ? '+' : '−';
        fold.title = n.closed ? 'Развернуть ветвь' : 'Свернуть ветвь';
        fold.onclick = () => {
          stop();
          select(-1);
          n.closed = !n.closed;
          render();
          fit(false);
        };
        el.append(fold);
      }
      fragment.append(el);
    }
    scene.replaceChildren(fragment);
  }
  function stop() {
    clearInterval(timer);
    timer = null;
    setIcon($('play'), 'play', 'Обойти дерево в глубину');
  }
  function step(delta) {
    if (!nodes.length) return;
    const i =
      selected < 0 ? (delta > 0 ? 0 : nodes.length - 1) : (selected + delta + nodes.length) % nodes.length;
    let redraw = false;
    for (let n = nodes[nodes[i].Parent]; n; n = nodes[n.Parent]) {
      if (n.closed) {
        n.closed = false;
        redraw = true;
      }
    }
    if (redraw) {
      render();
      fit();
      if (zoom < 0.78) scale(0.78);
    }
    select(i);
    if (i === nodes.length - 1) stop();
  }
  $('next').onclick = () => {
    stop();
    step(1);
  };
  $('prev').onclick = () => {
    stop();
    step(-1);
  };
  $('play').onclick = () => {
    if (timer) return stop();
    timer = setInterval(() => step(1), 1100);
    setIcon($('play'), 'pause', 'Пауза');
    step(1);
  };
  let expanded = false;
  $('unfold').onclick = () => {
    stop();
    select(-1);
    expanded = !expanded;
    for (const n of nodes) n.closed = !expanded && n.depth >= 3;
    setIcon(
      $('unfold'),
      expanded ? 'collapse' : 'unfold',
      expanded ? 'Свернуть до четырёх уровней' : 'Развернуть все ветви',
    );
    render();
    fit(false);
  };
  return function show(list) {
    expanded = false;
    setIcon($('unfold'), 'unfold', 'Развернуть все ветви');
    stop();
    select(-1);
    scene.replaceChildren();
    width = 0;
    nodes = [];
    if (!list?.length) return;
    for (const item of list) {
      const parent = nodes[item.Parent];
      const depth = parent ? parent.depth + 1 : 0;
      const text = label(item);
      const w = Math.ceil(31 + (item.Kind.length + text.length) * 8.5 + (text ? 7 : 0) + (parent ? 0 : 24));
      const n = { ...item, label: text, w, depth, i: nodes.length, closed: depth >= 3, children: [] };
      parent?.children.push(n);
      nodes.push(n);
    }
    render();
    fit(false);
  };
}
