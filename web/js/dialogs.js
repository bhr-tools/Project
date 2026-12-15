// Dialogs: a project, a step, what a step waits for, a proposal from
// /project, and the settings (recurrences, access for
// /project).
import { h, clear, icon } from '/kit/js/dom.js';
import { openModal, confirmDialog, promptDialog, toast } from '/kit/js/overlay.js';
import { attachSuggest } from '/kit/js/suggest.js';
import { dateField } from '/kit/js/datefield.js';
import { app } from './app.js';
import { api } from './api.js';
import { hours, copyText, weekdayNames, plural, shortDate } from './util.js';

function field(label, control, hint) {
  return h('label', { class: 'field' }, h('span', { class: 'field-label' }, label), control, hint ? h('span', { class: 'field-hint' }, hint) : null);
}

let formIds = 0;

/** Cancel and the main action, in the dialog's footer (a bar at the bottom on phones). */
function actions(form, label, cancel) {
  form.id ||= `form-${++formIds}`;
  return [
    h('button', { type: 'button', class: 'button', onclick: cancel }, 'Cancel'),
    h('button', { type: 'submit', class: 'button primary', attrs: { form: form.id } }, label),
  ];
}

function num(v) {
  if (v === '' || v == null) return null;
  const n = Number(String(v).replace(',', '.'));
  return Number.isFinite(n) ? n : NaN;
}

// ---------------------------------------------------------------------------
// Project
// ---------------------------------------------------------------------------

/**
 * A project, or a single task (one step, a date, a duration: created in one
 * go, gone the day after it is done). mode: 'project' or 'task' for a new one.
 */
export function openProjectDialog(p, mode = 'project') {
  const kind0 = !p ? 'date' : p.date ? 'date' : p.weekly ? 'weekly' : 'none';
  let single = p ? !!p.single : mode === 'task';
  const name = h('input', { class: 'input', name: 'name', value: p?.name || '', maxLength: 120, autocomplete: 'off', required: true });
  const kind = h('div', { class: 'segmented wide' }, [['date', 'A date'], ['weekly', 'Every week'], ['none', 'Neither']].map(([k, label]) => h('button', {
    type: 'button', dataset: { kind: k }, class: k === kind0 ? 'active' : '',
    onclick: (e) => { for (const b of kind.children) b.classList.toggle('active', b === e.currentTarget); show(); },
  }, label)));
  const date = dateField({ value: p?.date || '', placeholder: 'e.g. 28/12', label: 'Date' });
  date.input.name = 'date';
  const weekly = h('input', { class: 'input', type: 'number', name: 'weekly', min: 0, max: 100, step: 0.5, value: p?.weekly || '' });
  const left = h('input', { class: 'input', type: 'number', name: 'left', min: 0, step: 0.5, value: p ? Math.round((p.left ?? 0) * 10) / 10 : '' });
  const focus = h('input', { class: 'input', name: 'focus', value: p?.focus || '', maxLength: 120, autocomplete: 'off', placeholder: 'e.g. Deepwork' });

  const nameField = field('Name', name);
  const kindField = h('div', { class: 'field' }, h('span', { class: 'field-label' }, 'Due'), kind);
  const dateRow = field('Date', date.el, 'The day it is due. Ready the day before.');
  const weeklyField = field('Hours a week', weekly, 'Asked again every Monday; a week missed is not carried over.');
  // Hours by hand only for a single task: a project's hours are /project's.
  const leftField = field('Takes ≈ (hours)', left);
  const hoursRow = leftField;
  const focusField = field('Name in Focus', focus, 'Optional: its hours are measured at each /project, then frozen here.');
  const type = p ? null : h('div', { class: 'segmented wide' }, [['project', 'Project'], ['task', 'Single task']].map(([k, label]) => h('button', {
    type: 'button', class: (k === 'task') === single ? 'active' : '',
    onclick: (e) => { for (const b of type.children) b.classList.toggle('active', b === e.currentTarget); single = k === 'task'; show(); name.focus(); },
  }, label)));
  const show = () => {
    const k = kind.querySelector('.active').dataset.kind;
    nameField.querySelector('.field-label').textContent = single ? 'Task' : 'Name';
    kindField.hidden = single;
    dateRow.hidden = !single && k !== 'date';
    dateRow.querySelector('.field-hint').textContent = single ? 'Optional: the day it is due.' : 'The day it is due. Ready the day before.';
    weeklyField.hidden = single || k !== 'weekly';
    hoursRow.hidden = !single;
    focusField.hidden = single;
    modal?.el.querySelector('.modal-title') && (modal.el.querySelector('.modal-title').textContent = title());
  };
  const title = () => (p ? (single ? 'Edit the task' : 'Edit the project') : single ? 'New task' : 'New project');

  let modal;
  const form = h('form', {
    class: 'form',
    onsubmit: async (e) => {
      e.preventDefault();
      const k = kind.querySelector('.active').dataset.kind;
      const body = { name: name.value };
      const l = num(left.value);
      if (Number.isNaN(l)) { toast('Hours: a number', { type: 'error' }); return; }
      if (single) {
        body.date = date.value;
        if (l != null) body.left = l;
        if (!p) body.single = true;
      } else {
        if (k === 'date') {
          if (!date.value) { toast('Which date?', { type: 'error' }); return; }
          body.date = date.value;
        } else {
          body.date = '';
          body.weekly = k === 'weekly' ? num(weekly.value) || 0 : 0;
        }
        body.focus = focus.value;
      }
      let undo = null;
      let id = p?.id;
      if (p) {
        // Undo puts back what it was: the date and the rhythm go together.
        const was = { name: p.name, date: p.date || '', weekly: p.weekly || 0, focus: p.focus || '' };
        if (body.left != null) was.left = p.left ?? 0;
        const changed = Object.keys(body).some((k) => String(body[k] ?? '') !== String(was[k] ?? ''));
        if (changed) undo = { label: single ? 'Task edited' : 'Project edited', run: () => api.updateProject(p.id, was) };
      } else {
        undo = { label: single ? 'Task created' : 'Project created', run: () => api.forgetProject(id) };
      }
      const res = await app.run(p ? api.updateProject(p.id, body) : api.addProject(body), { undo, done: (r) => { if (r?.id) id = r.id; } });
      if (res) {
        modal.close();
        if (!p && res.id && !single) app.go('projects', { project: res.id });
      }
    },
  },
  type ? h('div', { class: 'field' }, type) : null,
  nameField, kindField, dateRow, weeklyField, hoursRow, focusField);
  modal = openModal({ title: title(), body: form, footer: actions(form, p ? 'Save' : 'Create', () => modal.close()) });
  show();
}

