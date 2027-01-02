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
// With "Reduce motion" in the system's settings, things fade or are just there, and nothing moves. Go has its own: see calm.
const calm = matchMedia('(prefers-reduced-motion: reduce)');
const ask = async (path, args = {}, headers = {}) => (await fetch(`/ui/${path}?` + new URLSearchParams(args), { headers: { 'X-Chyron': 1, ...headers } })).json();

// What was dismissed can come back for a while. "Undo" is as wide as what was there, so nothing moves before it goes.
const widths = new Map(), downs = new Map(), undoFor = 4000; // as in undo.go
const arrow = '<svg viewBox="0 0 16 16"><path d="M6 3 2.8 6.2 6 9.4M3 6.2h6.4a3.6 3.6 0 0 1 0 7.2H7"/></svg>';
function undo(t) {
  const e = el('div', 'item undo', el('span', 'back'), el('span', 'text', 'Undo'), el('span', 'left'));
  e.firstChild.innerHTML = arrow;
  if (widths.has(t.id)) e.style.width = widths.get(t.id) + 'px';
  e.topic = t;
  return e;
}
// Its line runs out, also when everything is drawn again meanwhile, and stands still while the pointer is there.
function count(cells) {
  for (const e of cells) {
    const t = e.topic ?? e.row, key = JSON.stringify([t.id, e.row && !t.topic ? [t.item, t.text] : '']), old = downs.get(key);
    if (!t.undo) {
      downs.delete(key);
      if (e.topic) widths.set(t.id, e.getBoundingClientRect().width);
      continue;
    }
    e.down = e.querySelector('.left').animate({ transform: ['none', 'scaleX(0)'] }, { duration: undoFor, fill: 'forwards' });
    if (old && old.playState !== 'finished') e.down.currentTime = old.currentTime;
    downs.set(key, e.down);
    e.down.finished.then(() => e.animate(calm.matches ? { opacity: [1, 0] } : e.row ? { height: [e.offsetHeight + 'px', 0], opacity: [1, 0] } : { width: [e.offsetWidth + 'px', 0], minWidth: [0, 0], padding: ['0 .8em', 0], opacity: [1, 0] }, { duration: 220, easing: 'cubic-bezier(.3,0,.1,1)', fill: 'forwards' }));
  }
}
// Called from Go, for the TV on the bar and in the dot: after "Dismiss all seen" it is an "Undo", and a circle runs out.
function undoSeen(left, held) {
  const home = document.getElementById('home'), length = 2 * Math.PI * 18.8; // as the ring of the dot
  home.classList.toggle('undoing', left >= 0);
  if (left < 0) return;
  let e = home.querySelector('.again');
  if (!e) {
    home.append(e = el('div', 'again'));
    e.innerHTML = arrow + '<svg viewBox="0 0 44 44"><circle cx="22" cy="22" r="18.8"/><circle cx="22" cy="22" r="18.8"/></svg>';
  }
  const circle = e.querySelector('circle:last-child');
  circle.getAnimations().forEach(a => a.cancel());
  circle.style.strokeDasharray = length;
  const a = circle.animate({ strokeDashoffset: [0, length] }, { duration: undoFor, fill: 'forwards' });
  a.currentTime = undoFor - left;
  if (held) a.pause();
}
// A topic as it is on the bar.
const piece = r => ({ i: 'on info', g: 'on good', w: 'on warn', u: 'on urgent' })[r] ?? '';
const line = rows => el('span', 'rows', ...[...rows].map(r => el('i', piece(r))));
function cell(t) {
  if (t.undo) return undo(t);
  const e = el('div', `item ${level(t.level)}`, ...(t.new && !t.rows ? [el('span', 'dot')] : []), icon(t.running ? 'f252' : t.icon), el('span', 'text', t.text));
  if (t.rows) e.append(line(t.rows));
  for (const name of ['new', 'stale', 'plugin']) e.classList.toggle(name, !!t[name]);
  e.topic = t;
  return e;
}
// The strip beside the dot is what is left of the bar when it is folded. The answer is its width. When there is no
// room for all, the newest go first, then those that are always there, and the urgent ones last.
function strip(e, topics, space) {
  const cells = topics.map(cell), more = cell({ id: '+', text: '', new: true, level: 'urgent' });
  more.firstChild.remove();
  e.tucked = [];
  e.classList.add('tail');
  e.replaceChildren(...cells);
  for (let n = 1; e.offsetWidth > space && cells.length > 1; n++) {
    const plain = cells.findLastIndex(c => c.topic.level !== 'urgent' && !c.topic.beside), i = plain < 0 ? cells.findLastIndex(c => c.topic.level !== 'urgent') : plain;
    const [gone] = cells.splice(Math.max(i, 0), 1);
    gone.remove();
    e.tucked.unshift(gone.topic.id);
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
// Go shows a card about what the pointer is on, if there is more to say.
let told = '', above = () => 0; // how much of a list's page is above the list, where its window doesn't show it
function tellSpot(hit) {
  if (!['bar', 'tip', 'list', 'sub'].includes(me)) return;
  const of = hit?.topic ?? hit?.row; // where it will be, not where it is while it slides
  const spot = JSON.stringify(of ? { id: of.id, text: of.text, index: of.index ?? 0, topic: !hit.row || !!of.topic, x: hit.offsetLeft, w: hit.offsetWidth, y: hit.row ? Math.round(hit.getBoundingClientRect().top - above()) : 0 } : {});
  if (spot === told) return;
  ask('over', { page: me, spot: told = spot });
}
// Go is told where the topics are, so that an open list or a card goes along with its own.
const placed = (cells, first) => ask('placed', { page: me, at: JSON.stringify({ ...first, ...Object.fromEntries([...cells].map(e => [e.topic.id, { X: e.offsetLeft, W: e.offsetWidth }])) }) });
// Called from Go. The item with the card looks as if the pointer were still there.
let carded = null;
function markCard(s = carded) {
  carded = s;
  for (const e of document.querySelectorAll('.item')) {
    const of = e.topic ?? e.row;
    e.classList.toggle('told', !!s && !!of && of.id === s.id && of.text === s.text && (of.index ?? 0) === s.index);
  }
}
// Go sends the pointer, because hovering doesn't reach a window without focus. x is -1 when it left.
let button = null; // of an action, on a card
let hot = null, hand = 0, px = -1, py = -1;
let hovered = () => {}; // the bar has its own
function pointer(x, y) {
  [px, py] = [x, y];
  const at = x >= 0 ? document.elementFromPoint(x, y) : null, hit = at?.closest('.item') ?? null;
  const shape = +(at?.closest('.edge')?.dataset.shape ?? !!at?.closest('.item, .act, #gear, #home')); // as in native_darwin.go
  if (shape !== hand) ask('hand', { page: me, on: (hand = shape) || '' });
  if (hit !== hot) {
    hot?.classList.remove('hot');
    if (hot?.down?.playState === 'paused') hot.down.play();
    if (hit?.down?.playState === 'running') hit.down.pause();
    hit?.classList.add('hot');
    hot = hit;
  }
  hovered(hit);
  tellSpot(hit);
  const b = at?.closest('.act') ?? null;
  if (b === button) return;
  button?.classList.remove('on');
  b?.classList.add('on');
  button = b;
}
// What has its place at an end of the bar can be dragged to another one among its neighbours there, on the bar and beside the
// dot. On the bar, Go says when that starts, because anything else there moves the bar.
let me = '', down = null, sort = null, released = true, begun = null;
addEventListener('mousedown', () => released = false, true);
addEventListener('mouseup', () => released = true, true);
const far = event => !!down && Math.hypot(event.screenX - down.screenX, event.screenY - down.screenY) >= 5;
const neighbours = e => e?.topic?.at && !e.topic.undo ? [...e.parentElement.children].filter(o => o.topic.at === e.topic.at) : [];
function sortFrom() {
  const item = down?.target.closest?.('.item'), all = neighbours(item).map(e => ({ e, x: e.offsetLeft, w: e.offsetWidth })).sort((p, q) => p.x - q.x);
  if (all.length < 2 || released) return void ask('sort'); // a quick one can be over before it starts
  sort = { item, all, row: item.parentElement, from: all.findIndex(o => o.e === item) };
  sort.row.classList.add('sorting');
  item.classList.add('held');
}
addEventListener('mousemove', event => {
  const pressed = event.buttons & 1;
  if (!sort && me === 'tip' && pressed && far(event) && Math.abs(event.screenX - down.screenX) > Math.abs(event.screenY - down.screenY) && neighbours(down.target.closest('.item')).length > 1) {
    begun = ask('sort/start');
    sortFrom();
  }
  if (!sort) return;
  if (!pressed) return sortTo(null); // the button came up somewhere else
  const { all, from } = sort, mine = all[from], last = all.at(-1), gap = 5;
  const dx = Math.max(all[0].x - mine.x, Math.min(event.screenX - down.screenX, last.x + last.w - mine.x - mine.w));
  sort.to = from;
  all.forEach((o, i) => {
    const left = i < from && mine.x + dx < o.x + o.w / 2, right = i > from && mine.x + mine.w + dx > o.x + o.w / 2;
    sort.to += right - left;
    o.e.style.transform = i === from ? `translateX(${dx}px)` : left || right ? `translateX(${(left - right) * (mine.w + gap)}px)` : '';
  });
});
addEventListener('mouseup', () => { if (sort) sortTo(sort.to); });
// to is the place in the row, and null is back to where it was.
async function sortTo(to) {
  const { all, from, item, row } = sort, ids = all.map(o => o.e.topic.id), moved = to !== null && to !== undefined && to !== from;
  sort = null;
  item.classList.remove('held');
  const back = () => { for (const o of all) o.e.style.transform = ''; };
  if (!moved) back();
  setTimeout(() => { // by then, a new order has been drawn
    if (sort) return;
    back();
    row.classList.remove('sorting');
  }, moved ? 600 : 200);
  await begun; // or its end could come first
  if (!moved) return void ask('sort');
  ids.splice(to, 0, ...ids.splice(from, 1));
  ask('sort', { ids: JSON.stringify(document.body.classList.contains('right') ? ids.reverse() : ids) }); // from the TV to the gear
}
const start = page => { me = page; document.fonts.load('16px Symbols', '\uf09b').finally(() => ask('ready', { page })); };
