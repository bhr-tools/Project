// Today: what to run in Claude Code, what is due today, the three projects
// that ask the most (their next step each), and what every project asks.
import { h, clear, icon, isMobile } from '/kit/js/dom.js';
import { confirmDialog } from '/kit/js/overlay.js';
import { app } from './app.js';
import { api } from './api.js';
import { hours, pace, projectMeta, commandButton, plural, aim, aimNodes, colorDot } from './util.js';
import { openProposal } from './dialogs.js';

const CARDS = 3;

export function todayKeys() {
  return [
    { keys: ['o'], label: 'Other projects', group: 'Today', run: () => { app.ui.others = !app.ui.others; app.setState(app.state); } },
    { keys: ['s'], label: 'Next steps', group: 'Today', run: () => { app.ui.openCards = !app.ui.openCards; app.setState(app.state); } },
  ];
}

export function renderToday(main) {
  const s = app.state;
  // A card is something to do now: a next step that waits for nothing.
  const ready = s.projects.filter((p) => p.next && !(p.blocked || []).length);
  const cards = ready.slice(0, CARDS);
  const others = s.projects.filter((p) => !cards.includes(p));
  clear(main, h('div', { class: 'today' },
    alerts(s),
    todaySection(s),
    nextSection(s, cards, others),
    chartSection(s)));
}

// ---------------------------------------------------------------------------

function alerts(s) {
  if (!s.alerts.length) return null;
  return h('section', { class: 'alerts' }, s.alerts.map((a) => {
    if (a.kind === 'proposal') {
      return h('div', { class: 'alert proposal' },
        icon('inbox'),
        h('span', { class: 'alert-text' }, a.text),
        h('button', { type: 'button', class: 'button primary', onclick: () => openProposal(a.proposal) }, 'Review'));
    }
    const copy = commandButton(a.cmd);
    const skip = a.kind === 'close'
      ? h('button', {
        type: 'button', class: 'button', title: 'Delete it without its last measure',
        onclick: async () => {
          if (!await confirmDialog('Skip the closing', 'Delete this project without its last Focus measure and calibration line?', { okText: 'Delete' })) return;
          app.run(api.forgetProject(a.project_id), {
            undo: { label: 'Project deleted', run: () => api.restore(lastSnapshot) },
            done: (res) => { lastSnapshot = res.snapshot; },
          });
        },
      }, 'Skip')
      : null;
    return h('div', { class: 'alert' }, icon('terminal'), h('span', { class: 'alert-text' }, a.text), copy, skip);
  }));
}

let lastSnapshot = null;

// ---------------------------------------------------------------------------

function todaySection(s) {
  // What is done leaves at once: the Undo toast brings it back.
  const items = s.today_items.filter((t) => !t.done);
  if (!items.length) return null;
  return h('section', { class: 'section' },
    h('h2', { class: 'section-title' }, 'Today'),
    h('div', { class: 'group' }, items.map((t) => {
      if (t.kind === 'date') {
        return h('button', { type: 'button', class: 'row today-row', onclick: () => app.go('projects', { project: t.project_id }) },
          h('span', { class: 'row-icon' }, icon('flag')),
          h('span', { class: 'row-title' }, t.title),
          h('span', { class: 'row-meta' }, t.meta));
      }
      const check = () => {
        if (t.kind === 'recurrence') {
          app.run(api.markRecurrence(t.id, s.today, true), { undo: { label: 'Done', run: () => api.markRecurrence(t.id, s.today, false) } });
        } else {
          app.run(api.updateStep(t.id, { done: true }), { undo: { label: 'Step done', run: () => api.updateStep(t.id, { done: false }) } });
        }
      };
      return h('label', { class: 'row today-row' },
        h('input', { type: 'checkbox', class: 'check', onchange: check }),
        h('span', { class: 'row-title' }, t.title),
        h('span', { class: 'row-meta' }, t.meta));
    })));
}

// ---------------------------------------------------------------------------

