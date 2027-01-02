# Architecture

Chyron is one program: a bar with news at the edge of the screen, and a small HTTP API on the same computer through which anything can put news
there. It is written in Go. The windows are web views, through [Wails](https://wails.io), and it runs on a Mac and on Windows.

To write a plugin, you only need [Writing a plugin](plugins.md).

## The idea in one picture

```mermaid
flowchart LR
  source["scripts, agents, CI"] -->|"HTTP, or chyron set"| api
  subgraph chyron [one process]
    api["internal/api"] --> topics["internal/topics: what there is"]
    topics -->|"something changed"| bar["internal/bar: what shows, where and when"]
    bar -->|"interface Windows"| ui["internal/ui: windows and pages"]
    ui -->|"clicks, pointer, sizes"| bar
    bar -->|"seen, dismissed"| topics
    plugins["internal/plugins: manifests"] --> ui
    settings["internal/settings"] --> ui
  end
  topics --> disk[("files")]
  ui --> page["page of a plugin, in a sandbox"]
```

Three rules explain most of the code:

1. **`topics` knows what there is, and nothing about the screen.** It is safe to use from several goroutines.
2. **`bar` decides everything about what shows, where and when, without touching a window.** It talks to an interface, so all of it is tested
   with a fake screen and a fake clock.
3. **`ui` and its pages only draw and measure.** A page knows how wide a text is. It tells Go, and Go decides.

## Words

| Word | |
|---|---|
| item | something with news: a text, maybe a level, link, command, buttons and detail |
| topic | a list of items, which is one entry on the bar |
| new, seen | an item is new until it was clicked. New ones are bright and glow |
| `+N` | what there is no room for |
| dot | the folded bar: only the TV, in a corner of the screen |
| strip, or tip | what shows beside the dot |
| card | says more about the item the pointer is on |
| renderer | what draws a card: Chyron itself, or a page of a plugin |
| pack | the pinned cards, which are drawn as one balloon |

In the code, an item by itself on the bar is a `topics.Topic` without `Items`.

## The packages

| Package | |
|---|---|
| `main.go` | reads the flags, loads everything from the disk, starts the API and then the windows. With arguments such as `set`, it is the command line |
| `internal/api` | the HTTP API, who may use it, and the token for other machines |
| `internal/command` | `chyron set`, `rm`, `topic` and `list`, which call the API |
| `internal/topics` | items and topics, what is new, dismissed or muted, when things run out, and the history of data for renderers |
| `internal/bar` | the behavior: order, what fits, the dot, lists, cards, pins, undo, glowing |
| `internal/ui` | the windows, their pages, the menu, the settings window, and what differs between Mac and Windows |
| `internal/plugins` | reads `plugin.json`, gives out the page of a renderer, checks the values of settings, and installs the plugins it knows |
| `internal/settings` | the settings, their limits, and applying a change or none of it |
| `internal/files` | writes files so that a crash leaves the old or the new one, never half of one |
| `internal/update` | installs the latest release with its own installer |

In `internal/bar`, each file has one subject:

| File | |
|---|---|
| `bar.go` | the types, the interface `Windows`, `Tick`, drawing, what fits, clicks, lists |
| `place.go`, `sort.go` | the places of items of plugins at the ends of the bar, and the order the user gave to their items |
| `dot.go` | the dot and the strip |
| `hover.go`, `sub.go` | lists that open when the pointer rests, and a list beside the one of `+N` |
| `card.go`, `actions.go` | the card for pointing, and its buttons |
| `pin.go`, `pack.go`, `savepins.go` | pinned cards, where they are and how they are resized, and bringing them back after a restart |
| `glow.go`, `undo.go`, `sweep.go` | asking for attention, "Undo", and "Dismiss all seen" |

## From a post to the screen

1. `PUT /items/cpu` reaches `api`. It refuses browsers and, without the token, other machines. Unknown fields are an error.
2. `topics` stores the item and decides whether it is news. `data` for a renderer goes to the history of the item. Then it calls its
   listeners.
3. The listener wakes the loop in `ui.go`, which calls `bar.Tick`.
4. `Tick` draws if something is due, but at most every 200 ms, and not while the pointer moves over the bar: a click has to hit what the user
   saw. `DrawBar` sends a frame with all topics to the page.
5. The page measures the topics and asks `/ui/fit`. Go answers which ones fit, and the page shows them and slides them into place.
6. The page tells Go where each one is now (`/ui/placed`), so that lists and cards can go along.
7. If a card of a plugin is open, its page is told that there is more, and reads only the new entries.

`Tick` returns how long it can wait until the next call. Nothing polls, except the pointer while the bar is there: it is read more often the
closer it is.

## Threads

- **`bar.Bar` belongs to one goroutine**, the loop in `ui.go`. Everything else gets there with `a.run(func() { … })`, which waits for the answer.
  Only `Changed` may be called from anywhere.
- The store has a lock, and never calls a listener while holding it.
- The main thread of AppKit must not wait for the loop, which may be waiting for AppKit. Calls from there start a goroutine.

## The windows

| Window | Page | |
|---|---|---|
| `bar` | `bar.html` | |
| `dot` | `dot.html` | the TV and its ring |
| `tip` | `tip.html` | the strip beside the dot |
| `list`, `sub` | `list.html` | the list of a topic or of `+N`, and the one beside it |
| `card1`, `card2`, … | `card.html` | one for pointing, one for each pinned card, and always a spare one |
| `ripple` | `ripple.html` | only on a Mac |
| settings | `settings.html` | made when it is opened |

- Go calls functions of a page, such as `render` (`call` in `internal/ui`). A page calls Go with `ask`, which is a request to `/ui/…`, handled in
  `pages.go`.
- `common.js` and `style.css` are shared by all pages. A page that declares a name that `common.js` has too would stay empty, and a test
  looks for that.
- The windows never take the focus. A web view without focus gets no hovering, so Go reads the pointer and sends it to the page
  (`PointBar` and the like). The pages mark what is hot themselves, and don't rely on `:hover`.
- Text from outside always goes in as text, never as HTML.

**Dragging.** The bar and the dot are moved natively, so they follow without delay (`dot_darwin.m`, `dot_windows.go`). Before the button goes down,
the page has told Go whether the pointer is on an item that can be sorted. Then a sideways drag belongs to the page, and everything else
moves the bar. On the strip, the page does all of it. Meanwhile the bar holds still, and nothing is drawn until the button is up.

## Cards and pins

- A card opens when the pointer rests on an item, and closes when it leaves. Chyron's own card has the detail, age and buttons. The card of a
  renderer is an empty one with the page of the plugin in it.
- **Pinning keeps the window.** The page would start again in another one. So the card that is pinned stays as it is, the spare window takes
  over for pointing, and a new spare is made.
- **All pinned cards are one balloon**, in the order of their items. It starts where the first item of the bar is. That is the same place on
  the bar and beside the dot, so nothing jumps when the bar folds. `pinSpots` in `pack.go` is all of that.
- Each window draws its part of the balloon: `Mark` tells it which sides are joined, and how high the line with the name of its item is.
- Once the user has resized a card, its page has no say in its size until it is unpinned.

## Plugins

A plugin is a folder with a manifest and one HTML file for each renderer. An item names its renderer, and its `data` is collected.

- `topics` keeps the history: the newest 2000 entries of an item, and at most 1 MB. It doesn't look inside. Each history has its own file,
  where new entries are added at the end.
- `card.html` puts the page in a frame and passes messages. `frame.js` comes before the page and is the object `chyron`.
- If the plugin isn't there, or its page doesn't start within a second, the item has the usual card. A post never fails because of that.
- Where an item goes (`place`, `beside_dot`) is a choice of the user, in the settings. Neither a post nor a manifest can make it. That and the settings a
  plugin declares are kept by item, and only what differs from the default. The page reads them together with the history.
- `install.go` has the list of plugins that can be installed. It gets the manifest and the pages of the latest release on GitHub into a folder beside the
  others, checks them, and only then swaps the folders. There is no checksum, so only plugins from who could also change Chyron may be in the list. One
  given with `--plugin` goes before an installed one with the same name.

**The sandbox.** A plugin may show what strangers wrote, such as log lines. So its page can do nothing but draw:

| Layer | Where |
|---|---|
| the frame has `sandbox="allow-scripts"`, and can't reach the page around it | `card.html` |
| a policy forbids loading or connecting to anything | `framePolicy` in `guard.go` |
| the page around it only allows frames from `/plugin/`, so the frame can't go elsewhere | `hostPolicy` in `guard.go` |
| requests from the frame, calls without Chyron's header, and the runtime of Wails are refused | `guard` in `guard.go` |
| messages from the frame are checked: known names and numbers, from that frame only | `card.html` |
| a page is read only from inside the folder of its plugin, and links out of it aren't followed | `plugins.go` |

`frames_test.go` and `guard_test.go` check these. A change to any of them needs a test with a real web view on both systems, because the two
differ in what a frame can reach.

## What is on the disk

In `~/Library/Application Support/chyron` on a Mac, and `%AppData%\chyron` on Windows:

| File | |
|---|---|
| `settings.json` | the settings. Flags of the command line are for one run, and never saved |
| `topics.json` | items, topics, what was seen, dismissed and muted |
| `history/*.jsonl` | the data of an item for its renderer: a line that says whose it is, and then a line for each entry |
| `plugins/` | a folder for each plugin that was installed in the settings |
| `pins.json` | pinned cards, and their sizes if the user has changed them |
| `order.json` | the order the user gave to items at the ends of the bar, by id |
| `token` | for other machines |
| `chyron.log` | of this run |

Changes are written at most once a second, and pins and the order at once. A file that can't be read is put aside as `.broken`, and never stops the app.

## Who may do what

- Only this computer can post, unless the user opens the port. Then other machines need the token.
- Web pages can never post, not even from this computer: anything a browser sent is refused.
- Commands (`run`) are only accepted from this computer, and other machines don't see them.
- A page shows which row or button was clicked, and never what to run. Go knows that.

## Mac and Windows

| | Mac | Windows |
|---|---|---|
| transparent windows (`rolls`) | yes: the bar unrolls from the dot, and cards for pointing have an arrow | no |
| native code | Objective-C through cgo | calls to `user32` and others, without cgo |
| corners | drawn by the pages | by the system, and off where pinned cards join |
| a new web view | | takes the keyboard, so Chyron gives it back |

Files that end in `_darwin` and `_windows` have the two versions of the same functions.

## Tests and builds

```sh
go vet ./... && go test ./...
GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...   # does the other half compile?
./build.sh                                             # bin/Chyron.app and bin/chyron.exe
```

- The tests of `bar` are where behavior belongs. `world` in `bar_test.go` has a fake screen and clock, and `pass` lets time go by as the app does.
- To try a build beside the Chyron you use, give it another home and port: `HOME=/tmp/try bin/Chyron.app/Contents/MacOS/chyron --addr 127.0.0.1:7799`.
- Every push is tested and built on both systems. A tag such as `v1.2.3` is also released.

## Where to change what

| To change | Look at |
|---|---|
| a field of an item | `topics.Item`, its checks in `put`, `itemFlags` in `command`, and the README and `SKILL.md` |
| when or where something shows | `internal/bar`, with a test first |
| how something looks | the page in `internal/ui/page`, and `style.css` for colors |
| a setting | `settings.go` with its check, `lookOf` in `ui.go`, and `settings.html` |
| what a plugin can do | `frame.js`, `card.html`, [Writing a plugin](plugins.md), and `api` in `plugins.go` if old plugins would break |
