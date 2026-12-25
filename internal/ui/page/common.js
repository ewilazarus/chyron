// Text always goes in as text, never as HTML.
function el(tag, className, ...children) {
  const e = document.createElement(tag);
  e.className = className;
  e.append(...children);
  return e;
}
// An icon is a Nerd Font character, or its code: "f09b" is the GitHub cat.
function icon(value) {
  if (/^[0-9a-f]{4,5}$/i.test(value)) value = String.fromCodePoint(parseInt(value, 16));
  return el('span', 'icon', value || '');
}
const level = l => ['good', 'warn', 'urgent'].includes(l) ? l : 'info';
const ask = async (path, args = {}) => (await fetch(`/ui/${path}?` + new URLSearchParams(args))).json();

// Called from Go.
function look(s) {
  document.body.classList.toggle('top', s.top);
  document.documentElement.style.setProperty('--size', s.size + 'px');
  document.documentElement.style.setProperty('--row', s.row + 'px');
}
// Go sends the pointer, because hovering doesn't reach a window without focus. x is -1 when it left.
let hot = null, px = -1, py = -1, resting = 0;
// Resting on something new for a second marks it as seen, unless Go objects.
async function rested(e) {
  resting = 0;
  const t = e.topic ?? e.row;
  if (!t?.new || t.id === '+' || (e.row && !t.topic)) return;
  if (await ask('rest', { id: t.id })) {
    t.new = false;
    e.classList.remove('new');
  }
}
function pointer(x, y) {
  [px, py] = [x, y];
  const hit = x >= 0 ? document.elementFromPoint(x, y)?.closest('.item') ?? null : null;
  if (hit !== hot) { clearTimeout(resting); resting = 0; }
  if (hit && !resting) resting = setTimeout(rested, 1000, hit);
  if (hit === hot) return;
  hot?.classList.remove('hot');
  hit?.classList.add('hot');
  hot = hit;
}
const start = page => document.fonts.load('16px Symbols', '\uf09b').finally(() => ask('ready', { page }));
