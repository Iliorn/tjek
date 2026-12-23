# The command line

`tjek` with no arguments opens the app; with a command it runs that command
and exits, which makes it scriptable. `tjek help` prints the full reference
and `tjek man` a man page.

```sh
tjek add "Buy milk" --size=s --due=tomorrow --p=high --tag=shopping
tjek list                       # pending top-level tasks (table)
tjek list --json --focus        # JSON, today + overdue only
tjek list --stale=30d --sort=idle --wide   # backlog review: nothing touched in a month,
                                 # longest-untouched first, with AGE and IDLE columns
tjek list --unblocked-since=14d # tasks freed recently: every blocker done, the last one this fortnight
tjek list --waiting             # tasks put away until a later start date (list and top leave them out)
tjek search RAM --word          # whole-word match ("RAM" won't match "Ramte"); --re for a regexp
tjek top -n=5                   # top 5 by sequence score (percent of the current field)
tjek show milk                  # full detail (incl. score breakdown + subtask IDs)
tjek why milk                   # why it ranks there: each factor's cause, the margins to the
                                 # tasks either side, and when the ranking shifts on its own
tjek edit milk --p=high --add-tag=urgent --due=tomorrow
tjek edit cello --wait=someday  # put it away until you bring it back (--wait is --start)
tjek add "Renew passport wait:eom-7d"   # hidden until a week before the month ends
tjek edit deploy --add-dep=sign-off   # depend on another task (refused if it would loop)
tjek edit deploy --remove-dep=sign-off
tjek edit a1b2 c3d4 e5f6 --project=hoth   # one change across several tasks (--title stays single-ref)
tjek list --where '#work overdue -@home'   # the app's / filter, on the command line
tjek edit --where '#work overdue' --p=high # change every task that list shows (asks first; -y doesn't)
tjek done --where '@trip ready' -y         # close them all
tjek add "Rent" --due=31-01-27 --recur=monthly   # due on the 31st, or the month's last day
tjek edit gym --recur=mon,thu/until:30-06-27     # set a rule; the series counts from the due date
tjek edit gym --clear-recur                      # stop repeating
tjek done milk                  # mark a task done
tjek reopen milk                # move it back to pending (the counterpart to done)
tjek delete milk                # soft delete (alias: tjek rm)
tjek subtask milk "find receipt"   # create a subtask of "milk"
tjek add "Deploy release" --depends="sign-off"   # block the new task until "sign-off" is done
tjek start milk                 # start the time tracker
tjek stop                       # stop the running tracker (no ref needed)
tjek comment milk "blocked on review"
tjek comment milk --edit=1 "still blocked, asked Sam"
tjek comment milk --delete=2
tjek stats                      # one-line summary
tjek stats --tag=work           # same, scoped to tasks carrying a tag (also --project / --search)
tjek stats --seq                # sequence miss analysis: which score dimension buried the
                                 # tasks you finished anyway, plus a bias-tuning hint
tjek stats --format=waybar      # Waybar-shaped JSON for a status-bar widget
tjek export tasks.json          # versioned JSON snapshot of the open tasks
tjek export --include-done full.json  # every task, completed ones too (a backup)
tjek import backup.json         # merge an export file into the local store
tjek import - < backup.json     # same, reading from stdin
task export | tjek import -     # bring a Taskwarrior list over (see below)
tjek doctor                     # this installation's health, for bug reports
tjek claim --next               # an agent reserves the top free task (see below)
tjek help
```

## Changing many tasks at once

`--where` takes a filter in the app's [`/` grammar](guide.md#filtering):
tags, projects, `p:`, `due:`, the words `overdue`, `waiting`, `blocked`,
`ready`, `active` and `mine`, `-` for not, commas and `or` for either.
`tjek list --where` shows what it matches, and `tjek edit --where` and `tjek done
--where` change exactly those tasks: the pending top-level ones, leaving out
those waiting for a later start date unless the filter says `waiting`. Here
`mine` goes by a task's own `#me`, not one on a step inside it, so `done` never
closes a whole task for one of its steps.

When more than one task matches, the command lists them and asks first; `-y`
answers yes. Without a terminal to ask on, as in a script, it refuses unless
given `-y`, so a filter wider than intended cannot change many tasks unseen.
The app's contexts do not apply here.

## Referring to tasks

