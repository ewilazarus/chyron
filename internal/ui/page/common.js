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

// A topic as it is on the bar.
const line = rows => el('span', 'rows', ...[...rows].map(r => el('i', r === '1' ? 'on' : '')));
function cell(t) {
  const e = el('div', `item ${level(t.level)}`, ...(t.new && !t.rows ? [el('span', 'dot')] : []), icon(t.running ? 'f252' : t.icon), el('span', 'text', t.text));
  if (t.rows) e.append(line(t.rows));
  for (const name of ['new', 'stale']) e.classList.toggle(name, !!t[name]);
  e.topic = t;
  return e;
}
// The strip beside the dot is what is left of the bar when it is folded. The answer is its width. When there is no
// room for all, the urgent ones stay the longest and the oldest go first, as on the bar.
function strip(e, topics, space) {
  const cells = topics.map(cell), more = cell({ id: '+', text: '', new: true, level: 'urgent' });
  more.firstChild.remove();
  e.tucked = [];
  e.classList.add('tail');
  e.replaceChildren(...cells);
  for (let n = 1; e.offsetWidth > space && cells.length > 1; n++) {
    const i = cells.findLastIndex(c => c.topic.level !== 'urgent');
    const [gone] = cells.splice(Math.max(i, 0), 1);
    gone.remove();
    e.tucked.push(gone.topic.id);
    more.lastChild.textContent = `+${n}`;
    e.append(more);
  }
  return e.offsetWidth;
}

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
  // Even numbers, or the TV would be rounded to another pixel in the dot than on the bar.
  const even = n => 2 * Math.round(n / 2) + 'px';
  document.documentElement.style.setProperty('--dot', s.dot + 'px');
  document.documentElement.style.setProperty('--logo', even(Math.min(s.size * 1.2, s.dot / 2)));
  document.documentElement.style.setProperty('--home', even(s.size * 2.376));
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
