<p align="center">
  <img src=".github/banner.png" width="800" alt="A bar along the bottom of a screen, with a list of pull requests open above it" />
</p>

<h3 align="center"><img src=".github/icon.svg" width="28" align="absmiddle" alt="" />&nbsp; <code>chyron</code></h3>
<h6 align="center">A thin bar for whatever your scripts have to say.</h6>

<p align="center"><a href="https://ewilazarus.github.io/chyron/"><b>Try it in your browser</b></a></p>

<br/>

<p align="center">
  <a href="https://github.com/ewilazarus/chyron/actions/workflows/build.yml"><img src="https://github.com/ewilazarus/chyron/actions/workflows/build.yml/badge.svg?branch=main" alt="Build"></a>
  &nbsp;
  <a href="https://github.com/ewilazarus/chyron/releases/latest"><img src="https://img.shields.io/github/v/release/ewilazarus/chyron" alt="Latest release"></a>
</p>

<hr/>

**Your scripts, servers and AI agents finally have somewhere to talk to you.** Chyron is a thin bar on the edge of your screen, like the one
under the news on TV. Anything that can run a command or send an HTTP request can put a line on it.

```sh
chyron set tests --text "Tests passed" --level good
```

That's the whole integration: no account, no cloud, nothing to configure. It runs on macOS and Windows.

<p align="center"><img src=".github/demo.svg" width="100%" alt="A new item glows on the bar. A click folds the bar into a dot. When a backup fails, the dot sends out a ripple, and the item stays beside it. With the pointer there, everything new shows, and a click opens the bar again." /></p>

#### Why not just a notification?

A notification is gone before you've read it, and ten of them are noise. On Chyron, each subject has **one line that stays, and changes** as
things change. What's new is bright, what you've seen turns grey, and a click takes you there.

<details>
<summary><i>Table of contents</i></summary>
<br/>

