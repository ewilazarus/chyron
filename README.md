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

<p align="center"><img src=".github/demo.svg" width="100%" alt="A new topic glows on the bar. A click folds the bar into a dot. When a backup fails, the dot sends out a ripple, and the topic stays beside it. With the pointer there, everything new shows, and a click opens the bar again." /></p>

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

- **Lines** with an icon, a link and a level, from *good* to *urgent*, each with its own color
- **Lists:** "PRs for review" opens into the pull requests, each with its own link
- **Commands:** a click can run one, so "Nightly job failed" can also be the way to retry it
- **Buttons:** point at a topic or a row and it shows what you can do with it, such as opening the agent *or* the pull request
- **Progress** that updates quietly, and dims by itself if the script behind it dies

**👀 Notice what matters**

- **New topics glow** when they arrive, and again every 30 seconds until you've seen them. You can change how often, or have them glow only once
- **Only real news counts:** a list lights up for a new row, not because one went away
- **Dismiss, mute or mark as unseen** any topic, or a single row of a list. Mute for an hour, until tomorrow or for good
- **A dismissed topic stays away** until it has something new to say

**🫥 Forget it's there**

- **Fold it into a dot** that sits in any corner of any screen, and sends out a ripple when something is new
- **It never takes the keyboard,** doesn't scroll, and hides when there is nothing to show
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

The bar hides while it has nothing to show, so give it something:

```sh
chyron set hello --text "Hello"
```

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

With the [GitHub CLI](https://cli.github.com), run this every few minutes, for example with `cron`:

```sh
gh search prs --review-requested=@me --state=open --json number,title,url \
  --jq '{text: "PRs for review", icon: "f09b", items: map({text: "#\(.number) \(.title)", url})}' |
  curl -fsS -X PUT http://127.0.0.1:7788/topics/prs -d @-
```

New ones light up, and the topic goes away when nothing is left to review.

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
  --action "Agent|run:my-agent open 114" \
  --action "PR|https://github.com/me/app/pull/114"
```

Point at the topic and it grows to show the buttons. Clicking the topic itself does the first one. Rows of a list can have them too: an
`--action` belongs to the `--item` before it.

#### Show progress without the noise

```sh
chyron set deploy --text "Deploying: 2 of 5" --quiet --stale-after 600
chyron set deploy --text "Deployed" --level good --ttl 3600
```

The steps are `--quiet`, so only the result lights up. If the updates stop for ten minutes, the topic dims.

#### Hear from your other machines

Turn on Settings → Connection → *Accept from other machines*, and a server at home can post too:

```sh
curl -X PUT http://my-mac:7788/topics/backup \
  -H "Authorization: Bearer $TOKEN" \
  -d '{"text": "Backup failed", "level": "urgent"}'
```

---

## Using the bar

| | |
|---|---|
| **Click a topic** | Opens its link, runs its command, or opens its list |
| **Point at a topic or a row** | Shows its buttons, if it has any. They're in the right-click menu too |
| **The line under a list** | Has a piece for each row. Lit ones are new |
| **Right-click a topic or a row** | Mark it as unseen, dismiss it or mute it |
| **The TV** | Folds the bar into a dot. Click the dot to open it again |
| **The dot** | Its ring has a piece for each topic. Point at it to see what's new, and click a topic as you would on the bar. Urgent topics stay beside it until you've seen them. Drag it to any corner |
| **Right-click the TV** | Mark everything as seen, fold or hide the bar, or quit |
| **Drag the bar** | Moves it to the top or the bottom, also of another screen |
| **+N** | Holds the topics that didn't fit |
| **The gear** | Opens the settings. So does opening Chyron again |
| **⌃⌥⇧T** (Ctrl+Alt+Shift+T) | Hides and shows the bar. Settings → Shortcuts has more |

---

## Reference

<details>
<summary><i>The command</i></summary>
<br/>

```
chyron                      show the bar
chyron set ID --text TEXT   put a topic on the bar, or replace it
    --icon CODE             a Nerd Font character or its code, such as f09b
    --level LEVEL           info, good, warn or urgent
    --url LINK              opened by a click
    --run COMMAND           a shell command, run by a click instead of a link
    --item "TEXT|LINK"      a row of the topic's list; repeat it for more
    --item "TEXT|run:CMD"   a row that runs a command
    --action "NAME|LINK"    a button; repeat it for more. After an --item, it
                            belongs to that row
    --action "NAME|run:CMD" a button that runs a command
    --ttl SECONDS           when it disappears (default: a day; urgent stays)
    --stale-after SECONDS   when it is dimmed as out of date
    --quiet                 this change is not news
chyron rm ID                take a topic off the bar
chyron list                 show the topics; * marks the new ones
chyron update               install the latest version, and restart the bar
chyron version              show which version this is
```

</details>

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
| `items` | `[{"text", "url" or "run", "icon", "note", "actions"}]`; an empty list removes the topic |
| `actions` | buttons: `[{"name", "url" or "run"}]`, at most 8. In a list, they belong to the rows. Without a `url` or `run`, a click does the first one |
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
is an hourglass while it runs. If it fails, the last line it printed goes on the bar. Buttons (`--action "Retry|run:my-jobs retry"`) work the same way.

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

Clicking an urgent topic also takes it off the bar, unless it has two or more buttons: then it stays, so you can use the others.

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

`go test ./...` runs the tests. `internal/topics` has the rules, `internal/bar` the bar's behavior (neither needs a screen), `internal/api` the
HTTP side, and `internal/ui` the windows.

GitHub tests and builds every push. To release a version, push a tag: `git tag v1.2.3 && git push origin v1.2.3`.

The picture at the top is made from [`.github/banner.html`](.github/banner.html), which says how. The animation is [`.github/demo.svg`](.github/demo.svg).

</details>

---

## License

Chyron is under the [MIT license](LICENSE). The icons are Symbols Nerd Font 3.5.0, under the [MIT license](https://github.com/ryanoasis/nerd-fonts/blob/master/LICENSE).
