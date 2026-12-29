<p align="center">
  <img src=".github/banner.png" width="800" alt="A bar along the bottom of a screen, with a list of pull requests open above it" />
</p>

<h3 align="center"><img src=".github/icon.svg" width="28" align="absmiddle" alt="" />&nbsp; <code>chyron</code></h3>
<h6 align="center">A thin bar for whatever your scripts have to say.</h6>

<br/>

<p align="center">
  <a href="https://github.com/ewilazarus/chyron/actions/workflows/build.yml"><img src="https://github.com/ewilazarus/chyron/actions/workflows/build.yml/badge.svg?branch=main" alt="Build"></a>
  &nbsp;
  <a href="https://github.com/ewilazarus/chyron/releases/latest"><img src="https://img.shields.io/github/v/release/ewilazarus/chyron" alt="Latest release"></a>
</p>

<hr/>

`chyron` is a bar on the edge of your screen, like the one under the news on TV. Any script or system can put a line on it, with one command or
one HTTP request. It runs on macOS and Windows.

#### The problem it solves

Pull requests wait for a review, a backup fails, an agent needs an answer. Each one tells you in its own place, or in a notification that is
gone before you read it.

With `chyron` they share one quiet line that is always in sight. What's new is bright, what you've seen turns grey, and a click takes you there.

<details>
<summary><i>Table of contents</i></summary>
<br/>