- [What you can do with it](#what-you-can-do-with-it)
- [Installation](#installation)
- [Recipes](#recipes)
- [Using the bar](#using-the-bar)
- [Reference](#reference)
- [License](#license)
</details>

---

## What you can do with it

**📣 Put anything on it**

- **Items** with an icon, a link and a level, from *good* to *urgent*, each with its own color
- **Topics:** "PRs for review" opens into a list of items, and is there only while it has any
- **Details:** point at an item and a card says more about it, and how old it is
- **Buttons:** the card can have several, such as opening the agent *or* the pull request
- **Commands:** a click can run one, so "Nightly job failed" can also be the way to retry it
- **Progress** that updates quietly, and dims by itself if the script behind it dies

**👀 Notice what matters**

- **New items glow** when they arrive, and again every 30 seconds until you've seen them. You can change how often, or have them glow only once or never
- **Only real news counts:** a topic lights up for a new item, not because one went away
- **In the order it came:** the oldest is next to the TV, and nothing changes places while you clear things. Only what's urgent goes first
- **Dismiss, mute or mark as unseen** any item, or a whole topic. Mute for an hour, until tomorrow or for good
- **A dismissed item stays away** until it has something new to say

**🫥 Forget it's there**

- **It respects Reduce motion:** with that on in your system's settings, things fade instead of moving
- **Fold it into a dot** that sits in any corner of any screen, and sends out a ripple when something is new
- **It never takes the keyboard,** doesn't scroll, and can hide when there is nothing to show
- **Shortcuts** hide it, fold it or mark everything as seen from any app

**🎨 Make it yours**

- Light, dark or like the system, with your own colors, height, text size and margin
- Top or bottom, left or right, on the screen you choose

**🔒 Keep it private**

- Only your own computer can post, unless you open it to your network with a token
- Nothing leaves your computer. It only looks for updates when you ask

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

The bar is empty at first, so give it something:

```sh
chyron set hello --text "Hello"
```

If you'd rather not see it while it's empty, turn off Settings → Behavior → Stay when there is nothing to show.

To update, run `chyron update`, or use Settings → About.

---

## Recipes

#### Know when a long command is done

```sh
make test &&
  chyron set tests --text "Tests passed" --level good ||
  chyron set tests --text "Tests failed" --level warn
```

Posting to the same name replaces what was there, so you always see the latest result and never a pile of old ones.

#### See the pull requests that wait for you

Give the topic a name and an icon, once:

```sh
chyron topic prs --text "PRs for review" --icon f09b
```

Then, with the [GitHub CLI](https://cli.github.com), run this every few minutes, for example with `cron`:

```sh
gh search prs --review-requested=@me --state=open --sort created --order asc --json number,title,url \
  --jq 'map({id: .url, text: "#\(.number) \(.title)", url})' |
  curl -fsS -X PUT http://127.0.0.1:7788/topics/prs/items -d @-
```

New ones light up, and the topic hides when nothing is left to review.

#### Collect things in a topic

Anything can add to a topic, one item at a time. If the topic isn't there, it's made:

```sh
chyron set import --topic jobs --text "Import failed" --level warn --run "my-jobs retry import"
chyron set export --topic jobs --text "Export done" --level good
chyron rm export --topic jobs
```

`chyron topic jobs --text "Nightly jobs"` gives it a better name than "jobs", before or after. The topic has the color of the worst thing in
it that you haven't seen.

#### Let your AI agent tell you when it's done, or stuck

This repository has a [skill](SKILL.md) that teaches agents to use the bar well. For Claude Code:

```sh
mkdir -p ~/.claude/skills/chyron
curl -fsSL https://raw.githubusercontent.com/ewilazarus/chyron/main/SKILL.md \
  -o ~/.claude/skills/chyron/SKILL.md
```

Then ask for it: *"Run the migration, and put the progress on my chyron."* Any other agent that can run commands can read the same file.

#### Fix it with a click

```sh
chyron set nightly --text "Nightly job failed" --level warn --run "my-jobs retry nightly"
```

A click runs the command. The icon is an hourglass meanwhile, and if it fails, the reason goes on the bar.

#### Give it more than one button

An agent has reviewed a pull request. Do you want to talk to the agent, or see the pull request?

```sh
chyron set review-114 --text "Review of #114 done" --level good \
  --detail "2 comments, **1 blocking**" \
  --action Agent --run "my-agent open 114" \
  --action PR --url "https://github.com/me/app/pull/114"
```

Point at the item, and a card shows the detail and the buttons. Clicking the item itself does the first one. It's the same for an item in a topic.

#### Show progress without the noise

```sh
chyron set deploy --text "Deploying: 2 of 5" --quiet --stale-after 600
chyron set deploy --text "Deployed" --level good --ttl 3600
```

The steps are `--quiet`, so only the result lights up. If the updates stop for ten minutes, the item dims.

#### Hear from your other machines

Turn on Settings → Connection → *Accept from other machines*, and a server at home can post too:

```sh
curl -X PUT http://my-mac:7788/items/backup \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"text": "Backup failed", "level": "urgent"}'
```

---

## Using the bar

| | |
|---|---|
| **Click an item** | Opens its link, or runs its command |
| **Point at a topic** | Opens its list. A click does it at once |
| **Point at an item** | Opens a card with its detail, its buttons and how long ago it changed |
| **The line under a topic** | Has a piece for each item, in the color of its level. It turns grey once you've seen it |
| **Right-click an item or a topic** | Mark it as unseen, dismiss it or mute it. An item's buttons are there too |
| **Undo** | Stands in for what you dismissed, for four seconds. A click brings it back |
| **The TV** | Folds the bar into a dot. Click the dot to open it again |
| **The dot** | Its ring has a piece for each item or topic. Point at it to see what's new, and click that as you would on the bar. What's urgent stays beside it until you've seen it. Drag it to any corner |
| **Right-click the TV** | Mark everything as seen, dismiss all that you've seen, fold or hide the bar, or quit. After dismissing all, the TV is the Undo |
| **Drag the bar** | Moves it to the top or the bottom, also of another screen |
| **The order** | The oldest is next to the TV, and in a list next to the bar. New things line up last, and so does what comes back after you dismissed it. What's urgent goes first |
| **+N** | Holds the newest, when there's no room for them. They move up as you clear the older ones. A topic in it has its line upright, and opens beside the list |
| **The gear** | Opens the settings. So does opening Chyron again |
| **⌃⌥⇧T** (Ctrl+Alt+Shift+T) | Hides and shows the bar. Settings → Shortcuts has more |

---

## Reference

<details>
<summary><i>The command</i></summary>
<br/>

```
chyron                      show the bar
chyron set ITEM [options]   put an item on the bar or in a topic, or replace it
chyron rm ITEM              take an item off
chyron topic TOPIC --text TEXT [--icon CODE]
                              give a topic, which is a list of items, a text and icon
chyron rm --topic TOPIC     remove a topic with its items
chyron list                 show everything; * marks what is new
chyron update               install the latest version, and restart the bar
chyron version              show which version this is

options of set:
  --topic TOPIC           the list it is in, made if needed; also for rm
  --text TEXT             what it says; required
  --icon CODE             a Nerd Font character or its code, such as f09b
  --level LEVEL           info, good, warn or urgent
  --detail TEXT           more about it, shown when you point at it
  --url LINK              opened by a click
  --run COMMAND           a shell command, run by a click instead of a link
  --action NAME           a button, followed by its own --url or --run
  --ttl SECONDS           when it disappears (default: a day; urgent stays)
  --stale-after SECONDS   when it is dimmed as stale, if not posted again
  --quiet                 this change is not news
  --renderer NAME         what draws its card, such as chart/line, from a plugin
  --data JSON             for the renderer, added to what the item has already;
                          @FILE reads it from a file, which needs no quoting
```

`set` replaces the whole item: what you leave out is cleared. Only `--data` is added to what was there.

</details>

<details>
<summary><i>Post over HTTP</i></summary>
<br/>

An item is on the bar, or in a topic:

| | |
|---|---|
| `PUT /items/{item}` | puts an item on the bar, or replaces it |
| `PUT /topics/{topic}/items/{item}` | the same in a topic, which is made if it isn't there |
| `PUT /topics/{topic}/items` | replaces all items of a topic with a list, in which each has an `id` |
| `PUT /topics/{topic}` | gives a topic its `text` and `icon`, and leaves its items alone |
| `DELETE` | on an item or a topic, removes it |
| `GET /items`, `GET /topics` | what is on the bar, and the topics with their items |

```sh
curl -X PUT http://127.0.0.1:7788/items/tests -d '{"text": "Tests passed", "level": "good"}'
curl -X PUT http://127.0.0.1:7788/topics/prs -d '{"text": "PRs for review", "icon": "f09b"}'
curl -X PUT http://127.0.0.1:7788/topics/prs/items/114 -d '{"text": "#114 Fix token refresh", "url": "https://example.com/114"}'
curl http://127.0.0.1:7788/topics
curl -X DELETE http://127.0.0.1:7788/topics/prs
```

| Field of an item | |
|---|---|
| `text` | required |
| `icon` | a [Nerd Font](https://www.nerdfonts.com/cheat-sheet) character or its code, such as `f09b` |
| `level` | `info` (default), `good`, `warn` or `urgent` |
| `detail` | more about it, for the card, such as `took 38 s`. `**Bold**`, `` `code` `` and lists with `-` work |
| `url` | opened by a click |
| `run` | a shell command, run by a click instead of opening a link |
| `actions` | buttons: `[{"name", "url" or "run"}]`, at most 8. Without a `url` or `run`, a click does the first one |
| `quiet` | `true` if this change is not news, such as progress |
| `ttl` | seconds until it disappears; a day by default, never for `urgent` |
| `stale_after` | seconds until it is dimmed as stale, if it isn't posted again |
| `renderer`, `data` | see *Draw your own cards* |

It answers `204` if it worked, `400` with the reason if something is wrong, and `404` if what you delete isn't there. An item on the bar can't
have the name of a topic that shows.

</details>

<details>
<summary><i>Run a command with a click</i></summary>
<br/>

```sh
chyron set nightly --text "Nightly job failed" --level warn --run "my-jobs retry nightly"
```

A click runs it in your login shell (`cmd` on Windows), in your home folder, with the name of the item, or of the topic it is in, in `CHYRON_TOPIC`. The icon
is an hourglass while it runs. If it fails, the last line it printed goes on the bar. Buttons (`--action Retry --run "my-jobs retry"`) work the same way.

**Commands are accepted only from this computer**, whatever the settings say. Other machines can't post them, with or without the token,
and don't see them in what `GET` answers.

</details>

<details>
<summary><i>Post from other machines</i></summary>
<br/>

By default only this computer can post. Settings → Connection → *Accept from other machines* opens it to the network, and gives you the token that
others must send:

```sh
curl -X PUT http://my-mac:7788/items/lab -H "Authorization: Bearer $TOKEN" -d '{"text": "Lab says hi"}'
```

The traffic is not encrypted. On a network you don't trust, use something like Tailscale. Web pages can never post.

</details>

<details>
<summary><i>What counts as new, and when dismissed items come back</i></summary>
<br/>

An item turns grey once you click it. A topic is new until you've clicked every new item in it.

An item is new when it first arrives, when its text, link or command changes, and when its level gets worse. Another detail, icon or button
is not news.

Clicking an urgent item on the bar also takes it off, unless it has two or more buttons: then it stays, so you can use the others.

A dismissed item stays away until it has something new to say, or nothing was posted to it for a month. Dismissing a topic dismisses all items in
it. It comes back with the next one that is new, and with only that.

A topic without items doesn't show, but keeps its text and icon until you remove it.

</details>

<details>
<summary><i>Draw your own cards (experimental)</i></summary>
<br/>

**This will still change.** Settings → Plugins has a plugin to install: [Time series](https://github.com/ewilazarus/chyron-timeseries), for readings, limits and
charts. It is also where you set the place and the look of each item that a plugin draws.

To make your own, [Writing a plugin](docs/plugins.md) has all of it, and this is the short version. A plugin can draw the card of an item, such as a chart or the last lines of a log. It is a folder with a `plugin.json`
and a page for each of its renderers:

```json
{
  "api": 1, "name": "chart", "version": "1",
  "renderers": { "line": { "page": "line.html", "width": 360, "height": 180, "pin": true } }
}
```

```html
<p id="last"></p>
<script>
const show = entries => { if (entries.length) document.getElementById('last').textContent = entries.at(-1).v; };
chyron.start({
  show({ item, history, theme, pinned, settings }) { show(history); },  // once, first
  add(entries) { show(entries); },                            // new data
  change(item) {},                                            // the item was posted again
  look(theme) {},                                             // other colors, or another size of the text
  pin(pinned) {},
  pointer(x, y) {},                                           // -1, -1 when it leaves
});
</script>
```

Quit Chyron, start it with the folder, and post to the renderer:

```sh
chyron --plugin path/to/chart       # can be repeated
chyron set cpu --text "CPU 41%" --renderer chart/line --data '{"v": 41}' --quiet
```

- `data` is any JSON. A list is several entries. The item keeps the last 2000, or 1 MB, also when Chyron restarts, unless the renderer has
  `"history": "memory"`.
- The page draws everything in the card. `chyron.resize(width, height)` changes its size, and `chyron.act(n)` does the nth of the item's
  `actions`, counted from 0. The page gets their names, but not their links or commands.
- With `"pin": true` the card has a pin. Any number of cards can stay open, side by side from the first item on, each with the
  text of its item at its top. They stay there while the bar is folded if the item shows beside the dot, and are hidden if not.
- The user can drag the edges of a pinned card. From then on `chyron.resize` does nothing until it is unpinned, so let the page fit any size.
  Pins and sizes are still there after a restart, as long as the item is.
- The colors of the theme are there as `var(--bg)`, `--text`, `--dim`, `--line`, `--brand`, `--info`, `--good`, `--warn` and `--urgent`.
- The page is one file, with its scripts and styles in it. It can't load anything, from the network or from the folder.
- If the plugin isn't there, or its page doesn't call `chyron.start` within a second, the item has its usual card.

Where an item goes is up to you: under Settings → Plugins, add it and choose next to the TV, next to the gear, or in line with the others. It can also
show beside the dot when the bar is folded, as urgent items do.

</details>

<details>
<summary><i>Coming from version 2</i></summary>
<br/>

Version 3 separates items from topics. `chyron set tests --text "Tests passed"` works as before. These have to change:

| Before | Now |
|---|---|
| `--item "Fix\|https://…"` | `chyron set ID --topic prs --text "Fix" --url "https://…"` for each |
| `--action "PR\|https://…"` | `--action PR --url "https://…"` |
| `--action "Retry\|run:my-jobs retry"` | `--action Retry --run "my-jobs retry"` |
| `PUT /topics/x` for a single line | `PUT /items/x` |
| `PUT /topics/x` with `items` | `PUT /topics/x/items` with the list, in which each item has an `id` |

A topic has no level, link or buttons of its own anymore. If your agents use the [skill](SKILL.md), get the new one.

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

Settings, topics, what items collected for plugins, the token and a log are in `~/Library/Application Support/chyron` on a Mac and `%AppData%\chyron` on Windows.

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

`go test ./...` runs the tests. `internal/topics` has the rules, `internal/bar` the bar's behavior (neither needs a screen), `internal/api` the
HTTP side, and `internal/ui` the windows.

GitHub tests and builds every push. To release a version, push a tag: `git tag v1.2.3 && git push origin v1.2.3`.

The picture at the top is made from [`.github/banner.html`](.github/banner.html), which says how. The animation is [`.github/demo.svg`](.github/demo.svg). The icons of both apps are made by [`icon/make.swift`](icon/make.swift).

</details>

---

## License

Chyron is under the [MIT license](LICENSE). The icons are Symbols Nerd Font 3.5.0, under the [MIT license](https://github.com/ryanoasis/nerd-fonts/blob/master/LICENSE).
