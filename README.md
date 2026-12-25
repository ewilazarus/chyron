# Chyron

A thin bar on the edge of the screen for whatever your scripts and systems have to say. It runs on macOS and Windows.
Anything that can make an HTTP request can put a topic on it.

- A topic is a line of text with an icon and a link. It can hold a list, which opens on a click.
- New topics are bright and have a dot. They turn grey once you click them. A list stays new until every new row in it was clicked.
- What doesn't fit goes behind **+N** at the right end.
- It never takes the keyboard focus, and nothing on it moves.

Right-click the bar to dismiss or mute a topic, hide the bar, or open the settings. ⌃⌥⇧T (Ctrl+Alt+Shift+T) hides and shows it.

## Install

The repository is private, so sign in to GitHub's `gh` first (`gh auth login`). Run the same line again to update.

**Mac** (Apple silicon):

```sh
gh api repos/ewilazarus/chyron/contents/install.sh -H "Accept: application/vnd.github.raw" | sh
```

**Windows** (PowerShell):

```powershell
gh api repos/ewilazarus/chyron/contents/install.ps1 -H "Accept: application/vnd.github.raw" | Out-String | iex
```

Both start Chyron and add the `chyron` command. The app goes to Applications on a Mac, and to `%LocalAppData%\Programs\chyron` on
Windows. Neither program is signed with a paid certificate, so a copy downloaded in a browser gets a warning; the lines above don't.

To build it yourself, on a Mac with the Command Line Tools, and Go or Nix, run `./build.sh`. It makes `bin/Chyron.app` and `bin/chyron.exe`.

With nothing to show, the bar hides itself. To see it, post something. Opening Chyron again always brings up its settings.

## Post something

```sh
chyron set backup --text "Weekly backup finished" --icon f0a0 --level good
chyron set prs --text "2 PRs for review" --icon f09b \
  --item "#114 Fix token refresh|https://example.com/114" \
  --item "#117 Add export|https://example.com/117"
chyron list
chyron rm backup
```

Or over HTTP. Always send the whole topic: it replaces the one with the same id.

```sh
curl -X PUT http://127.0.0.1:7788/topics/prs -d '{
  "text": "2 PRs for review", "icon": "f09b",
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

**What counts as new:** a new topic, or another text, level or link. For a topic with a list: an added row or a worse level, so a
count that goes down is not news. A dismissed topic stays away until it has something new to say, or nothing was posted to it for a month.
Dismissing a list dismisses all its rows too: when a row is added, the list comes back with only what wasn't dismissed. If only its level
gets worse, it comes back with every row.

In PowerShell, a program with windows is not waited for. Pipe it to get its output and exit code: `chyron list | Out-Host`.

## Run a command

```sh
chyron set nightly --text "Nightly job failed" --level warn --run "my-jobs retry nightly"
chyron set jobs --text "2 failed jobs" --item "Retry import|run:my-jobs retry import" --item "Retry export|run:my-jobs retry export"
```

A click runs it in your login shell (`cmd` on Windows), in your home folder, with the topic's id in `CHYRON_TOPIC`. The icon
is an hourglass while it runs. If it fails, the last line it printed goes on the bar.

**Commands are accepted only from this computer**, whatever the settings say. Other machines can't post them, with or without the token,
and don't see them in the list of topics.

## From other machines

By default only this computer can post. Settings → *Accept from* opens it to the network, and shows the token that others must send:

```sh
curl -X PUT http://my-mac:7788/topics/lab -H "Authorization: Bearer $TOKEN" -d '{"text": "Lab says hi"}'
```

The traffic is not encrypted. On a network you don't trust, use something like Tailscale. Web pages can never post.

## Files

Settings, topics, the token and a log are in `~/Library/Application Support/chyron` on a Mac and `%AppData%\chyron` on Windows.

## Development

GitHub tests and builds every push. To release a version, push a tag: `git tag v1.2.3 && git push origin v1.2.3`.

`go test ./...` runs the tests. `internal/topics` has the rules, `internal/bar` the bar's behaviour (neither needs a screen),
`internal/api` the HTTP side, and `internal/ui` the windows. The design is in `docs/superpowers/specs`.

The icons are Symbols Nerd Font 3.5.0, under the [MIT licence](https://github.com/ryanoasis/nerd-fonts/blob/master/LICENSE).
