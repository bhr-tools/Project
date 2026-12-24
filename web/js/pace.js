// Pace: the staircase of the dated work (the hours due by each date) and the
// smoothest pace that keeps every date, in periods whose h/day never rises.
// Simulations: periods where you set the h/day yourself (holidays at 2 h/day);
// the pace of the other days is worked out again around them. Each period is
// shown or hidden, to compare without deleting it; two periods that overlap
// are never shown together. Periods are a try, kept on this device only:
// they never change the plan.
import { h, icon } from '/kit/js/dom.js';
import { dateField } from '/kit/js/datefield.js';
import { app } from './app.js';
import { hours, pace, dateLabel, daysBetween, parseDay, monthName, plural } from './util.js';

const KEY = 'project.pace.periods';

function loadPeriods(today) {
  if (!app.ui.periods) {
    try { app.ui.periods = JSON.parse(localStorage.getItem(KEY) || '[]'); } catch { app.ui.periods = []; }
  }
  // A period over is dropped.
  app.ui.periods = app.ui.periods.filter((p) => p && p.to >= today && p.from <= p.to && p.rate >= 0);
  return app.ui.periods;
}

function savePeriods(list) {
  app.ui.periods = list;
  try { localStorage.setItem(KEY, JSON.stringify(list)); } catch { /* private window: kept for this visit */ }
  app.setState(app.state);
}

const shown = (p) => p.shown !== false;
const overlap = (a, b) => a.from <= b.to && b.from <= a.to;

/** Shows (hiding the periods it overlaps) or hides a period. */
function toggle(periods, period) {
  const on = !shown(period);
  savePeriods(periods.map((p) => {
    if (p === period) return { ...p, shown: on };
    return on && shown(p) && overlap(p, period) ? { ...p, shown: false } : p;
  }));
}

const addDays = (day, n) => {
  const d = parseDay(day);
  d.setUTCDate(d.getUTCDate() + n);
  return d.toISOString().slice(0, 10);
};

/**
 * The plan, slot by slot (slot k = today + k days). Due work at offset d
 * must be done in slots before d (due today: in today's slot). Fixed slots
 * keep their h/day; the free ones get the smoothest pace: from the start,
 * the steepest line to a due point (counted in free days), then again from
 * there. Returns { rates, fixed, segments, short } where short lists the
 * dates the set periods make impossible.
 */
export function planPace(due, today, periods) {
  const points = due.map((d) => ({ at: Math.max(1, daysBetween(today, d.day)), hours: d.hours, day: d.day, marks: d.marks || [] }));
  const last = points.length ? points[points.length - 1].at : 0;
  const K = Math.max(last, ...periods.map((p) => daysBetween(today, p.to) + 1), 1);
  const fixed = new Array(K).fill(null);
  for (const p of periods) {
    for (let k = Math.max(0, daysBetween(today, p.from)); k <= Math.min(K - 1, daysBetween(today, p.to)); k++) fixed[k] = p.rate;
  }
  // Free days and fixed work before each slot.
  const freeBefore = [0];
  const fixedBefore = [0];
  for (let k = 0; k < K; k++) {
    freeBefore.push(freeBefore[k] + (fixed[k] == null ? 1 : 0));
    fixedBefore.push(fixedBefore[k] + (fixed[k] ?? 0));
  }
  // What the free days must have done by each due point.
  let work = 0;
  const need = [];
  const short = [];
  for (const p of points) {
    work += p.hours;
    const n = freeBefore[p.at];
    const r = work - fixedBefore[p.at];
    if (r > 1e-6 && n === 0) short.push({ day: p.day, hours: r });
    else need.push({ n, r });
  }
  // The taut line over free days.
  const freeRate = [];
  let cn = 0;
  let cr = 0;
  for (;;) {
    let best = null;
    for (const q of need) {
      if (q.n <= cn) continue;
      const slope = (q.r - cr) / (q.n - cn);
      if (!best || slope > best.slope + 1e-9 || (Math.abs(slope - best.slope) <= 1e-9 && q.n > best.n)) best = { slope, n: q.n, r: q.r };
    }
    if (!best || best.slope <= 1e-9) break;
    for (let i = cn; i < best.n; i++) freeRate[i] = best.slope;
    cn = best.n;
    cr = best.r;
  }
  const rates = [];
  for (let k = 0, i = 0; k < K; k++) {
    if (fixed[k] != null) rates.push(fixed[k]);
    else rates.push(freeRate[i++] ?? 0);
  }
  // Runs of the same pace and kind, for the list.
  const segments = [];
  for (let k = 0; k < K; k++) {
    const prev = segments[segments.length - 1];
    const isFixed = fixed[k] != null;
    if (prev && prev.fixed === isFixed && Math.abs(prev.rate - rates[k]) < 1e-6) prev.to = k;
    else segments.push({ from: k, to: k, rate: rates[k], fixed: isFixed });
  }
  return { rates, fixed, segments: segments.filter((s) => s.rate > 1e-6 || s.fixed), short, K, points };
}