A task reference is either the start of its ID (`60b9`) or part of its title
(`milk`, any case). An ID prefix wins, so scripts stay predictable. A
reference that matches several tasks fails with exit code 2 and lists them:

```
$ tjek done milk
title "milk" matches 2 tasks:
    21a164e1  Buy milk
    2ffe832a  Buy more milk
```

Flags can go before or after the reference. The CLI reads the same
`settings.json` as the app, so its ranking matches your bias settings.

The app and the CLI share one database. A running app notices changes made
from the command line (or synced from another device) and reloads, waiting
until you finish any edit you are in the middle of.

A change made from the command line shows in the task's history marked
`cli`, under the name from Settings, or a coding agent's own name
(`claude-2b91`) when one runs it. Set `TJEK_AUTHOR` to sign a script's
changes with a name of its own; `tjek show` prints the history at the end.

## Agents working from one list

Several agents (Codex, Claude, a script) can take work from the same list
without two of them doing the same task. Each one claims a task before
starting on it:

```sh
tjek claim --next --json            # take the top ready task nobody holds, and print it
tjek claim 3f2a                     # claim again within 30 minutes to keep it (--ttl=2h for longer)
tjek done 3f2a                      # closing (or deleting) it gives the claim back
tjek release 3f2a                   # or give it back unfinished
```

`tjek help agents` prints this in a dozen lines, for an agent to read when
it starts or to paste into an `AGENTS.md` or `CLAUDE.md`; `tjek help
<command>` shows one command's usage and flags.

Nothing needs setting up. tjek names the agent itself, from the variables
the agent puts in its commands' environment: `claude-2b91` from Claude Code,
`codex-7f3a` from Codex, the number standing for the chat. The same chat
keeps its name, so it renews and releases without saying who it is, and its
edits carry the name in the task's history. An agent tjek cannot place (or
one with no chat ID to go by) is given a name for the call, `agent-7f3a`,
and told to pass it back with `--as`; a person at a terminal claims under
their own name. `--as NAME`, or `TJEK_AUTHOR`, picks a name outright.

- **Titles stay short.** An agent that adds or renames a task with a title
  over 80 characters is told on stderr, since lists cut it off; the details
  belong in the note.
- **An add can be run again.** `tjek add "title" --request-id=ID` with an
  ID the agent makes up per task answers a second run with the task the
  first made, so a retry after a timeout adds no duplicate. IDs are
  remembered for a week.
- **One agent wins.** `claim` checks the task is free and takes it in one
  step, so two agents claiming at once cannot both get it. `--next` passes
  over tasks that are claimed, blocked, waiting for a later start date, have
  a timer running or need you (`#me`), and `--where` narrows it
  (`--where '#work'`).
