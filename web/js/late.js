// Dates passed: a date in the past asks nothing useful, so until each one
// (a project's date, an open step's milestone) is moved to a day ahead or
// removed, the app shows only them, in place of the view.
import { h, clear } from '/kit/js/dom.js';
import { toast } from '/kit/js/overlay.js';
import { dateField } from '/kit/js/datefield.js';
import { app } from './app.js';
import { api } from './api.js';
import { dateLabel, daysBetween, plural, colorDot } from './util.js';
import { openProposal } from './dialogs.js';

/** True while a date has passed: the app shows nothing else. */
export function blocked() {
  return !!app.state?.late?.length && !app.offline;
}

export function renderLate(main) {
  const s = app.state;
  const n = s.late.length;
  const proposal = s.proposals[0];
  clear(main, h('div', { class: 'late-page' },
    h('header', { class: 'late-head' },
      h('h2', { class: 'late-title' }, n === 1 ? 'A date has passed' : `${n} dates have passed`),
      h('p', { class: 'late-lead' }, 'A date in the past asks nothing. Give it a day ahead, or remove it, and the plan comes back.')),
    proposal ? h('div', { class: 'late-proposal' },
      h('span', {}, `/project sent “${proposal.title}”: it may settle it.`),
      h('button', { type: 'button', class: 'button', onclick: () => openProposal(proposal.id) }, 'Review')) : null,
    h('div', { class: 'late-list' }, s.late.map((item) => lateCard(item, s.today)))));
  // The first field, ready to type a day.
  if (!matchMedia('(pointer: coarse)').matches) main.querySelector('.late-card .date-input')?.focus();
}

function lateCard(item, today) {
  const p = app.project(item.project_id);
  const ago = daysBetween(item.date, today);
  const milestone = item.kind === 'milestone';
  const was = h('span', { class: 'late-was' },
    `${milestone ? 'Milestone' : item.single ? 'Due' : 'Date'} ${dateLabel(item.date, today)} · `,
    h('span', { class: 'late-ago' }, ago === 1 ? 'yesterday' : `${plural(ago, 'day')} ago`));

  const field = dateField({
    value: '', optional: false, placeholder: 'New date', label: milestone ? 'New milestone' : 'New date',
    onChange: (day) => {
      if (!day) return;
      if (day <= today) {
        field.input.classList.add('invalid');
        toast('Pick a day after today', { type: 'error' });
        return;
      }
      move(item, day);
    },
  });

  const actions = milestone
    ? [
      h('button', { type: 'button', class: 'button', onclick: () => move(item, '') }, 'Remove the milestone'),
      h('button', { type: 'button', class: 'button', onclick: () => stepDone(item) }, 'Step done'),
    ]
    : [
      h('button', { type: 'button', class: 'button', onclick: () => move(item, '') }, 'Remove the date'),
      h('button', { type: 'button', class: 'button', onclick: () => remove(item, p) }, item.single ? 'Delete the task' : 'Delete the project'),
    ];

  const card = h('article', { class: 'late-card' },
    h('div', { class: 'late-what' },
      p ? colorDot(p) : null,
      h('span', { class: 'late-project' }, item.project),
      milestone ? h('span', { class: 'late-step' }, item.title) : null),
    was,
    h('div', { class: 'late-actions' }, field.el, h('span', { class: 'late-or' }, 'or'), actions));
  if (p?.color) card.style.setProperty('--project', p.color);
  return card;
}

/** A new day ('' removes it); Undo puts the old one back. */
function move(item, day) {
  if (item.kind === 'milestone') {
    app.run(api.updateStep(item.step_id, { milestone: day }), {
      undo: { label: day ? 'Milestone moved' : 'Milestone removed', run: () => api.updateStep(item.step_id, { milestone: item.date }) },
    });
  } else {
    app.run(api.updateProject(item.project_id, { date: day }), {
      undo: { label: day ? 'Date moved' : 'Date removed', run: () => api.updateProject(item.project_id, { date: item.date }) },
    });
  }
}

function stepDone(item) {
  app.run(api.updateStep(item.step_id, { done: true }), {
    undo: { label: 'Step done', run: () => api.updateStep(item.step_id, { done: false }) },
  });
}

/** The project is over: deleted, or waiting for /project to close it (Focus). */
function remove(item, p) {
  let snap = null;
  app.run(api.deleteProject(item.project_id), {
    undo: { label: item.single ? 'Task deleted' : 'Project deleted', run: () => (snap?.projects ? api.restore(snap) : api.reopenProject(item.project_id)) },
    done: (res) => {
      snap = res.closing ? null : res.snapshot;
      if (res.closing) toast(`Run /project in Claude Code to close ${p?.name || 'it'}`);
    },
  });
}
