# Chyron: design

**Status: approved 2026-12-25.** "(call)" marks a choice Claude made that was not discussed.

## Intent

A thin bar on the edge of the screen that shows what your automations and systems have to say, so
their results are seen without going to look. The trigger was Orca automations: Orca marks a run "completed" even when the
job itself failed. The homelab is a second use. **Chyron knows about neither**: it shows whatever is posted to it.

## Goals

- One self-contained desktop app for macOS and Windows, written in Go, with the same look on both.
- Anything that can make an HTTP request can put information on the bar.
- Related things are grouped: "3 PRs for review" is one entry that opens a list.
- Everything on it can be a link.
- What is new stands out from what has been seen.

**Non-goals:** scrolling (tried in the prototype and dropped: it was only a way to fit everything in, and it was the main CPU
cost); Linux; a server in the lab; syncing topics, mutes or settings between computers; the sources themselves
(PRs, Orca, lab), which are separate scripts made later.

**It has failed if** it takes keyboard focus, shows old information as if it were current, or uses more than minimal CPU.

## Approaches considered

1. **One Go app with the API inside (chosen).** Each computer runs its own. Nothing else to run; it works offline. The
   cost is that each computer has its own topics and mutes.
2. An app plus a small service in the lab, shared by both computers. Rejected: it should be self-contained.
3. ntfy as the transport. Rejected with 2, and its messages are small for lists.
4. A native app per system. Allowed, since only the look must match, but it means building everything twice. Small
   platform-specific files inside the one app cover the differences.

Built with Wails v3 (3.2.0 in the prototype), one HTML/CSS page per window.

## The bar

