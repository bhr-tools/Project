// Deadlines: every dated project on a timeline from today, its milestones,
// and what it asks per day. Weekly projects have no date: one line below.
// Under it, the pace up to each date, with periods to try (pace.js).
import { h, clear } from '/kit/js/dom.js';
import { app } from './app.js';
import { paceSection } from './pace.js';
import { hours, dateLabel, daysLeft, daysShort, shortDate, daysBetween, parseDay, monthName, plural, aim } from './util.js';

export const ZOOMS = [
  { id: '1w', label: '1 week', days: 7 },
  { id: '2w', label: '2 weeks', days: 14 },
  { id: '6w', label: '6 weeks', days: 42 },
  { id: '3m', label: '3 months', days: 91 },
  { id: 'all', label: 'All', days: null },
];

const WEEKDAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

/** "Mon 14" when there is room, else just "14". */
function dayLabel(day, wide) {
  const n = day.getUTCDate();
  return wide ? `${WEEKDAYS[day.getUTCDay()]} ${n}` : String(n);
}

export function deadlineKeys() {
  return [
    { keys: ['z'], label: 'Zoom', group: 'Deadlines', run: () => {
      const i = ZOOMS.findIndex((z) => z.id === (app.ui.zoom || '3m'));
      app.ui.zoom = ZOOMS[(i + 1) % ZOOMS.length].id;
      app.setState(app.state);
    } },
  ];
}

export function renderDeadlines(main) {
  const s = app.state;
  const dated = s.projects.filter((p) => p.date).sort((a, b) => a.date.localeCompare(b.date) || a.name.localeCompare(b.name));
  const weekly = s.projects.filter((p) => !p.date && p.weekly);
  const zoom = ZOOMS.find((z) => z.id === (app.ui.zoom || '3m'));
  const last = dated.length ? daysBetween(s.today, dated[dated.length - 1].date) : 0;
  const span = zoom.days ?? Math.max(14, last + 7);
  // Short window: one mark per day instead of one per month.
  const daily = span <= 21;
  const pct = (d) => `${Math.max(0, Math.min(100, (d / span) * 100))}%`;

  // Month labels and week lines.
  const months = [];
  const start = parseDay(s.today);
  for (let d = daily ? 0 : 1; d < span; d++) {
    const day = new Date(start.getTime() + d * 86400000);
    if (daily) months.push({ d, label: dayLabel(day, span <= 8) });
    else if (day.getUTCDate() === 1) months.push({ d, label: monthName(day.getUTCMonth()) });
  }
  const weeks = [];
  if (daily) for (let d = 1; d < span; d++) weeks.push(d);
  else for (let d = (7 - s.weekday) % 7 || 7; d < span; d += 7) weeks.push(d);

  const scale = h('div', { class: 'tl-scale' }, months.map((m) => {
    // A month that starts at the very end has no room for its name on a phone.
    const el = h('span', { class: ['tl-month', !daily && m.d > span * 0.8 && 'edge'] }, m.label);
    el.style.left = pct(m.d);
    return el;
  }));
  const grid = h('div', { class: 'tl-grid', attrs: { 'aria-hidden': 'true' } },
    weeks.map((d) => { const el = h('span', { class: 'tl-week' }); el.style.left = pct(d); return el; }),
    h('span', { class: 'tl-today' }));

  const rows = dated.map((p) => {
    const d = daysBetween(s.today, p.date);
    const inside = d <= span;
    // The bar runs to what the project aims for: its target, or its date
    // once the target is passed.
    const a = aim(p, s.today);
    const bar = h('span', { class: ['tl-bar', a.over && 'over'], title: a.day !== p.date ? `Target · ${dateLabel(a.day, s.today)}` : null });
    bar.style.width = pct(Math.max(0, daysBetween(s.today, a.day)));
    const marks = [];
    for (const st of p.steps) {
      if (!st.milestone || st.done) continue;
      const md = daysBetween(s.today, st.milestone);
      if (md < 0 || md > span) continue;
      const m = h('span', { class: 'tl-milestone', title: `${st.title} · ${dateLabel(st.milestone, s.today)}` });
      m.style.left = pct(md);
      marks.push(m);
    }
    let end = null;
    if (inside) {
      end = h('span', { class: ['tl-date', d < 0 && 'late'], title: `${p.name} · ${dateLabel(p.date, s.today)} · ${daysLeft(p.date, s.today)}` });
      end.style.left = pct(Math.max(0, d));
    }
    const row = h('a', {
      class: 'tl-row', href: `#projects/${p.id}`,
      onclick: (e) => { e.preventDefault(); app.go('projects', { project: p.id }); },
    },
    h('span', { class: ['tl-name', a.over && 'over'] }, p.name, h('span', { class: 'tl-sub' },
      h('span', { class: ['aim', a.over && 'over'] }, a.main), ` · ${a.over || a.day === p.date ? dateLabel(p.date, s.today) : a.quiet} · ≈ ${hours(p.left ?? 0)}`)),
    h('span', { class: 'tl-pace mono' }, `${(Math.round((p.demand || 0) * 10) / 10).toFixed(1)} h/d`),
    h('span', { class: 'tl-track' }, bar, marks, end),
    // A date past the window: short, in a column of its own after the chart.
    h('span', { class: 'tl-end', title: inside ? null : dateLabel(p.date, s.today) }, inside ? null : `${shortDate(p.date)} · ${daysShort(p.date, s.today)} ›`));
    if (p.color) row.style.setProperty('--project', p.color);
    return row;
  });

  clear(main, h('div', { class: 'deadlines' },
    h('div', { class: 'tl-head' },
      h('span', { class: 'muted' }, dated.length ? `${plural(dated.length, 'dated project')}, nearest first` : 'No dated project'),
      h('div', { class: 'segmented', attrs: { role: 'group', 'aria-label': 'Zoom' } }, ZOOMS.map((z) => h('button', {
        type: 'button', class: z.id === zoom.id ? 'active' : '', attrs: { 'aria-pressed': String(z.id === zoom.id) },
        onclick: () => { app.ui.zoom = z.id; app.setState(app.state); },
      }, z.label)))),
    dated.length ? h('div', { class: 'timeline' },
      h('div', { class: 'tl-row tl-header' }, h('span', { class: 'tl-name' }), h('span', { class: 'tl-pace' }), h('span', { class: 'tl-track' }, scale), h('span')),
      h('div', { class: 'tl-body' },
        h('div', { class: 'tl-row tl-grid-row' }, h('span', { class: 'tl-name' }), h('span', { class: 'tl-pace' }), h('span', { class: 'tl-track' }, grid), h('span')),
        rows)) : null,
    h('div', { class: 'tl-legend' },
      weekly.length ? h('span', {}, 'Weekly, no date: ', weekly.map((p, i) => [i ? ' · ' : '', h('strong', {}, p.name), ` ${hours(p.weekly)}/wk`])) : null,
      h('span', { class: 'spacer' }),
      h('span', { class: 'legend-item' }, h('span', { class: 'tl-date static' }), 'date'),
      h('span', { class: 'legend-item' }, h('span', { class: 'tl-milestone static' }), 'milestone'),
      h('span', { class: 'legend-item' }, h('span', { class: 'tl-today static' }), 'today')),
    paceSection(zoom.days)));
}
