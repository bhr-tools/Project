// Projects: the list on the side, and one project with its steps in order,
// what each step waits for and what waits for it, its hours left and what
// Focus measured.
import { h, clear, icon, isMobile } from '/kit/js/dom.js';
import { openMenu, openContextMenu, confirmDialog, toast } from '/kit/js/overlay.js';
import { sortable } from '/kit/js/drag.js';
import { app } from './app.js';
import { api } from './api.js';
import { hours, pace, dateLabel, shortDate, daysLeft, daysShort, plural, colorDot, commandButton, copyCommand } from './util.js';
import { openProjectDialog, openStepDialog, openWaitsFor } from './dialogs.js';

const cursor = { step: 0 };
// The one step unfolded (its note and links shown), by a click: every step
// folds again when the page is left.
let unfolded = null;
let shown = null; // the project last drawn
// The step being typed, kept across redraws (a refresh never wipes it).
const draft = { project: null, text: '' };
let sending = false;

/** Folds every step (the page is left). */
export function foldSteps() { unfolded = null; }

function toggle(st) {
  unfolded = unfolded === st.id ? null : st.id;
}

function current() {
  const p = app.project(app.projectId);
  if (!p) return null;
  return p.steps.filter((s) => !s.done)[cursor.step] || null;
}

export function projectKeys() {
  const p = app.project(app.projectId);
  const list = sortedProjects();
  const move = (d) => {
    const i = list.findIndex((x) => x.id === app.projectId);
    const next = list[Math.max(0, Math.min(list.length - 1, i + d))];
    if (next) { cursor.step = 0; app.go('projects', { project: next.id }); }
  };
  const keys = [
    { keys: ['J', 'K'], label: 'Next / previous project', group: 'Projects' },
    { keys: ['J'], hidden: true, run: () => move(1) },
    { keys: ['K'], hidden: true, run: () => move(-1) },
  ];
  if (p) keys.push({ keys: ['c'], label: `Copy ${updateCommand(p)}`, group: 'Projects', run: () => copyCommand(updateCommand(p)) });
  if (!p || p.closing) return keys;
  const openSteps = p.steps.filter((s) => !s.done);
  const step = (d) => { cursor.step = Math.max(0, Math.min(openSteps.length - 1, cursor.step + d)); app.setState(app.state); };
  return [
    ...keys,
    { keys: ['j', 'ArrowDown'], label: 'Next step', group: 'Steps', run: () => step(1) },
    { keys: ['k', 'ArrowUp'], label: 'Previous step', group: 'Steps', run: () => step(-1) },
    { keys: ['a'], label: 'Add a step', group: 'Steps', run: () => document.getElementById('new-step')?.focus() },
    { keys: ['Enter'], label: 'Show / hide its note and links', group: 'Steps', run: () => { if (current()) { toggle(current()); app.setState(app.state); } } },
    { keys: [' '], label: 'Done', group: 'Steps', run: () => current() && done(current()) },
    { keys: ['e'], label: 'Edit the step', group: 'Steps', run: () => current() && openStepDialog(current()) },
    { keys: ['w'], label: 'Waits for…', group: 'Steps', run: () => current() && openWaitsFor(current()) },
    { keys: ['d', 'Delete'], label: 'Delete the step', group: 'Steps', run: () => current() && removeStep(current()) },
    { keys: ['E'], label: 'Edit the project', group: 'Projects', run: () => openProjectDialog(p) },
  ];
}

/** The Claude Code command that updates the project (a closing one: /project alone closes it). */
function updateCommand(p) {
  return p.closing ? '/project' : `/project ${p.name}`;
}

function sortedProjects() {
  const ps = [...app.state.projects];
  const singles = ps.filter((p) => p.single).sort((a, b) => (a.date || '9').localeCompare(b.date || '9') || a.name.localeCompare(b.name));
  const rest = ps.filter((p) => !p.single);
  const dated = rest.filter((p) => p.date).sort((a, b) => a.date.localeCompare(b.date) || a.name.localeCompare(b.name));
  const weekly = rest.filter((p) => !p.date && p.weekly).sort((a, b) => a.name.localeCompare(b.name));
  const other = rest.filter((p) => !p.date && !p.weekly).sort((a, b) => a.name.localeCompare(b.name));
  return [...dated, ...weekly, ...other, ...singles];
}

