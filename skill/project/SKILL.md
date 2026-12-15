---
name: project
description: Plan with Project (Ben's deadline app): bring all projects up to date, replan one or several projects from a plain request ("replanifie IDM", "TDL et PF sont liés", "je pars du 20 au 27"), link steps across projects, re-estimate what is left from the real hours measured in Focus (the work timer) and Claude's notebook, and close finished projects. Use when the user types /project (alone, with a project name, or with a request in plain words) or asks to replan, split or close projects of Project.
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
the conversation), shows Ben a **proposal in the chat**, and applies it in
the app once he agrees. Ben never reviews it in the app: he judges the idea
of the changes, not each step and link.

**What Ben wants from it** (2026-12-11): the app confirms his priorities and
shows his deadlines ahead of time; his way of working must not depend on it.
Hours are a **trend**, to rank and spread the work, never a precise promise.
Ben never edits hours himself and does not read the estimates: keep them
honest and simple, and explain a change in one short `why`.

## Focus: the measured hours

Focus is a separate app (a work timer: Pomodoro or stopwatch, from its web
page, its phone app or the `focus` command line). Each session is recorded
under a **project name**. A Project project is tied to it by the same name
(the `focus` field, case ignored); the helper's `focus` command sums the
sessions of that name since a day.

Why it matters to the user: Project only knows steps and one rough figure of
hours. Focus brings the **real hours**, so each pass can turn "steps
checked" into a pace (h per step) and correct the figure left. Without
Focus, the hours stay a guess plus the user's checks, the notebook learns
nothing about how long each kind of work really takes, and a closed project
leaves no calibration. With it, the estimates follow how fast the user
really works, so the projects are ranked by what they really ask.

What to do:
- `add_project`: always give a `focus` name, the name the user starts
  sessions with (short, stable, e.g. "IDM" rather than "IDM 2 — model
  transformations"), and say it in your message so they use the same one.
- An open project without a `focus` name: when you touch it, propose an
  `update_project` with a name, or say in one line what measuring would
  give. Only once per project, never as a reproach.
- No Focus at all (`Missing ~/.config/focus/...`, or no sessions in any
  project): plan from the checks and the files, and tell the user once, in
  two lines, what Focus would bring and how to start (`focus login <url>`,
  then sessions under the same project names).

Helper: `python3 -I ~/.claude/skills/project/project.py`
- `context` — the whole plan as JSON (ids included: use them in operations,
  never show them to Ben).
- `focus "<Focus name>" <YYYY-MM-DD>` — Focus hours of that project since that day.
- `check <file.json>` — a dry run of the proposal on the current plan,
  nothing kept: on an error, fix the file and check again.
- `apply <file.json>` — applies the whole proposal at once and prints its
  `id`. Only after Ben agreed (see "Propose, then apply").
- `undo <id>` — puts the plan back as it was before that proposal. Only right
  after it: it also undoes what Ben changed in the app since.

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
   shows: files written, repo commits, hand-ins, notes, Focus hours. The
   less you can check elsewhere, the more Ben's checks count.
   - An open step clearly done: `done_step` (`why` = what shows it). Never
     ask Ben to tick it in the app.
   - A checked step that looks undone (no file, no commit, no hour): ask Ben
     in the proposal message; never uncheck it silently.
   Checked steps stay in the app's memory: never remove them.
2. **Steps Ben deleted** (`removed_steps`, until a `/project` of that
   project has seen them). `kind: reset` = he wanted a new plan: no
   question. A deleted step that looks important (a hand-in, a lab, exam
   preparation, a step others wait for): ask Ben why, in one short
   question for all of them, in the proposal message. His answer goes in the
   notebook (what he skips, what matters to him).
3. **Measure** (if the project has a `focus` name): `focus` since
   `measure_since`, then a `measure` operation. `steps_done` =
   `steps_done_since` **plus** the `done_step` operations of this
   proposal. If the last measure was taken on the `measure_since` day, its
   hours already cover part of that day: subtract them (compare its `at`
   with the `days` of `focus`). A project without a Focus name has no
   measure (see "Focus" above).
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
  Focus measure mixes kinds: share it out as best you can and keep ranges.
- **What matters to Ben**: steps he deletes or skips, and why when he said
  so; steps that proved necessary.
- **Corrections he gave** ("l'oral était plus long").
- Projects closed: one line each (kind of work, estimate, real Focus hours,
  steps), folded into the kinds above once they agree.

On the first pass, start it from the old calibration lines if the notebook
holds some.

## Closing a project

For each project in `closing` (deleted in the app, waiting to be closed):
- If it has a `focus` name: `focus "<name>" <measure_since>`. If the name
  gives 0 h or looks wrong (Ben may have renamed it in Focus), ask him which
  Focus name and period to read; if he does not know, skip the measure.
- `measure` operation for that last period (hours, `steps_done` =
  `steps_done_since`, `since` = `measure_since`).
- `close` operation with one self-contained `line`: the kind of work, the
  period, the first estimate (`first_estimate`), the real Focus hours (all
  `measures` plus this one), the steps done, h per step. Fold it into the
  notebook too.

## Propose, then apply

Write the proposal file, `check` it, then show Ben the proposal **in the
chat**. Ben reads every line: each must change what he thinks or decides.
The detail follows the size of the change:

- **Large change** (a project split from zero, a whole replan, many
  links): the idea, not the list. The hours left and what that asks per
  day up to the target; the shape of the work (its phases, the kind and
  number of steps, where the milestones fall); the links between projects
  in one sentence ("the PF typing steps wait for the TDL typing pass").
  Never one line per step or per link.
- **Precise change** (a few steps, a date, one link, a re-estimate Ben
  asked for): name each change and its reason.
- **General update** (`/project` alone): one line per project that moves
  in a way Ben would notice (the h/day, steps found done, a project with
  one or two steps left); nothing on the others.
- Never: ids, operation names, measures, the notebook, a `set_left` that
  moves the trend less than about 20 %, deleted steps marked as seen.

Name projects and steps by their titles. Step titles in the language Ben
uses for that project (French for his courses); each `why` short, in the
same language. End with one short line: "Je l'applique ?"

Then:
- Ben agrees ("ok", "go", "oui"…): `apply` at once, then one line: what is
  done, and that `undo` puts it back if needed. No check in the app.
- Ben corrects a detail: change the file, `check`, `apply`, and say the
  change in one line. A correction that changes the idea: show the new
  proposal the same way.
- A proposal with nothing Ben sees in the app (closings of projects he
  deleted, measures, the notebook, a small `set_left`, deleted steps marked
  as seen): `apply` without asking, and say it in one line or not at all.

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
| `done_step` | `step` (an open step found done) |
| `remove_step` | `step` (no longer needed) |
| `move_step` | `step`, `after` (absent: first) |
| `link` / `unlink` | `step`, `waits_for` |
| `measure` | `project`, `since`, `hours`, `steps_done` |
| `notebook` | `line` (the whole new notebook) |
| `close` | `project`, `line` (closing line), deletes the project |

Every operation takes an optional `why`, shown to Ben under it.

## If something is missing

- `Missing ~/.config/project/server or token`: Ben creates a token in
  Project (Settings → Access for /project); the dialog gives the command that
  saves both.
- `Missing ~/.config/focus/...`: `focus login https://focus.bhr-sys.com`.
