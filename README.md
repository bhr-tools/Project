# Project

Deadlines, the next steps of each project, and what to do today. Each morning
the page shows the three projects that ask the most, the next step of each,
and what is due today; checking a step brings the next one. It never says
whether a date will be kept: it says what keeping every date asks, in hours a
day, so the work is spread instead of left to the last moment.

Go, SQLite, vanilla JS on [bhr-tools/kit](https://github.com/bhr-tools/kit),
Rosé Pine.

```sh
nix develop -c go test ./...
nix run . -- -port 9930 -data-dir ./data      # http://127.0.0.1:9930
tests/e2e/run.sh                              # Playwright, screenshots in tests/e2e/out
```

- `internal/engine` — what each project asks, pure and tested.
- `internal/db` — the projects, steps, links, recurrences, Focus measures and
  proposals (`<data-dir>/project.db`); the former version's database is taken
  over on the first start (`legacy.go`, a copy kept as `project.db.v1-backup`).
- `internal/api` — the JSON API; `web/` — the embedded app.
- `skill/project` — the `/project` command of Claude Code (link it into
  `~/.claude/skills/project`).

## The plan

A project has a **date**, or **hours a week** (a weekly project), or neither.
Its **steps** come in order, each about one working session, with no hours on
them; a step may have a **milestone** (a real date for it and the steps
before it) and may **wait for** a step of another project. Only the next 5–10
steps are planned; the rest is one rough figure, the work **not split yet**.
The project has one figure of hours: **left ≈ N h**, for everything, set by
/project (never by hand); each step checked takes its share off. Habits
(Settings → Every week) may take 30 min or 1 h, added to the total.

What a project asks, in hours a day:

- dated: (hours left + the work of other projects it waits for) ÷ days before
  its target, some days before its date (a setting), or the date itself once
  the target is passed; a milestone gets the same margin and may ask more;
- weekly: what is left of its hours this week ÷ days before Sunday (a week
  missed is lost, not carried over);
- a link passes the urgency upstream: the awaited step gets an inner date
  (the waiting project's date minus the time its own steps from there take at
  its pace), and its project asks for its steps up to it ÷ days before that
  inner date. Inner dates are never shown, only their effect: "pulled up by".

Deadlines also draws the staircase of the dated work (hours due by each
date) and the smoothest pace that keeps it, in periods whose h/day only goes
down. A period can be tried at a pace of one's own (holidays at 2 h/day):
the other days are worked out again around it. Each period is shown or
hidden to compare (two that overlap are never shown together); they stay
on the server (the same on every device) and never change the plan. Each step of the staircase
carries the marks of the dates that make it: a project's date (filled) or
a milestone (hollow), in the project's colour.

A date in the past means nothing: until each one (a project's date or an
open step's milestone) is moved to a day ahead or removed, the app shows only
the dates to settle.

Today shows three projects, those a skipped day would cost the most (what
each would ask tomorrow if nothing is done today: 3 h in 3 days jumps, 60 h
in 60 days barely moves), the others behind a click,
and the total: what keeping every date asks (each piece of work counted once).

## /project

The app has no AI. `/project` in Claude Code reads the plan
(`GET /api/context`, with an app token), works with everything the computer
knows, and shows a **proposal** in the chat, at the detail the change
deserves. `POST /api/proposals?mode=check` checks its operations on the
current plan (nothing kept); once Ben agrees, `?mode=apply` applies them at
once, undoable (`POST /api/proposals/{id}/undo`). Without `mode`, a proposal
waits in Today → Review, as before.

- `/project` alone brings every project up to date: closings (last Focus
  measure, one closing line), Focus measures, what was really done checked
  against the steps checked, questions on the important steps deleted,
  steps for the projects with none left.
- `/project <name>` replans that project; `/project <request in plain
  words>` does what it asks, on one project or several, in one proposal.
- The hours are a trend, set only by /project. A checked step leaves the
  views but is kept, and so is a step deleted in the app (until /project
  has seen it): /project learns from them. Its notebook (how long each
  kind of work takes, which steps matter) is rewritten at every pass, for
  Claude only.

A token: Settings → Access for /project; the dialog gives the command that
writes `~/.config/project/{server,token}`. Focus is read with the Focus
command line's own token (`~/.config/focus`).

## Keys

`1`–`5` views (5: the Guide, how the app works), `a` new project, `,` settings, `u` undo, `?` all keys. In a
project: `j`/`k`, Space done, `e` edit, `w` waits for…, `a` add a step, `J`/`K` next/previous project, `d`
delete, drag to reorder.
