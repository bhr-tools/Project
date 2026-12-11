---
name: project
description: Plan with Project (Ben's deadline app): split a project into its next steps, link steps across projects, re-estimate what is left from Focus measures, and close finished projects. Use when the user types /project (with or without a project name) or asks to replan, split or close a project of Project.
---

# /project

Project (the web app) holds Ben's projects: each has a date (or hours a week),
its next steps in order (of comparable size, no hours on them), and one rough
figure, the hours left for the whole project. From that it ranks what to do
each morning. This skill is the only planner: it reads the plan, works with
everything this computer knows (course files, subjects, notes, the
conversation), and sends a **proposal** that Ben ticks and applies in the app.
It never changes the plan directly.

Helper: `python3 -I ~/.claude/skills/project/project.py`
- `context` — the whole plan as JSON (ids included: use them in operations,
  never show them to Ben).
- `focus "<Focus name>" <YYYY-MM-DD>` — Focus hours of that project since that day.
- `propose <file.json>` — sends a proposal. It is checked at once (a dry run on
  the current plan): on an error, fix the file and send again.

Write the proposal file in the session's scratchpad directory.

## What to do

Always start with `context`.

### `/project` alone: only what is pending

1. For each project in `closing` (deleted in the app, waiting to be closed):
   - If it has a `focus` name: `focus "<name>" <measure_since>`. If the name
     gives 0 h or looks wrong (Ben may already have renamed it in Focus, e.g.
     "IDM 2" merged into "IDM"), ask him which Focus name and period to read;
     if he does not know, skip the measure.
   - `measure` operation for that last period (hours, `steps_done` =
     `steps_done_since`, `since` = `measure_since`).
   - `close` operation with one self-contained calibration `line`: the kind of
     work (not just the name), the period, the first estimate
     (`first_estimate`), the real Focus hours (all `measures` plus this one),
     the steps done, h per step. Example: `IDM 2 — mini-project of
     model-driven engineering (metamodel, transformations, report),
     Nov–Dec 2026: estimated 40 h, real 26 h, 18 steps (≈ 1.4 h/step)`.
2. Nothing else: no split, no other change. Projects marked `single` are
   single tasks (one step, gone the day after it is done): never split them. If nothing is pending, say so and
   name the projects whose `steps` are empty (they need `/project <name>`).

### `/project <name>`: replan that project

1. Closings pending: do them in the same proposal (as above).
2. **Measure** (if the project has a `focus` name and steps were done since
   `measure_since`): `focus` since `measure_since`, then a `measure`
   operation. Pace = hours ÷ steps done.
3. **Look at the work**: read what defines it on this computer (subject,
   course files, notes, the repo, past exams…). Ask Ben only what cannot be
   found. Read `calibration` (one line per kind of work) and the measured pace.
4. **Steps**: keep the open steps that still make sense (rename, reorder,
   remove with a `why` otherwise), then add the **next 5–10 steps**, in order,
   each about one working session (≈ 1–2 h), named by what is done ("Write
   the Ecore metamodel"), not by an activity ("Work on IDM"). Plan only the
   beginning: the rest stays one rough figure.
   Every new step carries a `note` (shown under it in the app): what it
   covers, where the material is (file, section, exercise numbers), and when
   it is done ("Fait quand …"), plus a short `why` when its place or its
   existence is not obvious. Ben ticks each step on its own in the app, so
   each must make sense alone.
5. **Links**: within a project the order already chains the steps. Only when
   a step truly needs a step of **another** project, add it to `waits_for`
   (search the other projects' steps in the context). Never a link inside a
   project.
6. **Milestones**: only a real date for a step (a hand-in, a session), never
   an invented one. Never move the project's date unless Ben asks.
7. **Hours left**: always end with `set_left`: `left` = the whole project
   (the steps + what is not split yet), `unsplit` = the part not split yet.
   Base it on the measured pace and the calibration lines, not on a
   generous first guess: Ben is fast, and an estimate too high only makes
   the project look more urgent than it is.
8. Send, then tell Ben in two or three lines what the proposal does and that
   it waits in Project (Today → Review). Name projects and steps, never ids
   or operation numbers.

Step titles in the language Ben uses for that project (French for his
courses); the `why` of each operation short, in the same language.

## Proposal format

```json
{
  "title": "IDM 2: next part",
  "summary": "What it does, in one or two sentences.",
  "ops": [ { "op": "...", "why": "...", ... } ]
}
```

A project or a step is named by its id (number) or by the `ref` (string) an
earlier operation of the same proposal gave to what it creates.

| op | fields |
|---|---|
| `add_project` | `ref`, `name`, `date` (YYYY-MM-DD) or `weekly` (h/week), `focus`, `left`, `unsplit` |
| `update_project` | `project`, any of `name`, `date` ("" removes it), `weekly`, `focus` |
| `set_left` | `project`, `left`, `unsplit` |
| `add_steps` | `project`, `after` (a step; absent: at the end), `steps`: [{`ref`, `title`, `note`, `why`, `milestone`, `waits_for`: [steps]}] |
| `update_step` | `step`, `title`, `milestone` ("" removes it) |
| `remove_step` | `step` |
| `move_step` | `step`, `after` (absent: first) |
| `link` / `unlink` | `step`, `waits_for` |
| `measure` | `project`, `since`, `hours`, `steps_done` |
| `calibration` | `line` (added to the calibration lines) |
| `close` | `project`, `line` (calibration line), deletes the project |

Every operation takes an optional `why`, shown to Ben under it.

## If something is missing

- `Missing ~/.config/project/server or token`: Ben creates a token in
  Project (Settings → Access for /project); the dialog gives the command that
  saves both.
- `Missing ~/.config/focus/...`: `focus login https://focus.bhr-sys.com`.
