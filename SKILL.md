---
name: chyron
description: Use when something should be shown on the user's chyron bar (the thin status bar on their screen), such as a finished or failed job, progress, a question waiting for an answer, or a list of pull requests, or when writing a script or hook that posts to chyron.
---

# Chyron

Chyron is a thin bar on the edge of the user's screen. You put **items** on it with a command or an HTTP request. An item is on the bar by itself,
or in a **topic**, which is a named list. Each item has an id, and posting to the same id replaces the whole item.

This is for version 3 or later. If `chyron version` says 2, `--topic` and `--detail` don't exist: ask the user to run `chyron update`.

## Quick start

```sh
chyron set myapp/build --text "Build failed: 3 tests" --icon f00d --level warn --url https://example.com/run/42
chyron list               # what is there now; * marks what the user hasn't seen
chyron rm myapp/build     # take it off
```

`chyron --help` shows every option. `set` prints nothing when it works. Errors go to stderr, with exit code 1.

**Never run `chyron` with no arguments** to check on it: that starts the app and doesn't return, or opens its settings if it is running.
Use `chyron list`.

## Posting well

- **One stable id per subject**, such as `myapp/build`. Update it as things change; don't make an id per event.
- **Send everything every time.** What you leave out is cleared, not kept.
- **Keep the text short**, with the outcome first. It is put on one line. The rest goes in `--detail`.
- **Remove an item when it no longer matters.** Otherwise it goes after a day, or never if it is `urgent`.
- **Don't `rm` and then `set` to update.** That forgets that the user saw or dismissed it, and moves it to the end. Just `set` again: it keeps its place.
- **The bar is in the order things came**, oldest first, and only `urgent` goes to the front. When it's full, the newest wait behind a "+N", so
  remove what is over instead of leaving it to make others wait.

| Level | For |
|---|---|
| `info` (default) | something to know |
| `good` | it worked |
| `warn` | needs attention, but not now |
| `urgent` | the user must act now; stays until removed, unless it has a `--ttl` |

## Details

`--detail` is for what the user wants to know before deciding what to do. It shows in a card when they point at the item:

```sh
chyron set review-114 --text "Review of #114 done" --level good --url https://github.com/me/app/pull/114 \
  --detail '2 comments, **1 blocking**
- `refreshToken()` ignores a 401
- Rename the test'
```

- About ten short lines fit. `**bold**`, `` `code` `` and lists with `-` work; other Markdown shows as it is written.
- In a shell, put it in single quotes, or the backticks run as a command.
- A link in it can't be clicked. Use `--url` or a button.
- The card says by itself how long ago the item changed, so leave the time out.

## Progress

A changed text counts as news and lights the item up again. Use `--quiet` for the steps, and leave it out for the result:

```sh
chyron set myapp/deploy --text "Deploying: 2 of 5" --quiet --stale-after 600
chyron set myapp/deploy --text "Deployed" --level good --ttl 3600
```

`--stale-after` dims the item if the updates stop, so a crashed script doesn't look busy.

## Topics

Use a topic for several things of the same kind, such as pull requests. Its list has the oldest next to the bar. Add `--topic` to put an item in one:

```sh
chyron topic prs --text "PRs for review" --icon f09b     # its name and icon; safe to run again
chyron set 114 --topic prs --text "#114 Fix token refresh" --url https://example.com/114
chyron set 117 --topic prs --text "#117 Add export" --url https://example.com/117
chyron rm 114 --topic prs
```

- **Look at `chyron list` first**, and use a topic that is there if it fits. A name that isn't there makes a new topic, so a typo makes a second list.
- A new topic shows its id until `chyron topic` gives it a text. If the user has given it one, leave that.
- An id counts within its topic: `114` in `prs` and `114` in `issues` are two items.
- Other agents may use the same topic. Change and remove only your own items, and don't run `chyron rm --topic` unless the user asks.
- Without items, a topic doesn't show. It has no level or link: its color is that of the worst item the user hasn't seen.
- Leave the number of items out of the topic's text. The bar draws a piece of a line for each, in the color of its level.

