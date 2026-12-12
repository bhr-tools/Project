---
name: project
description: Plan with Project (Ben's deadline app): bring all projects up to date, replan one or several projects from a plain request ("replanifie IDM", "TDL et PF sont liés", "je pars du 20 au 27"), link steps across projects, re-estimate what is left from the real hours worked (measured by the sessions timer on Ben's computer) and Claude's notebook, and close finished projects. Use when the user types /project (alone, with a project name, or with a request in plain words) or asks to replan, split or close projects of Project.
---

# /project

Project (the web app) holds Ben's projects: each has a date (or hours a week),
its next steps in order (of comparable size, no hours on them), and one rough
figure, the hours left for the whole project. From that it ranks what to do
each morning. A dated project aims for its `target`, `target_days` before its
date (a setting of Ben's): its `demand` spreads what is left up to that day,
and up to the date itself once `target_passed`. A milestone gets the same
margin. A date in the past blocks the app until Ben moves or removes it:
never propose one. This skill is the only planner: it reads the plan, works
with everything this computer knows (course files, subjects, notes, repos,
the conversation), and sends a **proposal** that Ben ticks and applies in the
app. It never changes the plan directly.

**What Ben wants from it** (2026-12-11): the app confirms his priorities and
shows his deadlines ahead of time; his way of working must not depend on it.
Hours are a **trend**, to rank and spread the work, never a precise promise.
Ben never edits hours himself and does not read the estimates: keep them
honest and simple, and explain a change in one short `why`.

## The real hours

The real hours come from the **sessions app** on Ben's computer (a timer he
drives with keyboard shortcuts; `⌃⌥T` picks the step he works on). It sends
each period of work to Project **with the ids of the project and of the
step**, so there is no name to keep in step. They are in `context`:

- per project: `worked_hours` (all of it), `worked_since` (since the last
  measure, to the second: about what the next measure will freeze) and
  `worked_days` (per day, same period);
- per step: `worked_hours`, on open steps and on `done_steps`: how long a
  step really took.

Why it matters: Project only knows steps and one rough figure of hours. The
real hours let each pass turn "steps checked" into a pace (h per step) and
correct the figure left. Only time worked **on a chosen step** is counted
for a project: time the timer measured without a step belongs to no project.
Hours stay a trend, never a promise.

What to do:
- No `worked_hours` on a project (0 or absent): plan from the checks and the
  files, and say once, in one line, that Ben starts a step with `⌃⌥T` for
  its hours to count.
- Never ask Ben for a "name" to measure with: there is none any more.

Helper: `python3 -I ~/.claude/skills/project/project.py`
- `context` — the whole plan as JSON (ids included: use them in operations,
  never show them to Ben).
- `propose <file.json>` — sends a proposal. It is checked at once (a dry run on
  the current plan): on an error, fix the file and send again.

Write the proposal file in the session's scratchpad directory.

## What Ben typed

Always start with `context`. Then read what follows `/project`:

- **Nothing**: bring everything up to date (below, "All projects").
- **A project's name**: replan that project ("One project").
- **A request in plain words** (French, usually): do what it asks, on one
  project or several, in **one** proposal. Examples: "replanifie IDM et le
  projet PF, ils partagent la passe de typage" (both, with links); "je
  pars du 20 au 27" (spread the work around it, move what falls in it);
  "l'oral IDM est plus long que prévu" (hours left up, noted in the
  notebook); "nouveau projet : stage, dossier pour le 15 janvier"
  (`add_project`, split). If the request is unclear, ask one question first.

Closings pending (`closing`) are always done, whatever Ben typed.

## For each project touched

1. **What was really done.** Compare the steps checked since the last
   measure (`done_steps`) and the open steps with what this computer
   shows: files written, repo commits, hand-ins, notes, hours worked. The
   less you can check elsewhere, the more Ben's checks count.
   - An open step clearly done: `done_step` (`why` = what shows it). Never
     ask Ben to tick it in the app.
   - A checked step that looks undone (no file, no commit, no hour): ask Ben
     before sending; never uncheck it silently.
   Checked steps stay in the app's memory: never remove them.
2. **Steps Ben deleted** (`removed_steps`, until a `/project` of that
   project has seen them). `kind: reset` = he wanted a new plan: no
   question. A deleted step that looks important (a hand-in, a lab, exam
   preparation, a step others wait for): ask Ben why, in one short
   question for all of them, before sending. His answer goes in the
   notebook (what he skips, what matters to him).
3. **Measure** (if the project has `worked_since` above 0): a `measure`
   operation with `from_work: true`, no `hours` and no `since`: Project counts
   the hours worked since the last measure itself, to the second, **when Ben
   applies the proposal** (what he works while it waits for review is
   included, nothing is counted twice). `steps_done` = `steps_done_since`
   **plus** the `done_step` operations of this proposal. A project with no
   hours worked has no measure (see "The real hours" above).