// ---------------------------------------------------------------------------
// Step
// ---------------------------------------------------------------------------

export function openStepDialog(st) {
  const title = h('input', { class: 'input', name: 'title', value: st.title, maxLength: 300, autocomplete: 'off' });
  const milestone = dateField({ value: st.milestone || '', placeholder: 'None', label: 'Milestone' });
  milestone.input.name = 'milestone';
  const note = h('textarea', { class: 'input', name: 'note', rows: 3, value: st.note || '' });
  let modal;
  const form = h('form', {
    class: 'form',
    onsubmit: async (e) => {
      e.preventDefault();
      const body = { title: title.value.trim(), milestone: milestone.value, note: note.value };
      const was = { title: st.title, milestone: st.milestone || '', note: st.note || '' };
      const changed = Object.keys(body).some((k) => body[k] !== was[k]);
      const res = await app.run(api.updateStep(st.id, body), changed ? { undo: { label: 'Step edited', run: () => api.updateStep(st.id, was) } } : {});
      if (res) modal.close();
    },
  },
  field('Step', title),
  field('Milestone', milestone.el, 'A real date: this step and the ones before it are due by then, with the same margin as the project.'),
  field('Note', note));
  // Every button in the footer (D7): the other action on the left.
  modal = openModal({
    title: 'Edit the step', body: form,
    footer: [
      h('button', { type: 'button', class: 'button', onclick: () => { modal.close(); openWaitsFor(st); } }, 'Waits for…'),
      h('span', { class: 'spacer' }),
      ...actions(form, 'Save', () => modal.close()),
    ],
  });
}