export function renderProjects(main) {
  const s = app.state;
  if (!app.project(app.projectId)) app.projectId = sortedProjects()[0]?.id ?? null;
  const p = app.project(app.projectId);
  // Phones: the list is a page of its own, a project another.
  const phoneList = isMobile() && !location.hash.includes('/');
  if (phoneList || app.projectId !== shown) foldSteps();
  shown = phoneList ? null : app.projectId;
  const typing = document.activeElement?.id === 'new-step' ? document.activeElement : null;
  const caret = typing ? [typing.selectionStart, typing.selectionEnd] : null;
  clear(main, h('div', { class: ['projects', phoneList ? 'show-list' : 'show-project'] },
    sidebar(s),
    h('div', { class: 'project-pane' }, p ? projectPane(p) : h('div', { class: 'empty' }, h('p', {}, 'No project yet.'),
      h('button', { type: 'button', class: 'button primary', onclick: () => openProjectDialog(null) }, 'New project')))));
  if (typing) {
    const input = document.getElementById('new-step');
    if (input) { input.focus(); input.setSelectionRange(...caret); }
  }
  if (p && !p.closing) {
    const list = main.querySelector('.steps');
    if (list) {
      // Only the open steps move: the done ones are a list of their own after them.
      sortable(list, {
        handle: isMobile() ? '.drag-handle' : null,
        label: (row) => row.querySelector('.step-title')?.textContent || '',
        onMove: ({ key, afterId, beforeId }) => {
          const all = p.steps.map((x) => String(x.id));
          const was = all[all.indexOf(key) + 1]; // where it goes back on Undo
          let before = beforeId;
          if (afterId) {
            const ids = all.filter((x) => x !== key);
            before = ids[ids.indexOf(afterId) + 1];
          }
          if ((before || null) === (was || null)) return;
          app.run(api.moveStep(Number(key), { before: before ? Number(before) : 0 }), {
            undo: { label: 'Step moved', run: () => api.moveStep(Number(key), { before: was ? Number(was) : 0 }) },
          });
        },
      });
    }
    if (app.focusStep) {
      const row = main.querySelector(`[data-key="${app.focusStep}"]`);
      if (row) {
        row.classList.add('flash');
        row.scrollIntoView({ block: 'center' });
      }
      app.focusStep = null;
    }
  }
}

function sidebar(s) {
  const groups = [
    ['With a date', sortedProjects().filter((p) => !p.single && p.date)],
    ['Weekly', sortedProjects().filter((p) => !p.single && !p.date && p.weekly)],
    ['Other', sortedProjects().filter((p) => !p.single && !p.date && !p.weekly)],
    ['Single tasks', sortedProjects().filter((p) => p.single)],
  ];
  return h('aside', { class: 'project-list' },
    h('div', { class: 'new-buttons' },
      h('button', { type: 'button', class: 'button new-project', title: 'New project (a)', onclick: () => openProjectDialog(null) }, icon('plus'), 'Project'),
      h('button', { type: 'button', class: 'button new-project', title: 'New single task (t)', onclick: () => openProjectDialog(null, 'task') }, icon('plus'), 'Task')),
    groups.filter(([, list]) => list.length).map(([label, list]) => [
      h('div', { class: 'list-label' }, label),
      list.map((p) => h('a', {
        class: ['list-item', p.id === app.projectId && 'active'], href: `#projects/${p.id}`,
        onclick: (e) => { e.preventDefault(); cursor.step = 0; app.go('projects', { project: p.id }); },
      }, colorDot(p), h('span', { class: 'list-name' }, p.name),
      h('span', { class: 'list-meta' }, p.date ? `${shortDate(p.date)} · ${daysShort(p.date, s.today)}` : p.weekly ? `${hours(p.weekly)}/wk` : ''))),
    ]),
    s.closing.length ? [
      h('div', { class: 'list-label' }, 'Waiting to be closed'),
      s.closing.map((p) => h('a', {
        class: ['list-item', 'closing', p.id === app.projectId && 'active'], href: `#projects/${p.id}`,
        onclick: (e) => { e.preventDefault(); app.go('projects', { project: p.id }); },
      }, h('span', { class: 'list-name' }, p.name))),
    ] : null);
}

