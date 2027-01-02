// This comes before the page of a plugin, which is in a frame that can't reach anything else. See card.html.
const chyron = (() => {
  let handlers = null;
  const say = (type, ...args) => parent.postMessage({ type, args }, '*');
  addEventListener('message', event => {
    if (event.source !== parent) return;
    const { type, args } = event.data;
    if (type === 'look') {
      const [theme] = args, root = document.documentElement;
      for (const [name, value] of Object.entries(theme.variables)) root.style.setProperty(name, value);
      root.style.colorScheme = theme.dark ? 'dark' : 'light';
    }
    handlers?.[type]?.(...args);
  });
  return Object.freeze({
    // show({ item, history, theme, pinned, settings }), add(entries), settings(values), change(item), look(theme), pin(pinned), pointer(x, y)
    start(on) { handlers = on; say('started'); },
    resize(width, height) { say('resize', width, height); },
    act(n) { say('act', n); },
  });
})();