/** Picks the step of another project that this one waits for. */
export function openWaitsFor(st) {
  const owner = app.step(st.id)?.project;
  const choices = [];
  for (const p of app.state.projects) {
    if (p.id === owner?.id) continue;
    for (const s of p.steps) if (!s.done) choices.push({ label: `${p.name} · ${s.title}`, id: s.id });
  }
  const current = st.waits_for.map((id) => app.step(id)).filter(Boolean);
  const input = h('input', { class: 'input', placeholder: 'Search a step of another project', autocomplete: 'off' });
  let modal;
  const pick = (label) => {
    const c = choices.find((x) => x.label === label);
    if (!c) return;
    app.run(api.link(st.id, c.id), { undo: { label: 'Link added', run: () => api.unlink(st.id, c.id) } });
    modal.close();
  };
  const body = h('div', { class: 'form' },
    h('p', { class: 'muted' }, `“${st.title}” waits for…`),
    field('Step', input, 'Within a project the steps already follow their order.'),
    current.length ? h('div', { class: 'field' }, h('span', { class: 'field-label' }, 'Already waits for'),
      h('div', { class: 'group' }, current.map((c) => h('div', { class: 'row waits-row' },
        h('span', { class: 'row-title' }, h('span', { class: 'waits-project' }, c.project.name), c.step.title),
        h('button', {
          type: 'button', class: 'icon-button', title: 'Remove the link', attrs: { 'aria-label': 'Remove the link' },
          onclick: () => {
            app.run(api.unlink(st.id, c.step.id), { undo: { label: 'Link removed', run: () => api.link(st.id, c.step.id) } });
            modal.close();
          },
        }, icon('close')))))) : null);
  modal = openModal({ title: 'Waits for…', body });
  const suggest = attachSuggest(input, {
    values: () => choices.map((c) => c.label),
    title: (typed) => (typed ? 'Matching steps' : 'Steps of the other projects'),
    empty: 'No step in the other projects',
    onChoose: pick,
  });
  const close = modal.close;
  modal.close = () => { suggest.destroy(); close(); };
  input.addEventListener('keydown', (e) => { if (e.key === 'Enter') { e.preventDefault(); pick(input.value); } });
}

// ---------------------------------------------------------------------------
// Proposal
// ---------------------------------------------------------------------------

export function openProposal(id) {
  const pr = app.state.proposals.find((x) => x.id === id);
  if (!pr) return;
  const lines = pr.lines;
  const chosen = new Set(lines.map((_, i) => i));
  const count = h('span', { class: 'muted small' });
  const apply = h('button', { type: 'button', class: 'button primary' }, 'Apply');
  const boxes = [];
  // What an operation needs comes with it; what needs it goes with it.
  const needed = (i, set = new Set()) => { for (const j of lines[i].needs || []) if (!set.has(j)) { set.add(j); needed(j, set); } return set; };
  const needing = (i, set = new Set()) => { lines.forEach((l, j) => { if ((l.needs || []).includes(i) && !set.has(j)) { set.add(j); needing(j, set); } }); return set; };
  const update = () => {
    boxes.forEach((b, i) => { b.checked = chosen.has(i); });
    count.textContent = `${chosen.size} of ${lines.length} chosen`;
    apply.disabled = chosen.size === 0;
  };
  const toggle = (i, on) => {
    if (on) { chosen.add(i); for (const j of needed(i)) chosen.add(j); } else { chosen.delete(i); for (const j of needing(i)) chosen.delete(j); }
    update();
  };
  const item = (l, i) => {
    const box = h('input', { type: 'checkbox', class: 'check', checked: true, onchange: (e) => toggle(i, e.target.checked) });
    boxes[i] = box;
    return h('label', { class: ['op', l.kind === 'New step' && 'op-step'] },
      box,
      h('span', { class: 'op-body' },
        h('span', { class: 'op-line' }, h('span', { class: 'op-kind' }, l.kind), h('span', { class: 'op-text' }, l.text)),
        l.note ? h('span', { class: 'op-note' }, l.note) : null,
        l.why ? h('span', { class: 'op-why' }, l.why) : null));
  };
  // Consecutive operations on one project under its name.
  const groups = [];
  lines.forEach((l, i) => {
    const last = groups[groups.length - 1];
    if (last && last.project === l.project) last.items.push(item(l, i));
    else groups.push({ project: l.project, items: [item(l, i)] });
  });
  const setAll = (on) => { lines.forEach((_, i) => (on ? chosen.add(i) : chosen.delete(i))); update(); };
  update();
  let modal;
  apply.onclick = async () => {
    const res = await app.run(api.applyProposal(pr.id, [...chosen].sort((a, b) => a - b)), {
      undo: { label: 'Proposal applied', run: () => api.undoProposal(pr.id) },
    });
    if (res) modal.close();
  };
  modal = openModal({
    title: pr.title,
    className: 'proposal-dialog',
    body: h('div', { class: 'proposal-body' },
      pr.summary ? h('p', { class: 'proposal-summary' }, pr.summary) : null,
      h('p', { class: 'muted small' }, 'Sent by /project from Claude Code. Uncheck what you do not want: what depends on it goes too. ',
        h('button', { type: 'button', class: 'link-button', onclick: () => setAll(true) }, 'All'), ' · ',
        h('button', { type: 'button', class: 'link-button', onclick: () => setAll(false) }, 'None')),
      groups.map((g) => h('section', { class: 'op-group' },
        g.project ? h('h3', { class: 'op-project' }, g.project) : null,
        h('div', { class: 'ops' }, g.items)))),
    footer: [count, h('span', { class: 'spacer' }),
      h('button', {
        type: 'button', class: 'button',
        onclick: async () => {
          const res = await app.run(api.dismissProposal(pr.id), { undo: { label: 'Proposal dismissed', run: () => api.undoProposal(pr.id) } });
          if (res) modal.close();
        },
      }, 'Dismiss'),
      apply],
  });
}

