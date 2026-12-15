import { icon, setIcon } from './icons.js';
import { editor } from './editor.js';
import { viewer } from './tree.js';
import { examples } from './examples.js';

const $ = (id) => document.getElementById(id);
const source = editor('input'),
  output = editor('output'),
  input = source.input;
const showTree = viewer(source.locate);
const from = $('from'),
  to = $('to'),
  auto = $('auto'),
  sem = $('semantic');
const tabs = document.querySelectorAll('[data-tab]');
const phases = {
  lex: 'Лексический анализ',
  parse: 'Синтаксический анализ',
  translate: 'Построение IR',
  sem: 'Семантический анализ',
  codegen: 'Генерация кода',
};
let name = 'main.c',
  result = {},
  tab = 'AST',
  textView = false,
  dirty = false,
  delay,
  controller,
  toastTimer,
  back;
const connection = new EventSource('/live');
connection.onerror = () => {
  if (!document.hidden) toast('Нет соединения с транслятором');
};
function toast(msg) {
  $('toast').textContent = msg;
  $('toast').hidden = false;
  clearTimeout(toastTimer);
  toastTimer = setTimeout(() => ($('toast').hidden = true), 2800);
}
function element(tag, text) {
  const el = document.createElement(tag);
  if (text != null) el.textContent = text;
  return el;
}
function download(text, filename) {
  const a = element('a');
  a.download = filename;
  a.href = URL.createObjectURL(new Blob([text], { type: 'text/plain;charset=utf-8' }));
  a.click();
  setTimeout(() => URL.revokeObjectURL(a.href), 3000);
}
async function copy(text) {
  try {
    await navigator.clipboard.writeText(text);
    toast('Скопировано');
  } catch {
    toast('Браузер запретил доступ к буферу обмена');
  }
}
function language(sel) {
  const lang = sel.value === 'go' ? 'Go' : 'C';
  const badge = sel.parentNode.querySelector('b');
  badge.className = sel.value;
  badge.textContent = lang.toUpperCase();
  sel.parentNode.querySelector('span').textContent = lang;
}
function closeMenus() {
  for (const button of [$('examples'), $('options')]) {
    button.nextElementSibling.hidden = true;
    button.setAttribute('aria-expanded', 'false');
  }
}
for (const button of [$('examples'), $('options')]) {
  button.onclick = () => {
    const menu = button.nextElementSibling,
      open = menu.hidden;
    closeMenus();
    menu.hidden = !open;
    button.setAttribute('aria-expanded', String(open));
  };
}
document.addEventListener('click', (e) => {
  if (!e.target.closest('.popup')) closeMenus();
});
$('theme').onclick = () => {
  const dark = document.documentElement.classList.toggle('dark');
  setIcon($('theme'), dark ? 'sun' : 'moon');
  render();
};
$('font').onchange = () => document.documentElement.style.setProperty('--size', $('font').value + 'px');
$('open').onclick = () => $('file').click();
$('file').onchange = () => {
  load($('file').files[0]);
  $('file').value = '';
};
document.ondragover = (e) => e.preventDefault();
document.ondrop = (e) => {
  e.preventDefault();
  load(e.dataTransfer.files[0]);
};
async function load(file) {
  if (!file) return;
  if (file.size > 262144) return toast('Максимальный размер файла — 256 КиБ');
  const lang = /\.go$/i.test(file.name) ? 'go' : /\.[ch]$/i.test(file.name) ? 'c' : from.value;
  try {
    const code = new TextDecoder('utf-8', { fatal: true }).decode(await file.arrayBuffer());
    replace(code, lang, file.name);
  } catch {
    toast('Не удалось прочитать файл. Используйте UTF-8.');
  }
}
function replace(code, lang, filename = 'main.' + lang) {
  closeMenus();
  if (dirty && input.value && !confirm('Заменить текущий код? Несохранённые изменения будут потеряны.'))
    return;
  dirty = false;
  back = null;
  name = filename;
  from.value = lang;
  to.value = lang === 'c' ? 'go' : 'c';
  input.value = code;
  input.scrollTop = input.scrollLeft = 0;
  input.setSelectionRange(0, 0);
  source.cursor();
  run();
}
for (const [lang, title, code] of examples) {
  const b = element('button', title);
  b.prepend(element('b', lang === 'c' ? 'C' : 'Go'));
  b.onclick = () => replace(code, lang);
  $('samples').append(b);
}
$('clear').onclick = () => {
  if (!input.value) return;
  if (!confirm('Очистить исходный код?')) return;
  input.value = '';
  dirty = false;
  changed();
  input.focus();
};
$('copySrc').onclick = () => copy(input.value);
$('copyOut').onclick = () => copy(result.Code);
$('saveSrc').onclick = () => {
  download(input.value, name);
  dirty = false;
};
$('saveOut').onclick = () => download(result.Code, $('resultname').textContent);
$('swap').onclick = () => {
  if (!result.Code && !back) return;
  if (back) {
    [input.value, name, dirty] = back;
    back = null;
  } else {
    back = [input.value, name, dirty];
    input.value = result.Code;
    name = $('resultname').textContent;
    dirty = true;
  }
  [from.value, to.value] = [to.value, from.value];
  input.setSelectionRange(0, 0);
  source.cursor();
  run();
};
function extension(filename, lang) {
  return filename.replace(/\.[^.]*$/, '') + '.' + lang;
}
function status(text, state = '') {
  const bar = $('status');
  bar.className = state;
  bar.replaceChildren(icon(state === 'failure' ? 'alert' : state ? 'clock' : 'check'), text);
}
function display(data = {}, pending = '') {
  result = data;
  const issues = data.Errors || [];
  const error = issues[0];
  $('count').textContent = data.Tokens?.length || '';
  $('errors').textContent = issues.length || '';
  $('time').textContent =
    data.Millis == null ? '' : data.Millis.toLocaleString('ru', { maximumFractionDigits: 2 }) + ' мс';
  $('time').previousElementSibling.hidden = data.Millis == null;
  $('semState').textContent = 'Семантика ' + (sem.checked ? 'включена' : 'отключена');
  $('copyOut').disabled = $('saveOut').disabled = !data.Code;
  $('swap').disabled = !data.Code && !back;
  $('copySrc').disabled = $('saveSrc').disabled = $('clear').disabled = !input.value;
  output.paint(data.Code || '');
  const msg = $('message');
  msg.hidden = !!data.Code;
  msg.replaceChildren();
  source.paint(input.value);
  if (error) {
    status('Ошибок — ' + issues.length, 'failure');
    issues.forEach((e) => source.highlight(e.Pos?.Line));
    msg.append(
      icon('alert'),
      element('strong', phases[error.Phase] || 'Ошибка трансляции'),
      element('span', error.Message),
    );
    const b = element('button', 'Показать диагностику');
    b.onclick = () => {
      tab = 'Errors';
      render();
      jump(error.Pos);
    };
    msg.append(b);
  } else if (pending) {
    status(pending, 'pending');
    msg.textContent = pending;
  } else {
    status('Трансляция выполнена');
    msg.textContent = 'Генератор вернул пустой файл';
  }
  render();
}
function changed() {
  back = null;
  clearTimeout(delay);
  controller?.abort();
  if (!input.value.trim()) return display({}, 'Ожидание исходного кода');
  display({}, auto.checked ? 'Ожидание ввода…' : 'Запустите трансляцию');
  if (auto.checked) delay = setTimeout(run, 450);
}
async function run() {
  clearTimeout(delay);
  controller?.abort();
  language(from);
  language(to);
  $('filename').textContent = name;
  $('resultname').textContent = extension(name, to.value);
  if (!input.value.trim()) return display({}, 'Ожидание исходного кода');
  const current = (controller = new AbortController());
  const body = { source: input.value, from: from.value, to: to.value, name, noSem: !sem.checked };
  display({}, 'Трансляция…');
  try {
    const res = await fetch('/translate', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(body),
      signal: current.signal,
    });
    if (!res.ok) throw Error(await res.text());
    const data = await res.json();
    if (!current.signal.aborted) display(data);
  } catch (e) {
    if (!current.signal.aborted)
      display({
        Errors: [
          { Message: e instanceof TypeError ? 'Нет соединения. Перезапустите CGoTranslator.' : e.message },
        ],
      });
  }
}
input.oninput = () => {
  dirty = true;
  changed();
};
$('run').onclick = run;
from.onchange = () => {
  name = extension(name, from.value);
  back = null;
  run();
};
to.onchange = () => {
  back = null;
  run();
};
sem.onchange = run;
auto.onchange = () => {
  if (auto.checked) run();
  else if (!result.Code && !result.Errors) changed();
};
function jump(pos) {
  if (!pos?.Line) return;
  $('analysis').classList.remove('full');
  setIcon($('expand'), 'expand', 'На весь экран');
  input.focus();
  source.locate(pos.Line, pos.Column);
}
function issueText(e) {
  const p = e.Pos;
  return [
    (phases[e.Phase] || 'Ошибка') + (p?.Line ? ' · ' + p.File + ':' + p.Line + ':' + p.Column : ''),
    e.Message,
    e.Hint,
  ]
    .filter(Boolean)
    .join('\n');
}
function dump() {
  if (tab === 'Tokens')
    return result.Tokens?.map((t) => [t.Line, t.Column, t.Kind, JSON.stringify(t.Text)].join('\t')).join(
      '\n',
    );
  if (tab === 'Errors') return result.Errors?.map(issueText).join('\n\n');
  if (tab === 'Log') return result.Log;
  return result[tab + 'Dump'];
}
$('export').onclick = () => download(dump(), name + '.' + tab.toLowerCase() + '.txt');
function render() {
  for (const t of tabs) {
    const active = t.dataset.tab === tab;
    t.classList.toggle('active', active);
    t.setAttribute('aria-pressed', String(active));
  }
  const panel = $('data'),
    tree = ['AST', 'IR'].includes(tab);
  const graph = tree && !textView && result[tab]?.length;
  panel.replaceChildren();
  panel.hidden = !!graph;
  $('graph').hidden = $('walk').hidden = $('unfold').hidden = !graph;
  $('view').hidden = !tree;
  $('view').disabled = !result[tab]?.length;
  setIcon($('view'), textView ? 'tree' : 'text', textView ? 'Показать схему' : 'Показать текст дерева');
  $('export').disabled = !dump();
  showTree(graph ? result[tab] : null);
  if (graph) return;
  if (tab === 'Tokens' && result.Tokens?.length) {
    const table = element('table'),
      head = table.createTHead().insertRow();
    for (const name of ['№', 'Строка', 'Столбец', 'Тип', 'Лексема']) head.append(element('th', name));
    const body = table.createTBody();
    result.Tokens.forEach((t, i) => {
      const row = body.insertRow();
      for (const v of [
        i + 1,
        t.Line,
        t.Column,
        t.Kind,
        t.Text === '\n' ? '↵ (автоматическая точка с запятой)' : t.Text,
      ])
        row.insertCell().textContent = v;
      row.onclick = () => jump(t);
      row.tabIndex = 0;
      row.onkeydown = (e) => {
        if (e.key === 'Enter') jump(t);
      };
    });
    panel.append(table);
  } else if (tab === 'Errors' && result.Errors?.length) {
    for (const e of result.Errors) {
      const b = element('button');
      b.className = 'issue';
      const [label, ...rest] = issueText(e).split('\n');
      b.append(element('b', label), rest.join(' '));
      if (e.Pos?.Line) b.append(element('pre', input.value.split('\n')[e.Pos.Line - 1]));
      b.onclick = () => jump(e.Pos);
      panel.append(b);
    }
  } else if (dump()) panel.append(element('pre', dump()));
  else {
    const empty = element('div');
    empty.className = 'empty';
    if (result.Errors?.length) {
      empty.textContent = 'Этап не завершён';
      const b = element('button', 'Показать диагностику');
      b.onclick = () => {
        tab = 'Errors';
        render();
      };
      empty.append(b);
    } else if (result.Millis == null) empty.textContent = 'Здесь появятся данные трансляции';
    else empty.textContent = tab === 'Errors' ? 'Ошибок нет' : 'Нет данных';
    panel.append(empty);
  }
  panel.scrollTop = panel.scrollLeft = 0;
}
for (const t of tabs)
  t.onclick = () => {
    tab = t.dataset.tab;
    render();
  };
