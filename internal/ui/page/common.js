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

// The theme is light, dark or system.
const systemDark = matchMedia('(prefers-color-scheme: dark)');
let wanted = 'dark';
function theme(name) {
  wanted = name;
  document.documentElement.classList.toggle('light', name === 'light' || name === 'system' && !systemDark.matches);
}
systemDark.addEventListener('change', () => theme(wanted));
// Called from Go.
function look(s) {
  theme(s.theme);
  document.documentElement.classList.toggle('see-through', s.rolls);
  document.documentElement.style.setProperty('--size', s.size + 'px');
  document.documentElement.style.setProperty('--row', s.row + 'px');
  document.documentElement.style.setProperty('--radius', s.radius + 'px');
  for (const [name, value] of Object.entries(s.colors)) document.documentElement.style.setProperty('--' + name, value); // empty removes it
}
// Go sends the pointer, because hovering doesn't reach a window without focus. x is -1 when it left.
let hot = null, hand = false, px = -1, py = -1;
function pointer(x, y) {
  [px, py] = [x, y];
  const at = x >= 0 ? document.elementFromPoint(x, y) : null, hit = at?.closest('.item') ?? null;
  const click = !!at?.closest('.item, #gear, #home');
  if (click !== hand) ask('hand', { page: me, on: (hand = click) ? 1 : '' });
  if (hit === hot) return;
  hot?.classList.remove('hot');
  hit?.classList.add('hot');
  hot = hit;
}
let me = '';
const start = page => { me = page; document.fonts.load('16px Symbols', '\uf09b').finally(() => ask('ready', { page })); };