// ---------------------------------------------------------------------------
// Settings
// ---------------------------------------------------------------------------

export function openSettings() {
  const body = h('div', { class: 'settings' });
  const modal = openModal({ title: 'Settings', body, className: 'settings-dialog' });
  const draw = async () => {
    const s = app.state;
    let tokens = [];
    let tokensError = null;
    try { tokens = await api.tokens(); } catch (err) { tokensError = err.message; }
    const days = h('input', {
      class: 'input target-days', type: 'number', min: 0, max: 60, value: s.target_days, attrs: { 'aria-label': 'Days before the date' },
      onchange: async () => {
        const was = app.state.target_days;
        const n = Math.round(Number(days.value));
        if (!Number.isFinite(n) || n === was) { days.value = was; return; }
        const res = await app.run(api.saveSettings({ target_days: n }), {
          undo: { label: 'Target changed', run: () => api.saveSettings({ target_days: was }) },
        });
        if (!res) days.value = was;
      },
    });
    clear(body,
      h('section', { class: 'section' },
        h('h3', { class: 'section-title' }, 'Target'),
        h('p', { class: 'muted small' }, 'Each dated project, and each milestone, aims to be done some days before its date: what it asks per day is worked out for that day. Once the target is passed, it aims for the date itself and shows in red. A date in the past must be moved or removed before going on.'),
        h('label', { class: 'target-row' }, days, h('span', {}, 'days before the date'))),
      h('section', { class: 'section' },
        h('h3', { class: 'section-title' }, 'Every week'),
        h('p', { class: 'muted small' }, 'What to do on some days of every week: shown in Today, no hours counted.'),
        h('div', { class: 'group' }, s.recurrences.length ? s.recurrences.map((r) => h('div', { class: 'row' },
          h('span', { class: 'row-title' }, r.title),
          h('span', { class: 'row-meta' }, (r.days.length ? r.days.map((d) => weekdayNames[d]).join(' ') : r.per_week === 7 ? 'every day' : `${r.per_week}× a week`)
            + (r.minutes ? ` · ${r.minutes === 60 ? '1 h' : `${r.minutes} min`}` : '')),
          h('button', { type: 'button', class: 'icon-button', title: 'Edit', onclick: () => recurrenceDialog(r, draw) }, icon('more')))) : h('p', { class: 'row muted' }, 'Nothing yet.')),
        h('button', { type: 'button', class: 'button', onclick: () => recurrenceDialog(null, draw) }, icon('plus'), 'Add')),
      h('section', { class: 'section' },
        h('h3', { class: 'section-title' }, 'Access for /project'),
        h('p', { class: 'muted small' }, 'A token lets /project in Claude Code read the plan and apply the proposals you agree to, nothing else. Save it in ~/.config/project/token, and this address in ~/.config/project/server.'),
        h('div', { class: 'group' }, tokensError ? h('p', { class: 'row muted' }, `Could not load the tokens: ${tokensError}`) : tokens.length ? tokens.map((t) => h('div', { class: 'row' },
          h('span', { class: 'row-title' }, t.name),
          h('span', { class: 'row-meta' }, t.used_at ? `used ${shortDate(t.used_at.slice(0, 10))}` : 'never used'),
          h('button', {
            type: 'button', class: 'button danger',
            onclick: async () => {
              if (!await confirmDialog('Revoke the token', `Revoke “${t.name}”?`, { okText: 'Revoke' })) return;
              try { await api.deleteToken(t.id); } catch (err) { toast(`Could not revoke the token: ${err.message}`, { type: 'error' }); }
              draw();
            },
          }, 'Revoke'))) : h('p', { class: 'row muted' }, 'No token yet.')),
        h('button', {
          type: 'button', class: 'button',
          onclick: async () => {
            const name = await promptDialog('New token', { placeholder: 'Where it is used, e.g. Desktop' });
            if (!name) return;
            try {
              const { token } = await api.createToken(name);
              showToken(token);
              draw();
            } catch (err) { toast(err.message, { type: 'error' }); }
          },
        }, icon('plus'), 'New token')));
  };
  draw();
  return modal;
}

