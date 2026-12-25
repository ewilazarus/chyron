// An icon is a Nerd Font character, or its code: "f09b" is the GitHub cat.
function icon(value) {
  const el = document.createElement('span');
  el.className = 'icon';
  if (value) el.textContent = /^[0-9a-f]{4,5}$/i.test(value) ? String.fromCodePoint(parseInt(value, 16)) : value;
  return el;
}