// ---------------------------------------------------------------------------

/** windowDays: how many days from today the chart shows (null: the whole plan). */
export function paceSection(windowDays = null) {
  const s = app.state;
  if (!s.due?.length) return null;
  const periods = loadPeriods(s.today);
  const active = periods.filter(shown);
  const plan = planPace(s.due, s.today, active);
  return h('section', { class: 'section pace' },
    h('div', { class: 'section-head' },
      h('h2', { class: 'section-title' }, 'Pace up to each date'),
      h('span', { class: 'section-hint' }, 'The steps: the dated work due by each date. The line: the smoothest pace that keeps them all.')),
    chart(s, plan, active, windowDays),
    detail(s, plan),
    segmentList(s, plan, active, windowDays),
    periodList(s, periods),
    periodForm(s, periods),
    s.weekly + (s.habits || 0) > 0 ? h('p', { class: 'muted small' }, `${[s.weekly > 0 && 'Weekly projects', s.habits > 0 && 'habits'].filter(Boolean).join(' and ').replace(/^h/, 'H')} add ${pace(s.weekly + (s.habits || 0))} on top.`) : null);
}

const PAD = { l: 44, r: 16, t: 16, b: 34 };

function chart(s, plan, periods, windowDays) {
  // A phone draws on a narrower page: the whole span fits, the text keeps its size.
  const W = matchMedia('(max-width: 768px)').matches ? 400 : 1000;
  const H = 280;
  const { rates, K, points } = plan;
  // A short window cuts the plan: what lies after it is not drawn, and the
  // height fits what is inside (else a week would be a flat line).
  const span = windowDays ? Math.min(windowDays, K + 1) : K + 1;
  const inside = points.filter((p) => p.at <= span);
  const total = inside.reduce((a, p) => a + p.hours, 0);
  const x = (d) => PAD.l + (d / span) * (W - PAD.l - PAD.r);
  const done = [0];
  for (let k = 0; k < K; k++) done.push(done[k] + rates[k]);
  const top = Math.max(total, done[Math.min(K, span)], 1) * 1.08;
  const y = (v) => H - PAD.b - (v / top) * (H - PAD.t - PAD.b);

  // Staircase: flat, then up at each due day.
  let stairs = `M${x(0)} ${y(0)}`;
  let cum = 0;
  for (const p of inside) {
    cum += p.hours;
    stairs += `H${x(p.at)}V${y(cum)}`;
  }
  stairs += `H${x(span)}`;
  const line = done.slice(0, span + 1).map((v, k) => `${k ? 'L' : 'M'}${x(k).toFixed(1)} ${y(v).toFixed(1)}`).join('');

  // Months and weeks.
  const grid = [];
  const start = parseDay(s.today);
  const daily = span <= 21;
  for (let d = daily ? 0 : 1; d < span; d++) {
    const day = new Date(start.getTime() + d * 86400000);
    if (daily) {
      // One label a day (with the weekday when there is room), centred on its day.
      const n = day.getUTCDate();
      const label = span <= 8 ? `${['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'][day.getUTCDay()]} ${n}` : String(n);
      if (d > 0) grid.push(`<line x1="${x(d)}" y1="${PAD.t}" x2="${x(d)}" y2="${H - PAD.b}" class="week"/>`);
      grid.push(`<text x="${(x(d) + x(d + 1)) / 2}" y="${H - PAD.b + 16}" class="month" text-anchor="middle">${label}</text>`);
      continue;
    }
    if (day.getUTCDay() === 1) grid.push(`<line x1="${x(d)}" y1="${PAD.t}" x2="${x(d)}" y2="${H - PAD.b}" class="week"/>`);
    if (day.getUTCDate() === 1) grid.push(`<text x="${x(d) + 3}" y="${H - PAD.b + 16}" class="month">${monthName(day.getUTCMonth()).slice(0, 3)}</text>`);
  }
  const yTicks = niceTicks(top).map((v) => `<line x1="${PAD.l}" y1="${y(v)}" x2="${W - PAD.r}" y2="${y(v)}" class="hline"/><text x="${PAD.l - 6}" y="${y(v) + 4}" class="tick" text-anchor="end">${v} h</text>`);

  // Periods set by hand: a band with their pace.
  const bands = periods.map((p) => {
    const a = Math.max(0, daysBetween(s.today, p.from));
    const b = Math.min(span, daysBetween(s.today, p.to) + 1);
    if (b <= 0 || a >= span) return '';
    return `<rect x="${x(a)}" y="${PAD.t}" width="${x(b) - x(a)}" height="${H - PAD.t - PAD.b}" class="band"/>`
      + `<text x="${(x(a) + x(b)) / 2}" y="${PAD.t + 14}" class="band-label" text-anchor="middle">${esc(p.label || 'Period')} · ${p.rate} h/d</text>`;
  });

  // The pace of each free run, on the line, when its label fits in the width
  // it has (a run of 3 days is too narrow on 3 months, wide enough on a week).
  const LABEL_WIDTH = 64;
  const labels = plan.segments.filter((g) => !g.fixed && g.from < span).map((g) => {
    const to = Math.min(g.to, span - 1);
    const width = ((to - g.from + 1) / span) * (W - PAD.l - PAD.r);
    if (width < LABEL_WIDTH) return '';
    const mid = (g.from + to + 1) / 2;
    const at = (done[g.from] + done[to + 1]) / 2;
    return `<text x="${x(mid)}" y="${y(at) - 10}" class="seg-label" text-anchor="middle">${g.rate.toFixed(1)} h/d</text>`;
  });

  // Each step: the marks of the dates that make it (filled diamond: a
  // project's date, hollow: a milestone) in the project's colour, side by
  // side on its corner; a wide hit area (hover: title; click: detail).
  cum = 0;
  const dots = inside.map((p) => {
    cum += p.hours;
    const sel = app.ui.paceDay === p.day;
    const names = p.marks.map((m) => `${app.project(m.project)?.name ?? 'A project'} (${m.kind})`).join(', ');
    const marks = p.marks.map((m, i) => {
      const cx = x(p.at) + (i - (p.marks.length - 1) / 2) * 15;
      const color = app.project(m.project)?.color;
      // A project's date is the bigger mark, a milestone the smaller.
      const r = (m.kind === 'date' ? 6.5 : 4) + (sel ? 1.5 : 0);
      return `<rect x="${cx - r}" y="${y(cum) - r}" width="${2 * r}" height="${2 * r}" transform="rotate(45 ${cx} ${y(cum)})" class="mark ${m.kind}"${color ? ` data-color="${esc(color)}"` : ''}/>`;
    });
    return `<g class="due-point${sel ? ' selected' : ''}" data-day="${p.day}"><title>${dateLabel(p.day, s.today)}: ${hours(p.hours)} due, ${hours(cum)} by then — ${esc(names)}</title>`
      + `<rect x="${x(p.at) - 10}" y="${PAD.t}" width="20" height="${H - PAD.t - PAD.b}" class="hit"/>${marks.join('')}</g>`;
  });

  const box = h('figure', { class: 'pace-chart' });
  box.innerHTML = `<svg viewBox="0 0 ${W} ${H}" role="img" aria-label="Hours due by each date and the pace that keeps them">
    ${yTicks.join('')}${grid.join('')}${bands.join('')}
    <path d="${stairs}V${y(0)}H${x(0)}Z" class="stairs-fill"/>
    <path d="${stairs}" class="stairs"/>
    <path d="${line}" class="plan"/>
    <line x1="${x(0)}" y1="${PAD.t - 4}" x2="${x(0)}" y2="${H - PAD.b}" class="today"/>
    ${labels.join('')}${dots.join('')}
  </svg>`;
  // The page's CSP forbids style attributes in markup: colours set here.
  for (const m of box.querySelectorAll('.mark[data-color]')) m.style.setProperty('--project', m.dataset.color);
  box.addEventListener('click', (e) => {
    const g = e.target.closest('.due-point');
    if (!g) return;
    app.ui.paceDay = app.ui.paceDay === g.dataset.day ? null : g.dataset.day;
    app.setState(app.state);
  });
  return box;
}

