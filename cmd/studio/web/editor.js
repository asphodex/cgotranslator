const keywords = new Set(
  'while unsigned for if else do return break continue sizeof typedef const static extern union enum struct func package import var type switch case default range go map defer interface select chan goto fallthrough'.split(
    ' ',
  ),
);
const types =
  /^(?:void|bool|_Bool|byte|size_t|char|short|long|signed|double|float(?:32|64)?|u?int(?:(?:8|16|32|64)(?:_t)?)?|string|rune|true|false|nil)$/;
const pattern =
  /\/\/[^\n]*|\/\*[\s\S]*?(?:\*\/|$)|"(?:\\.|[^"\\\n])*"?|'(?:\\.|[^'\\\n])*'?|`[^`]*`?|#\w+|<\w+\.h>|\b(?:0x[\da-fA-F]+|\d+(?:\.\d+)?(?:[eE][-+]?\d+)?)\b|[\p{L}_][\p{L}\d_]*/gu;
function color(word, s, end) {
  if (word.startsWith('/')) return 'comment';
  if ('"\'`<'.includes(word[0])) return 'str';
  if (word[0] === '#' || keywords.has(word)) return 'kw';
  if (types.test(word)) return 'type';
  if (/^\d/.test(word)) return 'num';
  if (/^\s*\(/.test(s.slice(end))) return 'fn';
  return '';
}

export function editor(id) {
  const box = document.getElementById(id),
    pre = box.querySelector('.code'),
    lines = box.querySelector('.lines');
  const input = box.querySelector('textarea');
  const scroll = input || pre;
  function sync() {
    lines.scrollTop = scroll.scrollTop;
    if (input) {
      pre.scrollTop = input.scrollTop;
      pre.scrollLeft = input.scrollLeft;
    }
  }
  scroll.onscroll = sync;
  function paint(text) {
    const frag = document.createDocumentFragment();
    let row;
    function line() {
      row = document.createElement('div');
      frag.append(row);
    }
    line();
    function append(str, cls) {
      if (!str) return;
      str.split('\n').forEach((part, i) => {
        if (i) line();
        if (!part) return;
        if (!cls) {
          row.append(part);
          return;
        }
        const span = document.createElement('span');
        span.className = cls;
        span.textContent = part;
        row.append(span);
      });
    }
    let end = 0;
    for (const m of text.matchAll(pattern)) {
      append(text.slice(end, m.index));
      end = m.index + m[0].length;
      append(m[0], color(m[0], text, end));
    }
    append(text.slice(end));
    lines.textContent = Array.from({ length: frag.childElementCount }, (_, i) => i + 1).join('\n');
    pre.replaceChildren(frag);
    sync();
  }
  function locate(line, col) {
    pre.querySelector('.mark')?.classList.remove('mark');
    const row = pre.children[line - 1];
    if (!row) return;
    row.classList.add('mark');
    const top = row.offsetTop;
    if (top < scroll.scrollTop || top + row.offsetHeight > scroll.scrollTop + scroll.clientHeight)
      scroll.scrollTop = top - scroll.clientHeight / 3;
    const before = input.value
      .split('\n')
      .slice(0, line - 1)
      .join('\n');
    const offset = before.length + (line > 1 ? 1 : 0);
    let chars = 0,
      bytes = 0;
    for (const c of row.textContent) {
      if (bytes >= col - 1) break;
      bytes += new TextEncoder().encode(c).length;
      chars += c.length;
    }
    input.setSelectionRange(offset + chars, offset + chars);
    cursor();
  }
  function cursor() {
    const prefix = input.value.slice(0, input.selectionStart).split('\n');
    document.getElementById('position').textContent =
      'Стр ' + prefix.length + ', Стлб ' + (prefix.at(-1).length + 1);
  }
  if (input) {
    input.onkeydown = (e) => {
      if (e.key === 'Tab' && !e.shiftKey) {
        e.preventDefault();
        document.execCommand('insertText', false, '\t');
      }
    };
    input.onclick = () => locate(0);
    for (const ev of ['click', 'input', 'keyup', 'select']) input.addEventListener(ev, cursor);
  }
  return {
    input,
    paint,
    locate,
    cursor,
    highlight(line) {
      pre.children[line - 1]?.classList.add('problem');
    },
  };
}
