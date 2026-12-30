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

// The buttons of a topic or a row are at its right end, and show while the pointer is on it.
const acts = t => el('span', 'acts', ...t.buttons.split('\n').map((name, n) => Object.assign(el('span', 'act', name), { n })));
const act = (e, row) => ask('act', { page: me, row: JSON.stringify(row), n: e.n });
// On the bar and the strip, a topic grows to make room for them, and the others move aside. While the pointer is there,
// none between it and the TV gets smaller again, because that would move what is below the pointer.
let grown = [], next = null, timer = 0, settling = false;
const extra = () => grown.reduce((sum, e) => sum + e.acts + 4, 0);
function reserve(cells) { // once they can be measured
  for (const e of cells) {
    if (!e.topic.buttons) continue;
    e.acts = e.querySelector('.acts').offsetWidth;
    e.wide = e.getBoundingClientRect().width;
    e.style.setProperty('--acts', e.acts + 'px');
    e.style.width = e.wide + 'px';
  }
}
const closing = 360, apart = 60; // how long a topic takes to get smaller, as in style.css, and how long the next one waits
function size(e, big, wait = 0) {
  e.classList.toggle('grown', big);
  e.classList.toggle('closing', !big);
  e.style.setProperty('--wait', wait + 'ms');
  e.style.width = e.wide + (big ? e.acts + 4 : 0) + 'px';
}
function grow(e) { // or none
  const cells = [...e?.parentNode?.children ?? []], stay = grown.filter(g => cells.indexOf(g) >= 0 && cells.indexOf(g) < cells.indexOf(e));
  const go = grown.filter(g => g !== e && !stay.includes(g)).reverse(); // towards the TV
  go.forEach((g, i) => size(g, false, i * apart));
  grown = e ? [...stay, e] : [];
  if (e) size(e, true);
  if (me === 'tip') sized(go.length && closing + go.length * apart);
}
// The topics were drawn again, and those that had grown are there at once.
function regrow(cells) {
  clearTimeout(timer);
  settling = false;
  grown = cells.filter(e => e.topic.buttons && grown.some(g => g.topic.id === e.topic.id));
  next = grown.at(-1) ?? null;
  for (const e of grown) {
    e.classList.add('still');
    size(e, true);
    e.offsetWidth;
    e.classList.remove('still');
  }
}
addEventListener('transitionend', event => { if (event.propertyName === 'width') pointer(px, py); }); // something else may be below it now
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
      if (e.topic) widths.set(t.id, e.wide ?? e.getBoundingClientRect().width);
      continue;
    }
    e.down = e.querySelector('.left').animate({ transform: ['none', 'scaleX(0)'] }, { duration: undoFor, fill: 'forwards' });
    if (old && old.playState !== 'finished') e.down.currentTime = old.currentTime;
    downs.set(key, e.down);
    e.down.finished.then(() => e.animate(e.row ? { height: [e.offsetHeight + 'px', 0], opacity: [1, 0] } : { width: [e.offsetWidth + 'px', 0], minWidth: [0, 0], padding: ['0 .8em', 0], opacity: [1, 0] }, { duration: 220, easing: 'cubic-bezier(.3,0,.1,1)', fill: 'forwards' }));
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
  if (t.buttons) e.append(acts(t));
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
  reserve(cells);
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
// Go shows a card about what the pointer is on, if there is more to say.
let told = '';
function tellSpot(hit) {
  if (!['bar', 'tip', 'list'].includes(me)) return;
  const of = hit?.topic ?? hit?.row, r = hit?.getBoundingClientRect(), left = me === 'tip' ? document.getElementById('tip').getBoundingClientRect().left : 0;
  const spot = JSON.stringify(of ? { id: of.id, text: of.text, index: of.index ?? 0, topic: me !== 'list' || !!of.topic, x: Math.round(r.left - left), w: Math.round(r.width), y: Math.round(r.top) } : {});
  if (spot === told) return;
  ask('over', { page: me, spot: told = spot });
}
// Go sends the pointer, because hovering doesn't reach a window without focus. x is -1 when it left.
let button = null; // of an action
let hot = null, hand = false, px = -1, py = -1;
function pointer(x, y) {
  const travels = Math.abs(x - px) > 6; // since the last time, about 30 ms ago
  [px, py] = [x, y];
  const at = x >= 0 ? document.elementFromPoint(x, y) : null, hit = at?.closest('.item') ?? null;
  const click = !!at?.closest('.item, .act, #gear, #home');
  if (click !== hand) ask('hand', { page: me, on: (hand = click) ? 1 : '' });
  if (me === 'bar' || me === 'tip') {
    const want = hit && (hit.topic.buttons ? hit : grown.at(-1) ?? null);
    // On its way to another topic, the pointer must not make this one grow and push that one away: it has to rest first.
    if (want !== next || settling && want && travels) {
      next = want;
      settling = true;
      clearTimeout(timer);
      timer = setTimeout(() => { settling = false; grow(want); }, 300);
    }
  }
  if (hit !== hot) {
    hot?.classList.remove('hot');
    if (hot?.down?.playState === 'paused') hot.down.play();
    if (hit?.down?.playState === 'running') hit.down.pause();
    hit?.classList.add('hot');
    hot = hit;
  }
  tellSpot(hit);
  const b = x >= 0 ? document.elementFromPoint(x, y)?.closest('.act') ?? null : null; // a row's buttons are only there now
  if (b === button) return;
  button?.classList.remove('on');
  b?.classList.add('on');
  button = b;
}
let me = '';
const start = page => { me = page; document.fonts.load('16px Symbols', '\uf09b').finally(() => ask('ready', { page })); };