function projectPane(p) {
  const s = app.state;
  if (p.closing) {
    return h('div', { class: 'project' },
      h('div', { class: 'project-head' }, h('h1', { class: 'project-name' }, p.name), h('span', { class: 'spacer' }), commandButton(updateCommand(p), 'Copy the command (c)')),
      h('p', { class: 'muted' }, 'Deleted, waiting for its last Focus measure: run ', h('code', {}, '/project'), ' in Claude Code.'),
      h('div', { class: 'actions' },
        h('button', {
          type: 'button', class: 'button',
          onclick: () => app.run(api.reopenProject(p.id), { undo: { label: 'Project taken back', run: () => api.deleteProject(p.id) } }),
        }, 'Take it back')));
  }
  const openSteps = p.steps.filter((x) => !x.done);
  const doneSteps = p.steps.filter((x) => x.done);
  cursor.step = Math.min(cursor.step, Math.max(0, openSteps.length - 1));
  const facts = [
    p.date ? ['Date', `${dateLabel(p.date, s.today)} · ${daysLeft(p.date, s.today)}`] : p.weekly ? ['Weekly', `${hours(p.weekly)} by Sunday`] : ['Date', 'none'],
    ['Left', `≈ ${hours(p.left ?? 0)}`],
    ['Steps', `${openSteps.length} planned`],
    p.focus ? ['Focus', p.focus] : null,
  ].filter(Boolean);

  return h('div', { class: 'project' },
    h('div', { class: 'project-head' },
      colorDot(p),
      h('h1', { class: 'project-name' }, p.name),
      h('span', { class: 'mono accent' }, pace(p.demand || 0)),
      h('span', { class: 'spacer' }),
      commandButton(updateCommand(p), 'Copy the command (c)'),
      h('button', { type: 'button', class: 'button', onclick: () => openProjectDialog(p) }, 'Edit'),
      h('button', {
        type: 'button', class: 'icon-button', title: 'More', attrs: { 'aria-label': 'More' },
        onclick: (e) => openMenu(e.currentTarget, [
          { label: `Copy ${updateCommand(p)}`, hint: 'c', run: () => copyCommand(updateCommand(p)) },
          p.single ? null : { label: 'Reset the steps', run: () => resetProject(p) },
          'separator',
          { label: p.focus ? 'Delete (then closed by /project)' : 'Delete', danger: true, run: () => removeProject(p) },
        ].filter(Boolean)),
      }, icon('more'))),
    h('div', { class: 'facts' }, facts.map(([k, v]) => h('span', {}, `${k} `, h('strong', {}, v)))),
    p.pulled_by && app.step(p.pulled_by) ? h('div', { class: 'pulled' }, icon('link'),
      `Pulled up by ${app.step(p.pulled_by).project.name}: ${app.step(p.pulled_by).step.title}`) : null,
    p.note ? h('p', { class: 'project-note' }, p.note) : null,

    h('section', { class: 'section' },
      h('h2', { class: 'section-title' }, 'Steps, in order'),
      h('ol', { class: 'group steps' }, openSteps.map((st, i) => stepRow(p, st, i))),
      p.unsplit > 0 ? h('div', { class: 'rest-row' }, h('span', {}, 'Not split yet'), h('span', {}, `≈ ${hours(p.unsplit)}`)) : null,
      h('form', {
        class: 'composer',
        onsubmit: (e) => {
          e.preventDefault();
          const title = e.currentTarget.elements.title.value.trim();
          if (!title || sending) return;
          // The text stays until the server accepted the step.
          sending = true;
          let id = null;
          app.run(api.addStep(p.id, { title }), {
            failed: 'Could not add the step',
            undo: { label: 'Step added', run: () => api.deleteStep(id) },
            done: (res) => {
              id = res.id;
              const input = document.getElementById('new-step');
              if (draft.text === title) draft.text = '';
              if (input && input.value.trim() === title) input.value = '';
              input?.focus();
            },
          }).finally(() => { sending = false; });
        },
      }, h('input', {
        class: 'input', id: 'new-step', name: 'title', placeholder: 'Add a step (after the last one)', autocomplete: 'off', maxLength: 300,
        value: draft.project === p.id ? draft.text : '',
        oninput: (e) => { draft.project = p.id; draft.text = e.target.value; },
      })),
      // Done since the last /project pass, which clears them: after what is
      // left whatever their place, not draggable.
      doneSteps.length ? h('ol', { class: 'group steps-done' }, doneSteps.map(doneRow)) : null),

    measured(p));
}