function nextSection(s, cards, others) {
  if (!s.projects.length) {
    return h('section', { class: 'section' },
      h('h2', { class: 'section-title' }, 'Next'),
      h('div', { class: 'empty' },
        h('p', {}, 'No project yet.'),
        h('p', {}, h('span', { class: 'keys-hint' }, 'Create one with ', h('kbd', {}, 'a'), ', or let '),
          h('span', { class: 'touch-hint' }, 'Create one in Projects, or let '), h('code', {}, '/project'), ' in Claude Code propose it.')));
  }
  return h('section', { class: 'section' },
    h('div', { class: 'section-head' },
      h('h2', { class: 'section-title' }, 'Next'),
      h('span', { class: 'section-hint' }, 'Pick the one you feel like doing. Checking a step brings the next one of its project.')),
    h('div', { class: 'cards' }, cards.map(card)),
    nextActions(cards, others),
    app.ui.others && others.length ? h('div', { class: 'group others' }, others.map((p) => {
      const next = p.steps.find((x) => x.id === p.next);
      const waits = (p.blocked || []).map((id) => app.step(id)).filter(Boolean);
      return h('button', { type: 'button', class: 'row', onclick: () => app.go('projects', { project: p.id }) },
        h('span', { class: ['other-name', p.over && 'over'] }, p.name),
        h('span', { class: 'row-title muted' }, next ? next.title : 'No step',
          waits.length ? h('span', { class: 'waits-link small' }, ` · waits for ${waits.map((b) => `${b.project.name} · ${b.step.title}`).join(', ')}`) : null),
        h('span', { class: 'row-meta mono' }, p.demand ? pace(p.demand) : ''));
    })) : null);
}

// Side by side, the cards of a row unfold together (no half-empty row), so
// one button under the row unfolds them; on a phone each card is a row of
// its own and keeps its own toggle.
const hasMore = (p) => !p.single && (p.steps.filter((x) => !x.done).length > 1 || p.unsplit > 0);

function nextActions(cards, others) {
  const steps = !isMobile() && cards.some(hasMore) ? h('button', {
    type: 'button', class: 'button steps-toggle',
    onclick: () => { app.ui.openCards = !app.ui.openCards; app.setState(app.state); },
  }, app.ui.openCards ? 'Hide the next steps' : 'Next steps') : null;
  const more = others.length ? h('button', {
    type: 'button', class: 'button others-toggle',
    onclick: () => { app.ui.others = !app.ui.others; app.setState(app.state); },
  }, app.ui.others ? 'Hide the other projects' : `+ ${plural(others.length, 'other project')}`) : null;
  return steps || more ? h('div', { class: 'next-actions' }, steps, more) : null;
}

function card(p) {
  const s = app.state;
  const open = isMobile() ? app.ui.openCard === p.id : !!app.ui.openCards;
  const openSteps = p.steps.filter((x) => !x.done);
  const next = openSteps[0];
  const pulled = p.pulled_by ? app.step(p.pulled_by) : null;
  const blockedBy = (p.blocked || []).map((id) => app.step(id)).filter(Boolean);

  const check = (step) => app.run(api.updateStep(step.id, { done: true }), {
    undo: { label: 'Step done', run: () => api.updateStep(step.id, { done: false }) },
  });

  let body;
  if (next) {
    body = h('label', { class: ['next-step', blockedBy.length && 'blocked'] },
      h('input', { type: 'checkbox', class: 'check', disabled: blockedBy.length > 0, onchange: () => check(next) }),
      h('span', { class: 'next-title' }, next.title,
        blockedBy.map((b) => h('a', {
          class: 'waits-link', href: `#projects/${b.project.id}`,
          onclick: (e) => { e.preventDefault(); app.go('projects', { project: b.project.id, step: b.step.id }); },
        }, icon('arrowLeft'), `waits for ${b.project.name} · ${b.step.title}`))));
  } else {
    body = h('div', { class: 'no-step' }, 'No step left: run ', h('code', {}, `/project ${p.name}`));
  }

  if (p.single) {
    const meta = [...(p.date ? aimNodes(p, s.today) : ['No date']), ` · ≈ ${hours(p.left ?? 0)}`];
    return h('article', { class: 'card single' },
      h('div', { class: 'card-head' },
        h('span', { class: 'card-kind' }, 'Task'),
        h('span', { class: 'card-pace mono' }, pace(p.demand || 0))),
      next ? h('label', { class: 'next-step' },
        h('input', { type: 'checkbox', class: 'check', onchange: () => check(next) }),
        h('span', { class: ['next-title', p.over && 'over'] }, next.title)) : null,
      h('div', { class: 'card-meta' }, meta),
      skipLine(p));
  }
  return h('article', { class: 'card' },
    h('div', { class: 'card-head' },
      colorDot(p),
      h('a', { class: ['card-name', p.over && 'over'], href: `#projects/${p.id}`, onclick: (e) => { e.preventDefault(); app.go('projects', { project: p.id }); } }, p.name),
      h('span', { class: 'card-pace mono' }, pace(p.demand || 0))),
    h('div', { class: 'card-meta' }, projectMeta(p, s.today)),
    skipLine(p),
    // Not linked to Focus: a quiet reminder (its hours cannot be measured).
    !p.focus ? h('span', { class: 'no-focus', title: 'Its hours cannot be measured: give it its Focus name (Edit)' }, 'No Focus project') : null,
    pulled ? h('div', { class: 'pulled' }, icon('link'), `Pulled up by ${pulled.project.name}: ${pulled.step.title}`) : null,
    body,
    isMobile() && hasMore(p) ? h('button', {
      type: 'button', class: 'card-toggle',
      onclick: () => { app.ui.openCard = open ? null : p.id; app.setState(app.state); },
    }, open ? 'Hide the next steps ‹' : 'Next steps ›') : null,
    open ? h('ol', { class: 'card-steps', start: 2 },
      openSteps.slice(1).map((x) => h('li', {}, x.title,
        x.waits_for.filter((w) => app.step(w) && !app.step(w).step.done).map((w) => {
          const b = app.step(w);
          return h('span', { class: 'waits-link small' }, `waits for ${b.project.name} · ${b.step.title}`);
        }))),
      p.unsplit > 0 ? h('li', { class: 'rest' }, `Not split yet ≈ ${hours(p.unsplit)}`) : null) : null);
}

