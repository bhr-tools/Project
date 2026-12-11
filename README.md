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
The project has one figure of hours: **left ≈ N h**, for everything; each
step checked takes its share off.

What a project asks, in hours a day:

- dated: (hours left + the work of other projects it waits for) ÷ days before
  its date; a milestone may ask more;
- weekly: what is left of its hours this week ÷ days before Sunday (a week
  missed is lost, not carried over);
- a link passes the urgency upstream: the awaited step gets an inner date
  (the waiting project's date minus the time its own steps from there take at
  its pace), and its project asks for its steps up to it ÷ days before that
  inner date. Inner dates are never shown, only their effect: "pulled up by".

Today shows the three projects that ask the most, the others behind a click,
and the total: what keeping every date asks (each piece of work counted once).

## /project

The app has no AI. `/project` in Claude Code reads the plan
(`GET /api/context`, with an app token), works with everything the computer
knows, and sends a **proposal** (`POST /api/proposals`): operations checked at
once on the current plan, then ticked and applied in the app (Today →
Review), undoable.

- `/project` alone closes the projects deleted in the app that had a Focus
  name: their last Focus measure, then one calibration line (kind of work,
  estimate, real hours), self-contained, so the Focus project can be renamed
  or merged afterwards.
- `/project <name>` replans a project: measures Focus since the last time
  (frozen in the app), reviews the open steps, adds the next ones, links
  across projects, and sets the hours left from the measured pace and the
  calibration lines, which only /project writes (when it closes a project).

A token: Settings → Access for /project; the dialog gives the command that
writes `~/.config/project/{server,token}`. Focus is read with the Focus
command line's own token (`~/.config/focus`).

## Keys

`1`–`4` views, `a` new project, `,` settings, `u` undo, `?` all keys. In a
project: `j`/`k`, Space done, `e` edit, `w` waits for…, `a` add a step, `J`/`K` next/previous project, `d`
delete, drag to reorder.