- [Features](#features)
- [Installation](#installation)
- [Quick start](#quick-start)
- [Using the bar](#using-the-bar)
- [For tinkerers](#for-tinkerers)
- [Licence](#licence)
</details>

---

## Features

- 📰 **One line for everything** — anything that can run a command or make an HTTP request can post
- 📋 **Lists** — "PRs for review" opens into the pull requests, each with its own link
- ✨ **New or seen** — new topics are bright and have a dot until you click them
- 🔗 **Links and commands** — a click opens a page, or runs a command on your computer
- 🎨 **Icons and levels** — any [Nerd Font](https://www.nerdfonts.com/cheat-sheet) icon, and colors from info to urgent
- 🤫 **Out of your way** — it doesn't scroll, never takes the keyboard, and hides when there is nothing to show
- 🔒 **Private by default** — only your own computer can post, unless you open it to your network

---

## Installation

**Mac** (Apple silicon):

```sh
curl -fsSL https://raw.githubusercontent.com/ewilazarus/chyron/main/install.sh | sh
```

**Windows** (PowerShell):

```powershell
irm https://raw.githubusercontent.com/ewilazarus/chyron/main/install.ps1 | iex
```

To update, run `chyron update`, or use Settings → About. Version 0.1.0 doesn't have that yet: run the same line again instead.

---

## Quick start

With nothing to show, the bar hides itself. Post something and it appears:

```sh
chyron set hello --text "Hello"
```

Give it an icon and a level, or a list:

```sh
chyron set backup --text "Weekly backup finished" --icon f0a0 --level good
chyron set prs --text "PRs for review" --icon f09b --item "#114 Fix token refresh|https://example.com/114" --item "#117 Add export|https://example.com/117"
```

Posting to the same name replaces what was there. `chyron list` shows what is on the bar, and `chyron rm prs` takes something off.

---

## Using the bar

- **Click** a topic to open it, or to open its list. A list has a thin line below it, with a piece for each row: lit ones are new. What doesn't fit is behind **+N**, next to the gear.
- **Right-click** a topic, or a single row of a list, to mark it as unseen, dismiss it or mute it. Right-click the TV or an empty spot to
  mark everything as seen, or to fold or hide the bar.
- **The TV** at the end of the bar folds it into a dot, and a click on the dot opens it again. The ring around the dot has a piece for each
  topic: lit ones are new. Point at it to read what they are, and drag it to any corner of any screen. Urgent topics slide out for a moment.
- **What's new** glows on the bar when it arrives, and sends a ripple out of the dot. It does so again every 30 seconds, until you've seen it.
- **The gear** at the other end opens the settings, where you can also pick a light or dark theme, change the colors, and see what is muted and for how long.
- **⌃⌥⇧T** (Ctrl+Alt+Shift+T) hides and shows the bar. Settings → Shortcuts changes it, and has more.

Opening Chyron again always brings up its settings.

---

## For tinkerers

<details>
<summary><i>Post over HTTP</i></summary>
<br/>

Always send the whole topic: it replaces the one with the same id.

```sh
curl -X PUT http://127.0.0.1:7788/topics/prs -d '{
  "text": "PRs for review", "icon": "f09b",
  "items": [{"text": "#114 Fix token refresh", "url": "https://example.com/114", "note": "2h"}]
}'
curl http://127.0.0.1:7788/topics
curl -X DELETE http://127.0.0.1:7788/topics/prs
```

| Field | |
|---|---|
| `text` | required |
| `icon` | a [Nerd Font](https://www.nerdfonts.com/cheat-sheet) character or its code, such as `f09b` |
| `level` | `info` (default), `good`, `warn` or `urgent` |
| `url` | opened by a click, when there is no list |
| `run` | a shell command, run by a click instead of opening a link |
| `items` | `[{"text", "url" or "run", "icon", "note"}]`; an empty list removes the topic |
| `quiet` | `true` if this change is not news, such as progress |
| `ttl` | seconds until it disappears; a day by default, never for `urgent` |
| `stale_after` | seconds until it is dimmed as out of date |

</details>

<details>
<summary><i>Run a command with a click</i></summary>
<br/>

```sh
chyron set nightly --text "Nightly job failed" --level warn --run "my-jobs retry nightly"
chyron set jobs --text "2 failed jobs" --item "Retry import|run:my-jobs retry import" --item "Retry export|run:my-jobs retry export"
```

A click runs it in your login shell (`cmd` on Windows), in your home folder, with the topic's id in `CHYRON_TOPIC`. The icon
is an hourglass while it runs. If it fails, the last line it printed goes on the bar.

**Commands are accepted only from this computer**, whatever the settings say. Other machines can't post them, with or without the token,
and don't see them in the list of topics.

</details>

<details>
<summary><i>Post from other machines</i></summary>
<br/>

By default only this computer can post. Settings → Connection → *Accept from other machines* opens it to the network, and gives you the token that
others must send:

```sh
curl -X PUT http://my-mac:7788/topics/lab -H "Authorization: Bearer $TOKEN" -d '{"text": "Lab says hi"}'
```

The traffic is not encrypted. On a network you don't trust, use something like Tailscale. Web pages can never post.

</details>

<details>
<summary><i>What counts as new, and when dismissed topics come back</i></summary>
<br/>

A topic turns grey once you click it. A list stays new until every new row in it was clicked.

A topic is new when it first arrives, and when its text, level or link changes. A list is new when a row is added or its level gets worse, so a
count that goes down is not news.

A dismissed topic stays away until it has something new to say, or nothing was posted to it for a month.
Dismissing a list dismisses all its rows too: when a row is added, the list comes back with only what wasn't dismissed. If only its level
gets worse, it comes back with every row.

A single row can be dismissed too. It stays away for as long as the list keeps having it, and the list's own text doesn't change.

</details>

<details>
<summary><i>Use it in PowerShell scripts</i></summary>
<br/>

In PowerShell, a program with windows is not waited for. Pipe it to get its output and exit code: `chyron list | Out-Host`.

</details>

<details>
<summary><i>Where things are kept</i></summary>
<br/>

The app is in Applications on a Mac, with the command linked from `~/.local/bin`, and in `%LocalAppData%\Programs\chyron` on Windows.

Settings, topics, the token and a log are in `~/Library/Application Support/chyron` on a Mac and `%AppData%\chyron` on Windows.

</details>

<details>
<summary><i>Install a certain version, or by hand</i></summary>
<br/>

Set `CHYRON_VERSION` to pick a [release](https://github.com/ewilazarus/chyron/releases):

```sh
curl -fsSL https://raw.githubusercontent.com/ewilazarus/chyron/main/install.sh | CHYRON_VERSION=v0.1.0 sh
```

```powershell
$env:CHYRON_VERSION = 'v0.1.0'; irm https://raw.githubusercontent.com/ewilazarus/chyron/main/install.ps1 | iex
```

You can also download the program from there. It isn't signed with a paid certificate, so a copy downloaded in a browser gets a warning. The
lines above don't.

</details>

<details>
<summary><i>Build and develop</i></summary>
<br/>

On a Mac with the Command Line Tools, and Go or Nix, `./build.sh` makes `bin/Chyron.app` and `bin/chyron.exe`.

`go test ./...` runs the tests. `internal/topics` has the rules, `internal/bar` the bar's behaviour (neither needs a screen), `internal/api` the
HTTP side, and `internal/ui` the windows.

GitHub tests and builds every push. To release a version, push a tag: `git tag v1.2.3 && git push origin v1.2.3`.

The picture at the top is made from [`.github/banner.html`](.github/banner.html), which says how.

</details>

---

## Licence

Chyron is under the [MIT licence](LICENSE). The icons are Symbols Nerd Font 3.5.0, under the [MIT licence](https://github.com/ryanoasis/nerd-fonts/blob/master/LICENSE).