function showToken(token) {
  const origin = location.origin;
  const cmd = `mkdir -p ~/.config/project && printf '%s' '${origin}' > ~/.config/project/server && printf '%s' '${token}' > ~/.config/project/token && chmod 600 ~/.config/project/token`;
  openModal({
    title: 'Token',
    body: h('div', { class: 'form' },
      h('p', {}, 'Shown once. Run this in a terminal of the computer where Claude Code runs:'),
      h('pre', { class: 'token' }, cmd),
      h('button', { type: 'button', class: 'button primary', onclick: async () => { if (await copyText(cmd)) toast('Copied'); } }, icon('copy'), 'Copy')),
  });
}

function recurrenceDialog(r, after) {
  const title = h('input', { class: 'input', value: r?.title || '', maxLength: 120, autocomplete: 'off' });
  const per = h('input', { class: 'input', type: 'number', min: 1, max: 7, value: r?.per_week || 7 });
  const days = new Set(r?.days || []);
  // A time: none, 30 min or 1 h. Longer is a weekly project.
  let minutes = r?.minutes || 0;
  const timeButtons = h('div', { class: 'segmented wide' }, [[0, 'None'], [30, '30 min'], [60, '1 h']].map(([m, label]) => h('button', {
    type: 'button', class: m === minutes ? 'active' : '', attrs: { 'aria-pressed': String(m === minutes) },
    onclick: (e) => {
      minutes = m;
      for (const b of timeButtons.children) { b.classList.toggle('active', b === e.currentTarget); b.setAttribute('aria-pressed', String(b === e.currentTarget)); }
    },
  }, label)));
  const dayButtons = h('div', { class: 'segmented wide' }, weekdayNames.map((d, i) => h('button', {
    type: 'button', class: days.has(i) ? 'active' : '',
    onclick: (e) => { if (days.has(i)) days.delete(i); else days.add(i); e.currentTarget.classList.toggle('active'); },
  }, d)));
  let modal;
  const form = h('form', {
    class: 'form',
    onsubmit: async (e) => {
      e.preventDefault();
      let id = r?.id;
      const undo = r
        ? { label: 'Edited', run: () => api.saveRecurrence(r.id, { title: r.title, per_week: r.per_week, days: r.days, minutes: r.minutes || 0 }) }
        : { label: 'Added', run: () => api.deleteRecurrence(id) };
      const res = await app.run(api.saveRecurrence(r?.id, { title: title.value, per_week: Number(per.value) || 7, days: [...days].sort(), minutes }), {
        undo, done: (x) => { if (x?.id) id = x.id; },
      });
      if (res) { modal.close(); after(); }
    },
  },
  field('What', title),
  field('Times a week', per, 'Shown each day until done that many times this week.'),
  h('div', { class: 'field' }, h('span', { class: 'field-label' }, 'Only on'), dayButtons, h('span', { class: 'field-hint' }, 'None chosen: any day.')),
  h('div', { class: 'field' }, h('span', { class: 'field-label' }, 'Time'), timeButtons, h('span', { class: 'field-hint' }, 'Counted in the hours a day of Today. Longer than 1 h: make it a weekly project.')));
  const remove = r ? h('button', {
      type: 'button', class: 'button danger',
      onclick: async () => {
        let snap = null;
        const res = await app.run(api.deleteRecurrence(r.id), {
          undo: { label: 'Deleted', run: () => api.restore(snap) },
          done: (x) => { snap = x.snapshot; },
        });
        if (res) { modal.close(); after(); }
      },
    }, 'Delete') : null;
  modal = openModal({
    title: r ? 'Edit' : 'Every week', body: form,
    footer: [remove, remove && h('span', { class: 'spacer' }), ...actions(form, 'Save', () => modal.close())].filter(Boolean),
  });
}

export { plural, hours };