function niceTicks(top) {
  const step = [5, 10, 20, 25, 50, 100, 200].find((st) => top / st <= 6) || 500;
  const out = [];
  for (let v = step; v < top; v += step) out.push(v);
  return out;
}

const esc = (t) => String(t).replace(/[&<>"]/g, (c) => ({ '&': '&amp;', '<': '&lt;', '>': '&gt;', '"': '&quot;' }[c]));

/** The date clicked on the chart: what is due then, project by project. */
function detail(s, plan) {
  const d = s.due.find((x) => x.day === app.ui.paceDay);
  if (!d) return h('p', { class: 'muted small pace-tip' }, h('span', { class: 'keys-hint' }, 'Click'), h('span', { class: 'touch-hint' }, 'Tap'), ' a step of the chart to see what is due that day.');
  let by = 0;
  for (const x of s.due) { if (x.day <= d.day) by += x.hours; }
  const kind = (id) => (d.marks || []).find((m) => m.project === id)?.kind;
  const parts = Object.entries(d.projects).sort((a, b) => b[1] - a[1]).map(([id, hh]) => {
    const k = kind(Number(id));
    return `${app.project(Number(id))?.name ?? 'A project'} ${hours(hh)}${k ? ` (${k})` : ' (awaited)'}`;
  });
  return h('p', { class: 'pace-detail' }, h('strong', {}, dateLabel(d.day, s.today)), `: ${hours(d.hours)} due — ${parts.join(', ')} · ${hours(by)} due by then`);
}

/** "Fri 11 Dec", never the year: the list stays on one line. */
const short = (d) => dateLabel(d, d);

function segmentList(s, plan, active, windowDays) {
  const limit = windowDays ? Math.min(windowDays, plan.K + 1) : Infinity;
  const day = (k) => addDays(s.today, k);
  return h('div', { class: 'group pace-list' },
    plan.short.length ? h('div', { class: 'row pace-short' },
      h('span', { class: 'row-title' }, `${dateLabel(plan.short[0].day, s.today)}: ${hours(plan.short[0].hours)} due cannot be done at the pace set`,
        plan.short.length > 1 ? ` (and ${plural(plan.short.length - 1, 'later date')})` : '')) : null,
    plan.segments.filter((g) => g.from < limit).map((g0) => {
      const g = { ...g0, to: Math.min(g0.to, limit - 1) };
      const n = g.to - g.from + 1;
      const period = g.fixed ? active.find((p) => p.from <= day(g.from) && p.to >= day(g.from)) : null;
      return h('div', { class: ['row', g.fixed && 'pace-fixed'] },
        h('span', { class: 'row-title' },
          g.fixed ? h('span', { class: 'pace-tag' }, period?.label || 'Period') : null,
          n === 1 ? short(day(g.from)) : `${short(day(g.from))} → ${short(day(g.to))}`,
          h('span', { class: 'muted' }, ` · ${plural(n, 'day')}`)),
        h('span', { class: 'mono pace-rate' }, pace(g.rate)),
        h('span', { class: 'row-meta mono' }, hours(g.rate * n)));
    }));
}

/** The periods tried: shown or hidden (the eye), removed (the cross). */
function periodList(s, periods) {
  if (!periods.length) return null;
  return h('div', { class: 'pace-periods' },
    h('span', { class: 'pace-form-title' }, 'Periods'),
    h('div', { class: 'group' }, periods.map((p) => {
      const on = shown(p);
      const clash = !on && periods.some((q) => q !== p && shown(q) && overlap(p, q));
      return h('div', { class: ['row', 'pace-period', on ? 'on' : 'off'] },
        h('button', {
          type: 'button', class: 'icon-button', title: on ? 'Hide this period' : clash ? 'Show this period (hides the one it overlaps)' : 'Show this period',
          attrs: { 'aria-pressed': String(on), 'aria-label': on ? 'Hide the period' : 'Show the period' },
          onclick: () => toggle(periods, p),
        }, icon(on ? 'eye' : 'eyeOff')),
        h('span', { class: 'row-title' }, h('span', { class: 'pace-tag' }, p.label || 'Period'),
          `${short(p.from)} → ${short(p.to)}`),
        h('span', { class: 'mono pace-rate' }, pace(p.rate)),
        h('button', {
          type: 'button', class: 'icon-button pace-remove', title: 'Remove the period', attrs: { 'aria-label': 'Remove the period' },
          onclick: () => savePeriods(periods.filter((q) => q !== p)),
        }, icon('close')));
    })));
}

function periodForm(s, periods) {
  const label = h('input', { class: 'input pace-name', placeholder: 'Holidays', maxLength: 40, autocomplete: 'off', attrs: { 'aria-label': 'Name of the period' } });
  const from = dateField({ value: '', optional: false, placeholder: 'From', label: 'From' });
  const to = dateField({ value: '', optional: false, placeholder: 'To', label: 'To' });
  const rate = h('input', { class: 'input pace-hours', type: 'number', min: 0, max: 24, step: 0.5, placeholder: 'h/day', attrs: { 'aria-label': 'Hours a day' } });
  const error = h('span', { class: 'pace-error' });
  const add = () => {
    const f = from.value;
    const t = to.value;
    const r = Number(rate.value);
    if (!f || !t || rate.value === '' || !(r >= 0 && r <= 24)) { error.textContent = 'A first day, a last day and 0–24 h a day.'; return; }
    if (t < f) { error.textContent = 'The last day comes before the first.'; return; }
    if (t < s.today) { error.textContent = 'This period is over.'; return; }
    // A new period is shown; the ones it overlaps are hidden.
    const added = { from: f < s.today ? s.today : f, to: t, rate: r, label: label.value.trim(), shown: true };
    savePeriods([...periods.map((p) => (shown(p) && overlap(p, added) ? { ...p, shown: false } : p)), added]);
  };
  return h('form', { class: 'pace-form', onsubmit: (e) => { e.preventDefault(); add(); } },
    h('span', { class: 'pace-form-title' }, 'Try a pace'),
    label, from.el, h('span', { class: 'muted pace-sep' }, '→'), to.el, rate, h('span', { class: 'muted pace-sep' }, 'h/day'),
    h('button', { type: 'submit', class: 'button' }, 'Add'),
    error);
}