/** A step done: one quiet line, the height of an open step, that can be unchecked. */
function doneRow(st) {
  return h('li', { class: 'step done', dataset: { key: String(st.id) } },
    h('div', { class: 'step-line' },
      isMobile() ? h('span', { class: 'drag-handle', attrs: { 'aria-hidden': 'true' } }, '⋮⋮') : null, // kept for the alignment, hidden
      h('span', { class: 'step-num' }),
      h('input', {
        type: 'checkbox', class: 'check', checked: true, attrs: { 'aria-label': 'Not done' },
        onchange: () => app.run(api.updateStep(st.id, { done: false }), { undo: { label: 'Step not done', run: () => api.updateStep(st.id, { done: true }) } }),
      }),
      h('span', { class: 'step-title' }, st.title)));
}

function stepRow(p, st, index) {
  const s = app.state;
  const waits = st.waits_for.map((id) => app.step(id)).filter((x) => x && !x.step.done);
  const needed = st.needed_by.map((id) => app.step(id)).filter(Boolean);
  const blocked = waits.length > 0;
  const isNext = index === 0;
  const late = st.milestone && st.milestone < s.today;
  const open = unfolded === st.id;
  // Folded, small marks say there is a note or links to unfold.
  const marks = open ? null : [
    waits.length ? h('span', { class: 'step-mark waits', title: `Waits for ${plural(waits.length, 'step')}` }, icon('arrowLeft')) : null,
    needed.length ? h('span', { class: 'step-mark', title: `Needed by ${plural(needed.length, 'step')}` }, icon('arrowRight')) : null,
    st.note ? h('span', { class: 'step-mark', title: 'Has a note' }, icon('note')) : null,
  ].filter(Boolean);
  const row = h('li', {
    class: ['step', index === cursor.step && 'cursor', blocked && 'blocked', open && 'unfolded', (st.note || waits.length || needed.length) && 'has-more'],
    dataset: { key: String(st.id) },
    attrs: { 'aria-expanded': String(open) },
    onclick: (e) => {
      if (e.target.closest('input, button, a, .badge, .drag-handle') || String(window.getSelection())) return;
      cursor.step = index;
      toggle(st);
      app.setState(app.state);
    },
    oncontextmenu: (e) => openContextMenu(e, stepMenu(st)),
  },
  h('div', { class: 'step-line' },
    isMobile() ? h('span', { class: 'drag-handle', attrs: { 'aria-hidden': 'true' } }, '⋮⋮') : null,
    h('span', { class: 'step-num' }, String(index + 1)),
    h('input', { type: 'checkbox', class: 'check', disabled: blocked, onchange: () => done(st), attrs: { 'aria-label': 'Done' } }),
    h('span', { class: 'step-title' }, st.title, marks?.length ? h('span', { class: 'step-marks' }, marks) : null),
    st.milestone ? h('span', { class: ['badge', late && 'late'], title: 'Milestone: this step and the ones before it' }, `◆ ${shortDate(st.milestone)}`) : null,
    isNext && !blocked ? h('span', { class: 'badge next' }, 'next') : null,
    h('button', { type: 'button', class: 'icon-button step-more', title: 'More', attrs: { 'aria-label': 'More' }, onclick: (e) => openMenu(e.currentTarget, stepMenu(st)) }, icon('more'))),
  open ? [
    waits.map((w) => linkLine('waits for', w, 'arrowLeft', () => unlink(st, w.step))),
    needed.map((n) => linkLine('needed by', n, 'arrowRight', null)),
    st.note ? h('div', { class: 'step-note' }, st.note) : null,
  ] : null);
  return row;
}

