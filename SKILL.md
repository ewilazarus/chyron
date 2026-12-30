---
name: chyron
description: Use when something should be shown on the user's chyron bar (the thin status bar on their screen), such as a finished or failed job, progress, a question waiting for an answer, or a list of pull requests, or when writing a script or hook that posts to chyron.
---

# Chyron

Chyron is a thin bar on the edge of the user's screen. You put **topics** on it with a command or an HTTP request.
Each topic has an id, and posting to the same id replaces the whole topic.

## Quick start

```sh
chyron set myapp/build --text "Build failed: 3 tests" --icon f00d --level warn --url https://example.com/run/42
chyron list               # what is on the bar now; * marks what the user hasn't seen
chyron rm myapp/build     # take it off
```

`chyron --help` shows every option. `set` prints nothing when it works. Errors go to stderr, with exit code 1.

**Never run `chyron` with no arguments** to check on it: that starts the app and doesn't return, or opens its settings if it is running.
Use `chyron list`.

## Posting well

- **One stable id per subject**, such as `myapp/build`. Update it as things change; don't make an id per event.
- **Send everything every time.** What you leave out is cleared, not kept.
- **Keep the text short**, with the outcome first. It is put on one line.
- **Remove a topic when it no longer matters.** Otherwise it goes after a day, or never if it is `urgent`.
- **Don't `rm` and then `set` to update.** That forgets that the user saw or dismissed it. Just `set` again.

| Level | For |
|---|---|
| `info` (default) | something to know |
| `good` | it worked |
| `warn` | needs attention, but not now |
| `urgent` | the user must act now; stays until removed, unless it has a `--ttl` |

## Progress

A changed text counts as news and lights the topic up again. Use `--quiet` for the steps, and leave it out for the result:

```sh
chyron set myapp/deploy --text "Deploying: 2 of 5" --quiet --stale-after 600
chyron set myapp/deploy --text "Deployed" --level good --ttl 3600
```

`--stale-after` dims the topic if the updates stop, so a crashed script doesn't look busy.

## Lists

Repeat `--item "TEXT|LINK"`, once per row:

```sh
chyron set prs --text "PRs for review" --icon f09b \
  --item "#114 Fix token refresh|https://example.com/114" \
  --item "#117 Add export|https://example.com/117"
```

- A row is recognised by its link, or by its text if it has none. Without a link, keep changing details such as ages out of the text, or the
  row is new each time.
- Leave the number of rows out of the text: "PRs for review", not "3 PRs for review". The bar draws a piece of a line for each row, and
  that stays right when the user dismisses one. Above 12 rows the pieces stand for several, so there a number helps.
- When nothing is left, `chyron rm prs`. A `set` without `--item` makes it a plain topic.

## Commands on click

`--run "COMMAND"` on a topic, or `--item "TEXT|run:COMMAND"` on a row, runs a shell command when the user clicks. A topic or row has a link or a
command, not both.

- It runs in the user's home folder, so use absolute paths.
- Never build the command from text you don't control, such as a pull request's title.
- Use it only for what the user would expect from the text on the bar.

## Buttons

When there is more than one thing to do with a topic, give it `--action "NAME|LINK"` or `--action "NAME|run:COMMAND"`, once for each. They show
when the user points at it:

```sh
chyron set review-114 --text "Review of #114 done" --level good \
  --action "Agent|run:my-agent open 114" --action "PR|https://github.com/me/app/pull/114"
```

- In a list, an `--action` belongs to the `--item` before it. The list itself can't have any.
- A click on the topic or row itself does the first one, unless it has a link or command too. Put what the user most likely wants first.
- Use one or two words for a name, and two or three buttons. More than 8 are refused.
- With one thing to do, use `--url` or `--run` instead.
- The rules for commands above are also for these.
- A row whose first action is a command, and that has no link, is recognised by its text.

## HTTP

For rows with an `icon` or a `note`, or where the command isn't installed. The default port is 7788; the user can change it.

```sh
curl -fsS -X PUT http://127.0.0.1:7788/topics/prs -d '{
  "text": "PRs for review",
  "items": [{"text": "#114 Fix token refresh", "url": "https://example.com/114", "note": "2h"}]
}'
curl -fsS http://127.0.0.1:7788/topics
curl -fsS -X DELETE http://127.0.0.1:7788/topics/prs
```

- The fields are named like the options, except `items`, `actions` (`[{"name", "url" or "run"}]`, also in an item) and `stale_after`. An unknown field is an error.
- `"items": []` removes the topic, so a script can send its list as it is.
- Write a `/` in an id as `%2F` in the address. The command does this for you.
- From another machine, the user must allow it in the settings, and you must send `Authorization: Bearer TOKEN`. Commands (`run`) are refused, also in actions.

## When something is wrong

| What you see | What to do |
|---|---|
| `chyron isn't running, or doesn't answer` | Tell the user. In a script, ignore the error and carry on |
| `command not found` | On a Mac, try `~/.local/bin/chyron`. If it isn't installed, ask before installing it; the README says how |
| `set` worked, but `list` doesn't show it | The user dismissed or muted it. Leave it; don't post it under another id |
| `no such topic` from `rm` | It was already gone |
| `not a full link` | Links need a scheme, such as `https://`. Links to files are refused |
| No output or exit code in PowerShell | Pipe the command to `Out-Host` |