4. **Look at the work** when you replan: read what defines it on this
   computer (subject, course files, notes, the repo, past exams). Ask Ben
   only what cannot be found.
5. **Steps**: keep the open steps that still make sense (rename, reorder,
   `remove_step` with a `why` when one is no longer needed), then add the
   **next 5–10 steps**, in order, each about one working session
   (≈ 1–2 h), named by what is done ("Write the Ecore metamodel"), not by
   an activity ("Work on IDM"). Plan only the beginning: the rest stays one
   rough figure. Every new step carries a `note`: what it covers, where the
   material is (file, section, exercise numbers), and when it is done
   ("Fait quand …"), plus a short `why` when its place or existence is not
   obvious. Ben checks each step on its own, so each must make sense alone.
   Projects marked `single` are single tasks: never split them.
6. **Links**: within a project the order already chains the steps. Only when
   a step truly needs a step of **another** project, add it to `waits_for`.
   Never a link inside a project. When Ben says projects are related, look
   for these links first.
7. **Milestones**: only a real date for a step (a hand-in, a session: the
   day itself, the app adds the margin), never an invented one. Never move
   the project's date unless Ben asks.
8. **Hours left**: end with `set_left` (`left` = the whole project, the
   steps + what is not split yet; `unsplit` = the part not split yet). Base
   it on the notebook and the measures, not on a generous first guess: Ben
   is fast, and an estimate too high only makes the project look more
   urgent. `set_left` (or `measure`) also marks the deleted steps as seen:
   send one, even unchanged, for each project whose `removed_steps` you
   looked at.

## All projects (`/project` alone)

Closings, then for **every** open project except single tasks: steps 1–3,
and 8 when the measure or the notebook moves the trend by about 20 % or
more (or to mark deleted steps as seen). Add steps (5) only to the projects
with no open step left; name the ones with one or two steps left in your
message, for a `/project <name>` later. Then the notebook.

## Claude's notebook

`notebook` in the context: your own memory across passes, for you only (Ben
does not read it). **Rewrite it whole at the end of every pass** with a
`notebook` operation (`line` = the full new text). Condensed, never a log:
60 lines at most, in English or French.

- **By kind of work**, which you infer yourself from the steps' titles and
  notes (Ben runs `/project` at any time and never sorts anything): e.g.
  "exam revision, maths: one chapter (course + exercises) ≈ 1.5–2 h, one
  past exam ≈ 2.5 h with its correction — 3 projects, last 12/2026". A
  measure mixes kinds: share it out as best you can and keep ranges.
- **What matters to Ben**: steps he deletes or skips, and why when he said
  so; steps that proved necessary.
- **Corrections he gave** ("l'oral était plus long").
- Projects closed: one line each (kind of work, estimate, real hours worked,
  steps), folded into the kinds above once they agree.

On the first pass, start it from the old calibration lines if the notebook
holds some.

## Closing a project

For each project in `closing` (deleted in the app, waiting to be closed):
- `measure` operation for that last period if `worked_since` is above 0
  (`from_work: true`, `steps_done` = `steps_done_since`). Without hours
  worked, skip the measure.
- `close` operation with one self-contained `line`: the kind of work, the
  period, the first estimate (`first_estimate`), the real hours worked (all
  `measures` plus this one), the steps done, h per step. Fold it into the
  notebook too.

## Send

Then tell Ben in two or three lines what the proposal does and that it
waits in Project (Today → Review). Name projects and steps, never ids or
operation numbers. Step titles in the language Ben uses for that project
(French for his courses); each `why` short, in the same language.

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
| `add_project` | `ref`, `name`, `date` (YYYY-MM-DD) or `weekly` (h/week), `left`, `unsplit` |
| `update_project` | `project`, any of `name`, `date` ("" removes it), `weekly` |
| `set_left` | `project`, `left`, `unsplit` |
| `add_steps` | `project`, `after` (a step; absent: at the end), `steps`: [{`ref`, `title`, `note`, `why`, `milestone`, `waits_for`: [steps]}] |
| `update_step` | `step`, `title`, `milestone` ("" removes it) |
| `done_step` | `step` (an open step found done) |
| `remove_step` | `step` (no longer needed) |
| `move_step` | `step`, `after` (absent: first) |
| `link` / `unlink` | `step`, `waits_for` |
| `measure` | `project`, `from_work: true` (hours counted by Project when applied), `steps_done`. Without `from_work`: `since`, `hours` |
| `notebook` | `line` (the whole new notebook) |
| `close` | `project`, `line` (closing line), deletes the project |

Every operation takes an optional `why`, shown to Ben under it.

## If something is missing

- `Missing ~/.config/project/server or token`: Ben creates a token in
  Project (Settings → Access for /project); the dialog gives the command that
  saves both.