function unlink(st, other) {
  app.run(api.unlink(st.id, other.id), { undo: { label: 'Link removed', run: () => api.link(st.id, other.id) } });
}

function linkLine(label, other, arrow, remove) {
  const openSteps = other.project.steps.filter((x) => !x.done);
  const before = openSteps.indexOf(other.step);
  const extra = label === 'waits for' && before > 0
    ? ` — ${plural(before, 'step')} before it, ≈ ${hours(before * stepHours(other.project))}` : '';
  return h('div', { class: 'link-line' },
    h('a', {
      href: `#projects/${other.project.id}`,
      onclick: (e) => { e.preventDefault(); app.go('projects', { project: other.project.id, step: other.step.id }); },
    }, icon(arrow), `${label} `, h('strong', {}, `${other.project.name} · ${other.step.title}`)),
    extra ? h('span', { class: 'muted' }, extra) : null,
    remove ? h('button', { type: 'button', class: 'link-remove', title: 'Remove the link', onclick: remove }, icon('close')) : null);
}

function stepHours(p) {
  const open = p.steps.filter((x) => !x.done).length;
  return open ? Math.max(0, (p.left - p.unsplit) / open) : 0;
}

function stepMenu(st) {
  return [
    { label: 'Done', hint: 'Space', run: () => done(st) },
    { label: 'Edit', hint: 'e', run: () => openStepDialog(st) },
    { label: 'Waits for…', hint: 'w', run: () => openWaitsFor(st) },
    'separator',
    { label: 'Delete', hint: 'd', danger: true, run: () => removeStep(st) },
  ];
}

function done(st) {
  app.run(api.updateStep(st.id, { done: true }), { undo: { label: 'Step done', run: () => api.updateStep(st.id, { done: false }) } });
}

function removeStep(st) {
  let snap = null;
  app.run(api.deleteStep(st.id), {
    undo: { label: 'Step deleted', run: () => api.restore(snap) },
    done: (res) => { snap = res.snapshot; },
  });
}

async function resetProject(p) {
  const open = p.steps.filter((x) => !x.done).length;
  if (!await confirmDialog('Reset the steps', `Remove the ${plural(open, 'open step')} of “${p.name}” and their links? The hours left stay, not split yet, and Today shows the /project command to split it again.`, { okText: 'Reset' })) return;
  let snap = null;
  app.run(api.resetProject(p.id), {
    undo: { label: 'Steps reset', run: () => api.restore(snap) },
    done: (res) => { snap = res.snapshot; },
  });
}

async function removeProject(p) {
  const text = p.focus
    ? `Delete “${p.name}”? It waits to be closed: the next /project takes its last Focus measure and writes its calibration line.`
    : `Delete “${p.name}” and its steps?`;
  if (!await confirmDialog('Delete the project', text, { okText: 'Delete' })) return;
  let snap = null;
  app.run(api.deleteProject(p.id), {
    undo: { label: 'Project deleted', run: () => (snap?.projects ? api.restore(snap) : api.reopenProject(p.id)) },
    done: (res) => {
      snap = res.closing ? null : res.snapshot;
      if (res.closing) toast('Run /project in Claude Code to close it');
    },
  });
}

function measured(p) {
  if (!p.focus && !p.measure) return null;
  let text;
  if (p.measure) {
    const m = p.measure;
    const per = m.steps ? ` — ≈ ${hours(m.hours / m.steps)} per step` : '';
    text = [`Last measure ${shortDate(m.at.slice(0, 10))}: ${hours(m.hours)} in Focus for ${plural(m.steps, 'step')}${per}.`,
      h('br'), 'The next ', h('code', {}, `/project ${p.name}`), ' reads Focus again.'];
  } else {
    text = ['No measure yet: the next ', h('code', {}, `/project ${p.name}`), ` reads Focus (“${p.focus}”).`];
  }
  return h('section', { class: 'section' },
    h('h2', { class: 'section-title' }, 'Measured'),
    h('div', { class: 'measure' }, text));
}