// What a day without it costs, only when it matters (60 h over 60 days: no
// line; 3 h over 3 days: +0.5 h/day).
const SKIP_SHOWN = 0.1;

function skipLine(p) {
  const more = (p.skip || 0) - (p.demand || 0);
  if (more < SKIP_SHOWN) return null;
  return h('div', { class: 'skip', title: `Not touched today, it asks ${pace(p.skip)} from tomorrow` }, `Skip today: +${pace(more)}`);
}

// ---------------------------------------------------------------------------

function chartSection(s) {
  // Bars by what each asks (the cards follow the cost of a skipped day).
  const asked = s.projects.filter((p) => p.demand > 0).sort((a, b) => b.demand - a.demand);
  if (!asked.length) return null;
  const max = Math.max(...asked.map((p) => p.demand));
  return h('section', { class: 'section' },
    h('div', { class: 'section-head' },
      h('h2', { class: 'section-title' }, 'What each project asks'),
      h('span', { class: 'pace-total', title: s.habits > 0 ? `Of which ${pace(s.habits)} for the habits` : null }, 'To keep every date: ',
        h('strong', { class: 'mono accent' }, `≈ ${pace(s.total)}`),
        h('span', { class: 'muted' }, ` · ${hours(s.total * 7)}/week`),
        s.skip_total - s.total >= SKIP_SHOWN ? h('span', { class: 'muted', title: 'What keeping every date would ask from tomorrow if nothing is done today' }, ` · a day off: +${pace(s.skip_total - s.total)}`) : null)),
    h('figure', { class: 'chart', attrs: { role: 'img', 'aria-label': 'Hours per day asked by each project' } },
      asked.map((p) => {
        const a = aim(p, s.today);
        const kind = a ? `${a.over || a.day === p.date ? 'date' : 'target'} · ${a.day.slice(8)}/${a.day.slice(5, 7)}` : p.weekly ? `weekly · ${hours(p.weekly)}` : 'pulled up';
        const bar = h('div', { class: 'bar-fill' });
        bar.style.width = `${Math.max(2, (p.demand / max) * 100)}%`;
        if (p.color) bar.style.setProperty('--project', p.color);
        return h('button', {
          type: 'button', class: 'bar-row', title: `${p.name}: ${p.demand.toFixed(2)} h/day`,
          onclick: () => app.go('projects', { project: p.id }),
        },
        h('span', { class: ['bar-label', p.over && 'over'] }, p.name, h('span', { class: 'bar-kind' }, kind)),
        h('span', { class: 'bar-track' }, bar),
        h('span', { class: 'bar-value mono' }, `${(Math.round(p.demand * 10) / 10).toFixed(1)} h/d`));
      })));
}