- **`#me` hands a task to you.** An agent tags what only you can do, and says
  in a comment what it needs: `tjek edit 3f2a --add-tag=me`. `m` in the app
  shows [what needs you](guide.md#what-needs-you).
- **Exit code 3** means nothing was claimed: the task is someone else's, or
  `--next` found no free task. It is not an error; pick another or wait.
- **A claim runs out** after `--ttl` (30 minutes by default), so an agent
  that stops without releasing frees its task by itself. Anything the holder
  changes on the task (a comment, an edit, a time entry) renews it, as
  claiming it again does. `release -f` frees one now, whoever holds it.
- **You see who is on what.** `list`, `top` and `show` name the holder, and
  their `--json` adds a `claim` object; `--unclaimed` (and `list --claimed`)
  filter on it. The app marks the row with ⚑ and says who holds it, and for
  how long, in the detail pane.
- Claims live in this computer's database only: they don't sync, export or
  appear in the history.

### Reading without changing anything

`list`, `top`, `show`, `why`, `search`, `tags`, `projects`, `stats`,
`export` and `doctor` only read. They never create a database (no database
is an error, not an empty list), stop a forgotten timer or tidy old
deletions; the next command that changes something does that.

For an agent that should only look, `--read-only` (or `TJEK_READ_ONLY=1`)
refuses every other command and opens the database read-only, so nothing can
write to it. A database an older tjek left, which this one would have to
upgrade, is refused rather than upgraded.

With `--json`, a command that fails prints `{"error": "...", "exit_code": N}`
on stdout as well as its message on stderr, so a script reading stdout finds
out what went wrong.

Run by a coding agent, `--json` prints each result on one line rather than
indented: the same JSON, in about a fifth fewer tokens.

## The `--json` output is a contract

`list`, `search`, `top`, `show`, `why`, `add`, `claim`, `release`, `tags`,
`projects`, `doctor`, `stats --format=json|waybar`, `export` and the error
object above all emit JSON, and that shape is treated as an interface:

- **Fields are not renamed or removed in a patch or minor release.** New
  fields may be added at any time, so read the keys you need and ignore the
  rest.
- **A removal or rename waits for a major version** and is called out in the
  [changelog](../CHANGELOG.md).
- Every one of those shapes is pinned by golden files
  (`internal/app/testdata/json_contract/`) that CI compares on every run.

Two things worth knowing: timestamps are always present (an unset date is
`0001-01-01T00:00:00Z`, not a missing key), and `size` is absent for
medium-sized tasks, which is the default.

## Shell completion and man page

Both are generated from the same command table the CLI runs from, so they
can't fall behind a new command or flag. Task references complete from your
open tasks.

```sh
tjek completion bash > /etc/bash_completion.d/tjek
tjek completion zsh > "${fpath[1]}/_tjek"
tjek completion fish > ~/.config/fish/completions/tjek.fish
tjek man > ~/.local/share/man/man1/tjek.1
```

## Shared projects

```sh
tjek share                               # the projects this device shares, and where
tjek share start Trip ~/OneDrive         # share Trip in ~/OneDrive/Trip.tjek
tjek share join ~/OneDrive/Trip.tjek     # join the project a file holds
tjek share leave Trip                    # leave it and remove its tasks here
tjek share rename Trip Summer            # rename it for everyone sharing it
tjek share sync                          # sync every shared project now
```

`join` refuses when this device already has tasks in a project of the same
name, since joining hands them to everyone sharing it; `--merge` goes ahead.
A rename reaches the others on their next sync of the project; the file keeps
its name. Every command that changes tasks brings the shared projects up to
date afterwards. A shared project never goes through `tjek sync`: each machine
joins its file. See [Shared projects](guide.md#shared-projects).

## Export and import

`tjek export` writes a versioned JSON envelope to the file it is given, or to
stdout:

```json
{
  "version": 1,
  "exported_at": "2026-07-10T12:00:00Z",
  "tasks": [ ... ]
}
```

The main fields of each task:

| Field | Type | Notes |
|-------|------|-------|
| `id` | string (UUID) | stable identifier, used as the merge key |
| `title` | string | |
| `status` | int | 0 = pending, 1 = done |
| `priority` | int | 0 = low, 1 = medium, 2 = high |
| `size` | int | 0 = medium, 1 = small, 2 = large |
| `created_at` / `modified_at` | RFC 3339 | when the task was made and last changed; sync merges each field on its own |
| `due_date` | RFC 3339 (omitempty) | |
| `project` | string (omitempty) | |
| `tags` | string array (omitempty) | |
| `dependencies` | string array (omitempty) | IDs of tasks this one is blocked by |
| `comments` | array (omitempty) | each has `id`, `text`, `created_at` |
| `deleted` / `deleted_at` | bool / RFC 3339 | deletion markers, so a delete syncs |
| `parent_id` | string (omitempty) | set on subtasks |

`tjek import <file>` (or `tjek import -` for stdin) merges the file into
your tasks with the same merge that powers sync. It **never replaces**
anything wholesale, so `export | import` is always safe and importing the same
file twice changes nothing. A task in the file that has been deleted here
comes back as the file has it. A bare JSON array of tasks is accepted too.

### From Taskwarrior

`tjek import` also reads Taskwarrior's `task export`, and tells it apart on
its own: `task export | tjek import -`, or a saved file through Settings →
Import. Each task keeps its Taskwarrior UUID as its tjek ID, so importing a
later export again updates what changed and adds nothing twice.

| Taskwarrior | tjek |
|---|---|
| `description`, `project`, `tags`, `due` | title, project, tags, due date |
| `priority` H / M / L, none | high / medium / low, medium |
| `status` completed, `end` | done, completed at |
| `wait` (`someday` too), else `scheduled`, else `start` | start date, so the task [waits](guide.md#waiting-until-later) |
| `depends` | dependencies |
| `annotations` | comments |
| `recur` | the repeat rule, on the series' latest pending task |

Deleted tasks and recurring templates are left out. The command prints what
did not come across: `until`, a repeat rule tjek has no form of (anything
shorter than a day), and your own fields (UDAs).