$('status').onclick = () => {
  tab = 'Errors';
  render();
};
$('view').onclick = () => {
  textView = !textView;
  render();
};
$('expand').onclick = () => {
  const full = $('analysis').classList.toggle('full');
  setIcon($('expand'), full ? 'shrink' : 'expand', full ? 'Свернуть' : 'На весь экран');
};
document.onkeydown = (e) => {
  if (e.key === 'Escape') {
    closeMenus();
    if ($('analysis').classList.contains('full')) $('expand').click();
  }
  if (!(e.ctrlKey || e.metaKey)) return;
  const id = { Enter: 'run', KeyO: 'open', KeyS: 'saveSrc' }[e.code];
  if (id) {
    e.preventDefault();
    $(id).click();
  }
};
const resize = $('resize');
function split(height) {
  const main = document.querySelector('main');
  const total = main.clientHeight - 32;
  main.style.setProperty('--split', (Math.max(145, Math.min(height, total - 175)) / total) * 100 + '%');
}
resize.onpointerdown = (e) => resize.setPointerCapture(e.pointerId);
resize.onpointermove = (e) => {
  if (resize.hasPointerCapture(e.pointerId)) split(e.clientY - $('editors').getBoundingClientRect().top - 9);
};
resize.onkeydown = (e) => {
  if (e.key === 'ArrowDown' || e.key === 'ArrowUp')
    split($('editors').clientHeight + (e.key === 'ArrowDown' ? 20 : -20));
};
window.onbeforeunload = (e) => {
  if (dirty && input.value) {
    e.preventDefault();
    e.returnValue = true;
  }
};
replace(examples[0][2], 'c');
