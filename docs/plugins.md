# Writing a plugin

A plugin draws the cards of items: a chart, the last lines of a log, or whatever a page can show. This is all there is to know about it.

**It is experimental.** The format can still change, and a plugin of your own is loaded by hand.

For a finished one, see [Time series](https://github.com/ewilazarus/chyron-timeseries). It can be installed in Settings, under Plugins.

- [The parts](#the-parts)
- [A complete example](#a-complete-example)
- [The manifest](#the-manifest)
- [Settings](#settings)
- [Posting data](#posting-data)
- [The page](#the-page)
- [Size, pin and position](#size-pin-and-position)
- [Looking like Chyron](#looking-like-chyron)
- [What a page can't do](#what-a-page-cant-do)
- [While you work on it](#while-you-work-on-it)
- [What goes wrong](#what-goes-wrong)
- [Limits](#limits)
- [Before you share it](#before-you-share-it)

## The parts

| Part | Who makes it | |
|---|---|---|
| the manifest, `plugin.json` | you | names the plugin and its renderers |
| a page for each renderer | you | one HTML file that draws a card |
| a source | you, or anyone | posts items with data: a script, a cron job, an agent |
| the history | Chyron | collects the data of each item and gives it to the page |
| the card, pin and place | Chyron and the user | your page only fills the card |

The page never fetches anything. **The source posts data to an item, Chyron keeps it, and the page draws it.** A plugin can't start programs, so
the source runs by itself.

## A complete example

A folder `chart` with two files. `plugin.json`:

```json
{
  "api": 1,
  "name": "chart",
  "version": "1",
  "renderers": {
    "line": { "page": "line.html", "width": 360, "height": 180, "pin": true }
  }
}
```

`line.html`:

```html
<style>
  html, body { height: 100%; }
  body { margin: 0; padding: 4px 12px 12px; display: flex; flex-direction: column; }
  #last { font-weight: 600; }
  svg { flex: 1; min-height: 0; width: 100%; }
  path { fill: none; stroke: var(--info); stroke-width: 1.5; vector-effect: non-scaling-stroke; }
</style>
<div id="last"></div>
<svg viewBox="0 0 100 100" preserveAspectRatio="none"><path id="line"/></svg>
<script>
let values = [];
function draw() {
  const shown = values.slice(-120), low = Math.min(...shown), span = Math.max(...shown) - low || 1;
  document.getElementById('last').textContent = shown.length ? shown.at(-1) : 'No data yet';
  document.getElementById('line').setAttribute('d', shown.map((v, i) =>
    `${i ? 'L' : 'M'}${100 * i / Math.max(1, shown.length - 1)},${95 - 90 * (v - low) / span}`).join(''));
}
function add(entries) {
  values.push(...entries.map(e => e.v).filter(Number.isFinite));
  values = values.slice(-2000);
  draw();
}
chyron.start({
  show({ history }) { add(history); },
  add,
});
</script>
```

Quit Chyron, and start it with the folder:

```sh
chyron --plugin path/to/chart
```

Then post from another terminal:

```sh
chyron set cpu --text "CPU 41%" --renderer chart/line --data '[{"v": 30}, {"v": 55}, {"v": 41}]' --quiet
chyron set cpu --text "CPU 47%" --renderer chart/line --data '{"v": 47}' --quiet
```

Point at the item, and the chart is there. Click the pin, and it stays and goes on with each post.

## The manifest

`plugin.json` is at the top of the folder.

| Field | | |
|---|---|---|
| `api` | required | `1`. Chyron refuses a plugin that needs a newer one than it knows |
| `name` | required | `a-z`, `0-9` and `-`. Two plugins can't have the same |
| `version` | | such as `0.1.0`. To be installed by Chyron, it must be the tag of the release without its `v` |
| `renderers` | required | at least one, by name, with the same letters as above |
| `settings` | | what the user can choose, see [Settings](#settings) |

Each renderer has:

| Field | | |
|---|---|---|
| `page` | required | the HTML file, inside the folder |
| `width`, `height` | required | the size at first, in pixels |
| `pin` | `false` | whether the card can be pinned |
| `history` | `"disk"` | `"memory"` never writes the data to the disk. Use it for anything private, such as what somebody said |

Fields that Chyron doesn't know are ignored. An item names a renderer as `plugin/renderer`, such as `chart/line`.

## Settings

A plugin can have settings. Chyron shows them under Settings, Plugins, and **the user sets them for each item**; there is nothing for all items at once.

```json
"settings": [
  { "name": "grid", "type": "toggle", "label": "Show the grid", "default": true },
  { "name": "range", "type": "choice", "label": "Goes back", "default": "", "options": [
    { "value": "", "label": "Automatic" }, { "value": "3600", "label": "1 hour" } ] },
  { "name": "rows", "type": "number", "label": "Rows at most", "default": 5, "min": 1, "max": 20 }
]
```

- All of `name`, `type`, `label` and `default` are required. Names have the same letters as above. `min` and `max` can be left out.
- Your page gets the value of every setting for its item, as `settings` in `show`, and again in `settings(values)` when the user changes one while the card is open.
- The values are always valid: what the user hasn't set, or what you no longer accept, has its default.
- **A setting is for how an item looks.** What the data means, such as a limit, belongs in the data.
- Chyron 3.6 has no settings, and then `settings` is `undefined`.

## Posting data

Any item can have a renderer, on the bar or in a topic. Two fields are for it, and the others work as for every item (see the
[README](../README.md)):

| Field | |
|---|---|
| `renderer` | `chart/line` |
| `data` | any JSON, for the page. Chyron doesn't look inside |

```sh
curl -X PUT http://127.0.0.1:7788/items/cpu -d '{"text": "CPU 41%", "renderer": "chart/line", "data": {"v": 41}, "quiet": true}'
```

- **`data` is added** to what the item has. Everything else is replaced, so send `text` and `renderer` each time.
- **A list is several entries.** To send one entry that is a list, put it in another list: `[[1, 2]]`.
- **Post with `quiet`** if it is often. A changed `text` is news otherwise, and the item glows each time. `data` alone never is.
- **An item goes after a day** without a post, unless it is urgent or has another `ttl` (in seconds), and its history goes with it.
- The history also goes when the item is removed, and when its renderer changes. It stays when the item is dismissed.
- `data` without a `renderer` is refused.
- On the command line, `--data @reading.json` reads the data from a file, so nothing needs quoting.
- Put a time into your entries if you need one. Chyron doesn't add it.
- To change an entry, such as "checking…" into an answer, send another one with the same id of your own, and let the page show the latest.
- Give the item a `detail` too. Who doesn't have the plugin sees that.

A source that posts the load of a Mac or Linux machine every 5 seconds:

```sh
while sleep 5; do
  load=$(LC_ALL=C uptime | sed 's/.*averages*: *//; s/[, ].*//')
  chyron set load --text "Load $load" --renderer chart/line --data "{\"v\": $load}" --quiet
done
```

## The page

Chyron puts a small script before your page, so the object `chyron` is there. Call `chyron.start` once, within a second, with the functions you
need. All of them are optional.

```js
chyron.start({
  show({ item, history, theme, pinned, settings }) {}, // once, first. history has all entries, the oldest first
  add(entries) {},                           // new ones
  change(item) {},                           // the item was posted again
  look(theme) {},                            // at the start, and when the colors or the size of the text change
  settings(values) {},                       // the user changed one. It gets all of them
  pin(pinned) {},                            // the user pinned the card, or unpinned it
  pointer(x, y) {},                          // where the pointer is in your page, and -1, -1 when it leaves
});
chyron.resize(width, height); // ask for another size
chyron.act(n);                // do the nth of the item's actions, counted from 0
```

**`item`** has `id`, `topic` (empty if it is on the bar by itself), `text`, `icon`, `level` (`info`, `good`, `warn` or `urgent`), `detail`, `stale`, `since` (when it changed, in
milliseconds) and `actions`, which are only the names. Links and commands stay with Chyron.

**`theme`** has `dark`, `size` (of the text, in pixels) and `variables`, which are also there as CSS variables.

- **The page lives as long as its card.** It starts when the card opens, and is gone when it closes, with its timers. The next time, `show` gets
  the history again, so keep nothing in the page that matters.
- **`history` can be empty.** Have something to say then.
- **`history` can have 2000 entries.** Draw what fits, and drop old ones that you keep, or a pinned card grows for days.
- **Entries can be anything**, also from an older version of your source. Skip what you don't understand.
- **Put text in as text** (`textContent`), not as HTML.
- **Use `pointer` for tooltips and highlights**, and not `:hover` or `mousemove`, which often don't reach a window without focus. Clicks do arrive.
- `act` can only do what was posted with the item, as its buttons do in the usual card. It opens a link or runs a command, and closes the card
  unless that is pinned.

## Size, pin and position

- Your page fills the card, except for 8 pixels at the top that always stay empty. They are added to the height you ask for.
- `chyron.resize` changes the size while the card is open. A card has at least 120 × 40 pixels, with the empty ones, and at most the screen.
- **The user can resize a pinned card.** From then on `resize` does nothing until it is unpinned. So let the page fit any size, and draw again on
  the `resize` event of `window` if you need to.
- With `"pin": true`, the pin is in the top right corner. Until the card is pinned, it covers 28 pixels from the right and 20 from the top of your page, so keep those free of anything important.
- Chyron puts the icon and text of the item above every pinned card, so your page doesn't have to repeat them. Several are side by side, and equally high.
- Pins and sizes are kept when Chyron restarts, as long as the item is there.

**Where the item goes is up to the user**, and a plugin can't ask for it. It is under Settings, Plugins, for each item that is added there. Right-click an item for a
short way to it. In `settings.json` it looks like this, where an item in a topic is `topic/item`:

```json
"plugins": { "chart": { "items": { "cpu": { "place": "gear", "beside_dot": true, "settings": { "rows": 8 } } } } }
```

| | |
|---|---|
| `place` | `tv` is next to the TV, `gear` next to the gear, and `line` or nothing is in line with everything else |
| `beside_dot` | the item, and its pinned card, also show while the bar is folded into the dot |

An item in a topic has no place of its own, and `beside_dot` is then only for its pinned card.

Items at the TV or the gear can be dragged into another order, and pinned cards follow it. The text of items with a renderer has a tint of its own on the bar, unless they
are urgent.

## Looking like Chyron

Your page has the background of the card, Chyron's font and the color of its text. These variables are always right for the theme and the
colors the user has chosen:

| Variable | |
|---|---|
| `--text`, `--seen`, `--dim` | text: normal, less, and least important |
| `--bg`, `--line` | the background of the card, and lines |
| `--ink` | white or black as three numbers, for a tint: `rgb(var(--ink) / 9%)` |
| `--info`, `--good`, `--warn`, `--urgent` | the levels |
| `--brand`, `--icon` | Chyron's blue, and icons |
| `--size` | the size of the text, such as `13.5px` |

CSS follows a change by itself. A canvas doesn't, so draw it again in `look`.

Leave 12 pixels at the sides and the bottom. Cut lists off at whole lines. Move little, and nothing if the user wants that
(`prefers-reduced-motion`).

## What a page can't do

It runs in a sandbox, because it may show what strangers wrote.

- **It can't load anything**: no requests, no scripts, styles, fonts or images from other files, also not from its own folder. Everything has to
  be in the one file. Images and fonts can be `data:` addresses.
- It can't store anything: no `localStorage`, no cookies.
- It can't open links or windows, send forms, show an `alert`, or use `eval`.
- It can't reach Chyron, other cards, or files. All it has is the object `chyron`.
- It doesn't get the keyboard, because Chyron's windows never take it.

With a library or a framework, build it into the one file. Most bundlers can do that.

## While you work on it

- **The page is read each time a card opens.** Save it, point at the item again, and you see the change. A change to `plugin.json` needs a restart.
- **Use a Chyron of its own**, beside the one you have:

  ```sh
  HOME=/tmp/try /Applications/Chyron.app/Contents/MacOS/chyron --addr 127.0.0.1:7799 --plugin path/to/chart
  curl -X PUT http://127.0.0.1:7799/items/cpu -d '{"text": "CPU", "renderer": "chart/line", "data": [{"v": 1}, {"v": 3}]}'
  ```

- **Or a browser**, for its developer tools. Put this before your page, in a copy:

  ```html
  <style>:root { --bg: #17181f; --text: #e9ebf2; --dim: #6b7083; --info: #6ea8fe; } html { background: var(--bg); color: var(--text); }</style>
  <script>
  const chyron = {
    start(on) {
      on.show?.({ item: { id: 'cpu', text: 'CPU', actions: [] }, history: [{ v: 30 }, { v: 55 }, { v: 41 }], theme: { dark: true, size: 13.5 }, pinned: false });
      setInterval(() => on.add?.([{ v: Math.round(100 * Math.random()) }]), 1000);
    },
    resize(w, h) { console.log('resize', w, h); },
    act(n) { console.log('act', n); },
  };
  </script>
  ```

- The log is `chyron.log`, in the folder that Settings can open.
- Try it with no data, with 2000 entries, with a very long text, light and dark, as small and as large as it gets, and pinned beside another card.

## What goes wrong

| What you see | Why |
|---|---|
| the usual card instead of yours | The plugin isn't loaded, or its page didn't call `chyron.start` within a second, often because of an error in the script. The log says which |
| `chyron is already running` | Quit it first. Plugins are loaded at the start |
| the plugin is gone after a restart or an update | `--plugin` is for one run. Give it each time. One that was installed in the settings is always there |
| `plugin in …` in the log | Something is wrong with `plugin.json`, and it says what |
| nothing new in an open card | The post had no `data`, or it went to another item |
| the item glows all the time | Post with `quiet` |
| the history is empty | The item ran out, was removed, or its renderer changed |
| `bad JSON: unknown field` | A field is misspelt. Chyron refuses what it doesn't know |
| `resize` does nothing | The user has resized the card |

## Limits

| | |
|---|---|
| entries of an item | the newest 2000, and at most 1 MB |
| items with data | 100 |
| one post | 1 MB |
| time to call `chyron.start` | 1 second |
| size of a card | 120 × 40 pixels, up to the screen |
| actions of an item | 8 |

## Before you share it

- Settings can only install the plugins that are in a list in Chyron itself (`List` in `internal/plugins/install.go`), from the latest release on GitHub. For any other, people need the folder, and start Chyron with `--plugin`.
- Say which items your source posts, how often, and what is in the data. It is written to the disk unless the renderer has `"history": "memory"`.
- Never put passwords or tokens into `data`, a `text` or a `detail`.
- Other machines can post to your renderer if the user allows them to. Treat all data as written by a stranger.

How Chyron does all of this is in [Architecture](architecture.md).