- Borderless on both systems: no title bar, buttons, shadow, Dock or taskbar icon.
- It floats: round corners (fully round ends on a Mac, the system's own on Windows 11, square before that) and 4 pixels free around it. The ones at the edge are part of its height, so it
  takes no more room than a bar without them. A thin line separates the topics.
- On top of other windows, on every desktop, but below the Mac's Dock and menu bar, so these still slide out. It never takes focus.
- **Nothing scrolls.** Topics sit side by side from the left, and each keeps its place while it exists. The one under the pointer is
  highlighted, and the cursor is a pointing hand on whatever can be clicked.
- A topic is a Nerd Font icon, if it has one, and its text. The font is built in.
- Chyron's own icon, a small TV, is at the left end and opens the repository on GitHub, and a gear that opens the settings at the right end.
- Urgent topics come first, with red text.
- **When they don't all fit**, some collapse into "+N" at the right end, which opens as a list. Seen topics collapse before new ones,
  oldest first; urgent ones last. If a new topic is in there, "+N" is marked as new.
- **Click:** a topic with a list opens it, above the bar at the bottom or below it at the top. A topic with only a link opens the
  link. The list closes on a choice, a second click, or shortly after the pointer
  leaves.
- With nothing to show, the bar hides itself. It returns with the next topic.
- If its screen is unplugged, it moves to the main screen, and goes back when the screen returns (call).

## New and seen

Colour says what kind of news it is (`level`); **brightness and a dot say whether it is new**, so the two never compete (call).

```
 new  ● 󰊤 4 PRs for review      bright icon and text, after a dot in the level's colour
 seen   󰊤  4 PRs for review      grey icon and text; warnings keep a coloured icon
```

- When something new arrives, a tint behind it fades out once, over about a second. That is the only movement on the bar.
- **Only a click on what is new makes it seen** (decided by the user). Hovering does not, and neither does opening a list: each new row
  keeps its dot until it is clicked, and the topic is new until all of them were. A level that got worse is seen by opening the
  list. "Mark all as seen" is in the right-click menu.
- **What counts as new.** Without a list: a new topic, or a changed text, level or link. With a list: a new topic, a row added, or
  a level that got worse. A list's headline changing is not news by itself, so reviewing a PR takes 4 down to 3 quietly.
- On the bar, a list has no dot but a thin line below it, with a piece for each row, at most 12. The pieces of new rows are lit, and turn
  grey as the rows are clicked. All are lit if only the level got worse.
- In an open list, the new rows carry the dot. Rows are told apart by link, or by text when they have none.
- A source can send `"quiet": true` for changes that are not news, such as progress.
- Seen or not survives a restart.

## Right-click menu

On a topic:

- **Dismiss** (**Dismiss list** for a list, which goes with all its rows; on a row of an open list also **Dismiss** and **Mute**, for that row), **Mute for 1 hour / until tomorrow / until I unmute**

Always:

- **Mark all as seen**, **Hide bar** (with its shortcut), **Muted ▸** (click a topic or a row to unmute it), **Quit**

It is the system's own menu, so it looks native on each (call). The settings are not in it: the gear on the bar opens them, and so does
opening Chyron again.

## Settings window

A normal window with a sidebar: General, Appearance (theme, size, colors), Shortcuts, Connection, Muted and About. On a Mac the sidebar reaches up behind the window's
buttons; Windows keeps its title bar, with Chyron's icon. Changes apply at once, with no Save button (call).

| Setting | Default |
|---|---|
| Screen | the main one |
| Edge | bottom |
| Height, text size | 32, 13.5 |
| Show over full-screen apps | on for Mac, off for Windows, where they are mostly games (call) |
| Shortcut to hide or show | ⌃⌥⇧T / Ctrl+Alt+Shift+T |
| Shortcuts to open the settings, and to mark all as seen | none |
| Start at login | off |
| Theme | dark; light, or the system's (call) |
| Colour of each level | the theme's own |
| Port | 7788 |
| **Who can post** | only this computer / also other machines, with the token |
| Token | shown only when the network is on, its end only: Copy, and Replace |

It can also copy an example request, send a test topic, and open the settings folder and the log. Muted lists
what is muted, what ends soonest first, with a menu that shows when it ends and changes that. Unmuting can be undone. About has the
version, the developer and the repository. It looks for an
update only when asked, and installs it the way `chyron update` does.

Settings are a readable JSON file in the user's config folder (`chyron/settings.json`). A broken file is kept aside, and the
defaults are used (call). `-addr` and the other command-line flags override it for one run.

## API

`PUT /topics/{id}` creates or replaces a topic. The source always sends the whole topic, list included.

| Field | |
|---|---|
| `text` | required; the source writes it, count included |
| `icon` | a Nerd Font character or its code, such as `f09b` |
| `level` | `info` (default), `good`, `warn`, `urgent` |
| `url` | opened on click when there is no list |
| `run` | a shell command, run on click instead of opening a link; only accepted from this computer |
| `items` | `[{text, url or run, icon, note}]`; an empty list removes the topic |
| `quiet` | true if this change is not news; default false |
| `ttl` | seconds until it disappears; default 24 hours, and none for `urgent` |
| `stale_after` | seconds until it is dimmed as out of date; default never |

`GET /topics` lists them, `DELETE /topics/{id}` removes one. Bad requests get a 400 that says what is wrong.

- **Dismissed or muted topics.** A dismissed topic stays away until its content changes (it is forgotten after a month without a post), so a source that repeats itself does
  not bring it back. Clicking an urgent topic dismisses it as well as opening it. A list is dismissed with all its rows. It comes back when
  a row is added, without the dismissed ones, or with every row when only its level gets worse. A single row can be
  dismissed from its right-click menu: it stays away until the source drops it and adds it again, and the last one takes the list with it.
  The headline is the source's, so it may count rows that were dismissed; sources do better
  to leave the count out, because the line below the topic shows it. A mute is by topic id, and new content does not lift it.
  A row can be muted too, by its link or text: unlike a dismissed one, it also stays away when the source adds it again.
- Topics, dismissals, mutes and what has been seen survive a restart. Time spent closed counts towards `ttl`.
- **Limits** (call): 1 MB a request, 200 topics, 200 items each.

## Command

The same program, for scripts. It talks to the running app and exits with an error if there is none.

```
chyron set prs --text "3 PRs for review" --icon f09b --item "#114 Fix token|https://…"
chyron rm prs
chyron list
chyron            # starts the bar; if one is running, opens its settings and exits
```

## Safety

- Listens on `127.0.0.1` unless the user opens it to the network (`0.0.0.0`).
- This computer posts without a password. Other machines must send `Authorization: Bearer <token>`. The token is made on first
  use and stored readable by the user only.
- Requests from browsers are refused always, and so are local ones under a foreign host name.
- Links may use any scheme except `file`, `javascript`, `data`, `vbscript`, Windows paths, and `shell`, `ms-msdt` and `search-ms`. Topic text is shown as text, never as HTML.
- **Commands** (added 2026-12-25 at the user's request) are accepted from this computer only, even with the token, and are not shown to other machines. Programs here can run commands anyway, so this gives them nothing new. The page never sends a command back; the app runs the one it stored, and only if it is the one that was shown.
- The traffic is not encrypted. The settings window says so beside the network option, and suggests Tailscale.

## Known facts from the prototype

- Wails needs `/wails/runtime.js` loaded in a page before Go can call into it.
- Hover does not reach an unfocused window, so Go reads the pointer position. The Mac also needs `acceptsFirstMouse`.
- `MacWindowCornerTypeSquare` is what removes the rounded corners.
- **CPU must be minimal** (the user's requirement). On the M3 Pro, a still bar used about 1% of one core, and added little or nothing
  measurable to the Mac's window drawing. Scrolling added about 20%, because any running animation makes macOS redraw 60 times a second.
  So nothing may animate except the one-second fade. The remaining 1% was polling: the page must be told of changes instead of
  asking every second, and the pointer read less when far from the bar and not at all when it is hidden. **Limit: 0.5% of one core on
  average with nothing happening** (call).

## Still to prove

- ~~Windows~~ tried on 2026-12-25 on Windows 11 at 100% scaling: borderless, on top, above the taskbar, clicks, menu and start keep the
  keyboard where it was, steps aside for full-screen apps, about 0.1% CPU at rest. Still open: mixed display scaling, two screens.
- Posting from a second machine through the Mac's firewall.

## Testing

Automatic tests for the topic rules (replace, expiry, stale, new and seen, dismiss, mute, what collapses, restart), the API, who is allowed in, the settings file
and the command. The windows are checked by hand on both systems from a short written list.

## Order of work (call)

1. Windows trial of the prototype.
2. Topics, storage, API and command, with tests.
3. The bar, new and seen, "+N" and lists, meeting the CPU limit.
4. Right-click menu, mutes, settings window.
5. Start at login, and packaging: a Mac app and a Windows executable, both unsigned at first.

The prototype's code is thrown away or rewritten as each part is reached.