## Commands on click

`--run "COMMAND"` runs a shell command when the user clicks. An item has a link or a command, not both.

- It runs in the user's home folder, so use absolute paths.
- Never build the command from text you don't control, such as a pull request's title.
- Use it only for what the user would expect from the text on the bar.

## Buttons

When there is more than one thing to do, give the item buttons. They are in the card that opens when the user points at it. Each `--action NAME` is followed by its own `--url` or `--run`:

```sh
chyron set review-114 --text "Review of #114 done" --level good \
  --action Agent --run "my-agent open 114" --action PR --url https://github.com/me/app/pull/114
```

- A click on the item itself does the first one, unless it has a link or command too, which goes before the first `--action`. Put what the user most
  likely wants first.
- Use one or two words for a name, and two or three buttons. More than 8 are refused.
- With one thing to do, use `--url` or `--run` instead.
- The rules for commands above are also for these.

## Cards drawn by plugins

Experimental. If the user has a plugin that draws cards, `--renderer PLUGIN/NAME` uses it, and `--data JSON` gives it an entry:

```sh
chyron set cpu --text "CPU 41%" --quiet --renderer chart/line --data '{"v": 41}'
```

- What the data looks like is up to the plugin. Use one only if the user names it, or its items are already in `chyron list`.
- Unlike everything else, `--data` is added to what the item has: send only what is new. Send `--renderer` every time.
- `--data @reading.json` reads it from a file, which avoids quoting, above all in PowerShell.
- Keep a `--detail` too: it shows if the plugin isn't there.

## HTTP

For scripts that have a whole list, or where the command isn't installed. The default port is 7788; the user can change it.

```sh
curl -fsS -X PUT http://127.0.0.1:7788/items/myapp%2Fbuild -d '{"text": "Build failed", "level": "warn"}'
curl -fsS -X PUT http://127.0.0.1:7788/topics/prs -d '{"text": "PRs for review", "icon": "f09b"}'
curl -fsS -X PUT http://127.0.0.1:7788/topics/prs/items/114 -d '{"text": "#114 Fix token refresh"}'
curl -fsS -X PUT http://127.0.0.1:7788/topics/prs/items -d '[{"id": "114", "text": "#114 Fix token refresh"}, {"id": "117", "text": "#117 Add export"}]'
curl -fsS http://127.0.0.1:7788/topics       # and /items for what is on the bar by itself
curl -fsS -X DELETE http://127.0.0.1:7788/topics/prs/items/114
```

- The fields are named like the options, except `actions` (`[{"name", "url" or "run"}]`) and `stale_after`. An unknown field is an error.
- The fourth one replaces all items of the topic, also those of others, and shows them in the order you send, with the first next to the bar: put the oldest first. `[]` hides it, so a script can
  send its list as it is.
- Write a `/` in an id as `%2F` in the address. The command does this for you.
- From another machine, the user must allow it in the settings, and you must send `Authorization: Bearer TOKEN`. Commands (`run`) are refused, also in actions.

## When something is wrong

| What you see | What to do |
|---|---|
| `chyron isn't running, or doesn't answer` | Tell the user. In a script, ignore the error and carry on |
| `command not found` | On a Mac, try `~/.local/bin/chyron`. If it isn't installed, ask before installing it; the README says how |
| `set` worked, but `list` doesn't show it | The user dismissed or muted it. Leave it; don't post it under another id |
| `no such item` or `no such topic` from `rm` | It was already gone |
| `… is a topic, so an item on the bar needs another name` | Add `--topic` to put it there, or use another id |
| `not a full link` | Links need a scheme, such as `https://`. Links to files are refused |
| No output or exit code in PowerShell | Pipe the command to `Out-Host` |
