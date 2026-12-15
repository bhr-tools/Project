// Guide: how Project works, with drawings. The engine, the dates, the
// links, the total, /project and what the app keeps, then how to read the
// marks of the other views. Only text and drawings: nothing here changes
// the plan. Keep it in step with internal/engine and skill/project.
import { h, clear, icon } from '/kit/js/dom.js';
import { app } from './app.js';

let uid = 0;

/** An inline drawing; its colours come from the theme (classes in style.css). */
function figure(viewBox, label, markup, caption) {
  const id = `g${++uid}`;
  const box = h('figure', { class: 'g-fig' });
  box.innerHTML = `<svg class="gs" viewBox="${viewBox}" role="img" aria-label="${label}">
    <defs>
      <pattern id="${id}-hatch" width="8" height="8" patternUnits="userSpaceOnUse" patternTransform="rotate(45)">
        <rect width="8" height="8" class="hatch-bg"/><line x1="0" y1="0" x2="0" y2="8" class="hatch-line"/>
      </pattern>
      <marker id="${id}-arrow" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
        <path d="M0 0L10 5L0 10z" class="arrow-head"/>
      </marker>
      <marker id="${id}-arrow-link" viewBox="0 0 10 10" refX="9" refY="5" markerWidth="7" markerHeight="7" orient="auto-start-reverse">
        <path d="M0 0L10 5L0 10z" class="arrow-head link"/>
      </marker>
    </defs>
    ${markup.replaceAll('#hatch', `#${id}-hatch`).replaceAll('#arrow-link', `#${id}-arrow-link`).replaceAll('#arrow', `#${id}-arrow`)}
  </svg>`;
  if (caption) box.append(h('figcaption', {}, caption));
  return box;
}

const diamond = (x, y, r, cls) => `<rect x="${x - r}" y="${y - r}" width="${2 * r}" height="${2 * r}" transform="rotate(45 ${x} ${y})" class="${cls}"/>`;
const text = (x, y, s, cls = '', anchor = 'start') => `<text x="${x}" y="${y}" class="${cls}" text-anchor="${anchor}">${s}</text>`;
const block = (x, y, w, hh, cls, label = '') => `<rect x="${x}" y="${y}" width="${w}" height="${hh}" rx="6" class="${cls}"/>${label ? text(x + w / 2, y + hh / 2 + 4, label, 'in', 'middle') : ''}`;
/** A bracket under a span, its label in the middle. */
const span = (x1, x2, y, label, cls = '', above = false) => `<path d="M${x1} ${y - 5}V${y}H${x2}V${y - 5}" class="bracket ${cls}"/>${text((x1 + x2) / 2, above ? y - 9 : y + 14, label, `small ${cls}`, 'middle')}`;

function section(id, title, ...body) {
  return h('section', { class: 'g-sec', id: `guide-${id}` }, h('h2', { class: 'g-title' }, title), body);
}
const p = (...c) => h('p', {}, c);
const formula = (...c) => h('p', { class: 'g-formula mono' }, c);
const pair = (textPart, fig) => h('div', { class: 'g-pair' }, h('div', { class: 'g-text' }, textPart), fig);

// ---------------------------------------------------------------------------

export function renderGuide(main) {
  const n = app.state?.target_days ?? 5;
  const toc = [
    ['figure', 'The figure'], ['dates', 'Date or milestone'], ['weekly', 'Weekly'], ['links', 'Links'],
    ['today', 'Today and the total'], ['project', '/project'], ['learn', 'How /project learns'],
  ];
  clear(main, h('article', { class: 'guide' },
    h('header', { class: 'g-head' },
      h('h1', { class: 'g-h1' }, 'How Project works'),
      h('p', { class: 'g-lead' }, 'Project turns each date into hours a day. It never says whether a date will be kept: it says what keeping every date asks, so the work is spread and nothing is left to the last day.'),
      h('nav', { class: 'g-toc', attrs: { 'aria-label': 'Sections' } }, toc.map(([id, label]) => h('a', {
        href: `#guide-${id}`,
        onclick: (e) => { e.preventDefault(); document.getElementById(`guide-${id}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' }); },
      }, label)))),
    figureSection(n),
    datesSection(n),
    weeklySection(),
    linksSection(),
    todaySection(),
    projectSection(),
    learnSection(),
    h('p', { class: 'g-foot muted' }, 'Every key: press ', h('kbd', {}, '?'), '. The engine is in the code, the same every time: only /project uses judgement, and only when you run it.')));
}

// ---------------------------------------------------------------------------

function figureSection(n) {
  const fig = figure('0 0 520 150', 'A project: what is left divided by the days before its target', [
    text(0, 14, 'Left ≈ 20 h', 'strong'),
    [0, 1, 2, 3].map((i) => block(i * 48, 24, 44, 26, 'blk', String(i + 1))).join(''),
    `<rect x="192" y="24" width="188" height="26" rx="6" fill="url(#hatch)" class="rest"/>`,
    text(286, 41, 'not split yet ≈ 12 h', 'in it', 'middle'),
    text(0, 68, '4 steps × 2 h = 8 h', 'small'),
    `<line x1="0" y1="112" x2="500" y2="112" class="axis"/>`,
    `<line x1="2" y1="100" x2="2" y2="124" class="today"/>`,
    `<line x1="380" y1="98" x2="380" y2="126" class="target"/>`,
    diamond(460, 112, 6, 'date'),
    span(2, 380, 100, '10 days before the target', 'acc', true),
    text(420, 104, `${n} d`, 'small dim', 'middle'),
    text(0, 142, 'today', 'small'),
    text(380, 142, 'target', 'small', 'middle'),
    text(460, 142, 'date', 'small', 'middle'),
  ].join(''));
  return section('figure', 'The figure: hours a day',
    pair([
      p('A project has one figure of hours: ', h('strong', {}, 'left ≈ N h'), '. It is everything that is left: the steps planned plus the work ', h('em', {}, 'not split yet'), ' (hatched).'),
      p('Steps have no hours of their own. They share the hours of the steps equally: here 8 h for 4 steps, so 2 h each. Checking a step takes its share off.'),
      p('What the project asks = what is left ÷ the days before its ', h('strong', {}, 'target'), `. The target is ${n} days before the date (Settings → Target). So the work is done with a margin.`),
      formula('20 h ÷ 10 days = ', h('span', { class: 'accent' }, '2.0 h/day')),
    ], fig));
}

function datesSection(n) {
  // 14 px a day: aim of the milestone on day 4, milestone day 9, target day 30, date day 35.
  const x = (d) => 2 + d * 14;
  const fig = figure('0 0 520 176', 'A milestone covers its step and the steps before it; the date covers everything', [
    [0, 1, 2, 3, 4, 5].map((i) => block(i * 40, 20, 36, 24, i < 2 ? 'blk acc' : 'blk', String(i + 1))).join(''),
    diamond(58, 8, 4, 'milestone'),
    span(0, 76, 58, '', 'acc') + text(0, 72, 'steps 1–2 = 2 h', 'small acc'),
    span(0, 236, 88, 'all 6 steps = 6 h'),
    `<line x1="0" y1="132" x2="510" y2="132" class="axis"/>`,
    `<line x1="2" y1="120" x2="2" y2="144" class="today"/>`,
    `<line x1="${x(4)}" y1="122" x2="${x(4)}" y2="142" class="target acc"/>`,
    diamond(x(9), 132, 4.5, 'milestone'),
    `<line x1="${x(30)}" y1="120" x2="${x(30)}" y2="144" class="target"/>`,
    diamond(x(35), 132, 6, 'date'),
    `<path d="M${x(4)} 126H${x(9) - 8}" class="margin"/>`,
    `<path d="M${x(30)} 126H${x(35) - 8}" class="margin"/>`,
    text(0, 162, 'today', 'small'),
    text(x(4), 162, 'aim', 'small acc', 'middle'),
    text(x(9) + 4, 162, 'milestone', 'small'),
    text(x(30), 162, 'target', 'small', 'middle'),
    text(x(35), 162, 'date', 'small', 'end'),
    text(x(6.5), 118, `${n} d`, 'small dim', 'middle'),
    text(x(32.5), 118, `${n} d`, 'small dim', 'middle'),
  ].join(''));
  const rows = [
    ['', 'Date (deadline)', 'Milestone'],
    ['Belongs to', 'the project', 'one step'],
    ['Covers', 'all the work, also what is not split yet', 'its step and every step before it'],
    ['Who sets it', 'you, when you create or edit the project', '/project, only for a real date (a hand-in, a lab session)'],
    ['Aims for', `the target: ${n} days before`, `the same margin: ${n} days before`],
    ['Asks', 'everything left ÷ days to the target', 'its steps ÷ days to its aim'],
  ];
  return section('dates', 'Date or milestone',
    pair([
      p('A ', h('strong', {}, 'date'), ' is the end of the whole project. A ', h('strong', {}, 'milestone'), ' (◆ on a step) is a real date inside it: that step and the steps before it must be done by then.'),
      p('The project asks the larger of the two figures. Here the milestone wins: the date alone would ask 0.2 h/day, but steps 1–2 are due much sooner.'),
      formula('date: 6 h ÷ 30 days = 0.2 h/day'),
      formula('milestone: 2 h ÷ 4 days = ', h('span', { class: 'accent' }, '0.5 h/day ← asked')),
    ], fig),
    h('div', { class: 'g-table', attrs: { role: 'table' } }, rows.map((r, i) => h('div', { class: ['g-tr', i === 0 && 'g-th'], attrs: { role: 'row' } },
      r.map((c) => h('span', { attrs: { role: i === 0 ? 'columnheader' : 'cell' } }, c))))),
    h('div', { class: 'g-notes' },
      h('div', { class: 'g-note' }, h('strong', { class: 'over' }, 'Target passed'), ' — the project aims for the date itself. Its name and its days left turn red, and it goes first in Today.'),
      h('div', { class: 'g-note' }, h('strong', {}, 'A date in the past'), ' — a date or an open milestone is passed: the app shows only these dates until you move or remove each one. A past date means nothing for the plan.')));
}

function weeklySection() {
  const days = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];
  const fig = figure('0 0 520 96', 'A weekly project: what is left of the week divided by the days before Sunday', [
    days.map((d, i) => {
      const x = i * 74;
      const cls = i === 0 ? 'blk acc' : i < 3 ? 'blk past' : i === 3 ? 'blk now' : 'blk soon';
      const sub = i === 0 ? '✓ 1 h' : i < 3 ? '—' : '0.5 h';
      return block(x, 14, 68, 46, cls) + text(x + 34, 32, d, 'in strong', 'middle') + text(x + 34, 50, sub, 'in small', 'middle');
    }).join(''),
    span(222, 516, 74, '2 h left ÷ 4 days (today included)', 'acc'),
  ].join(''), 'Next Monday the week starts again at 3 h: what was not done is lost, not carried over.');
  return section('weekly', 'Weekly projects and single tasks',
    pair([
      p('A project without a date can have ', h('strong', {}, 'hours a week'), ' (a language, a side project). It asks what is left of those hours this week ÷ the days before Sunday.'),
      p('The hours done this week are the steps checked since Monday × the hours of a step. Here: 3 h a week, 1 h done on Monday, today is Thursday.'),
      formula('(3 h − 1 h) ÷ 4 days = ', h('span', { class: 'accent' }, '0.5 h/day')),
      p('A ', h('strong', {}, 'single task'), ' (', h('kbd', {}, 't'), ') is a project of one step, with or without a date. It leaves the day after you check it. /project never splits it.'),
      p('A project with neither a date nor hours a week asks nothing, except for its milestones.'),
      p('A ', h('strong', {}, 'habit'), ' (Settings → Every week) may take 30 min or 1 h. Its hours of the week, spread over the 7 days, are added to the total. Longer than 1 h: a weekly project.'),
    ], fig));
}

function linksSection() {
  const fig = figure('0 0 520 196', 'A step of Report waits for a step of Lab: Lab is pulled up', [
    text(0, 14, 'Report · date in 20 days', 'strong'),
    ['A1', 'A2', 'A3', 'A4'].map((s, i) => block(i * 104, 24, 96, 28, i === 2 ? 'chip waits' : 'chip', s)).join(''),
    diamond(470, 38, 6, 'date'),
    text(486, 42, 'date', 'small'),
    text(0, 118, 'Lab · no date', 'strong'),
    ['B1', 'B2', 'B3'].map((s, i) => block(i * 104, 128, 96, 28, i < 2 ? (i === 1 ? 'chip awaited acc' : 'chip acc') : 'chip', s)).join(''),
    `<path d="M152 126 C 152 90, 260 96, 260 56" class="link-path" marker-end="url(#arrow-link)"/>`,
    text(270, 90, 'waits for', 'small link'),
    `<line x1="200" y1="122" x2="200" y2="166" class="inner"/>`,
    text(200, 180, 'inner date: when A3 must start for Report to keep its pace', 'small link', 'middle'),
  ].join(''));
  return section('links', 'Links between projects',
    pair([
      p('A step can ', h('strong', {}, 'wait for'), ' a step of another project (', h('kbd', {}, 'w'), '). Inside a project, the order already chains the steps: no link there.'),
      p('The link passes the urgency upstream. The awaited step gets an ', h('strong', {}, 'inner date'), ': the waiting project\'s date minus the time its own steps from there take at its pace. Lab then asks B1 + B2 ÷ the days before that inner date.'),
      p('Inner dates are never shown, only their effect: Lab\'s card says ', h('span', { class: 'pulled inline' }, icon('link'), 'Pulled up by Report: A3'), '.'),
      p('Report also counts B1 + B2 in its own hours: its date needs them. Until B2 is done, A3 is blocked: its box is dashed and cannot be checked.'),
    ], fig));
}

function todaySection() {
  // Days 0–28 → x 40–488; hours 0–16 → y 170–26.
  const X = (d) => 40 + d * 16;
  const Y = (hh) => 170 - hh * 9;
  const pts = [[4, 2], [10, 9], [24, 14]];
  const stairs = `M${X(0)} ${Y(0)}H${X(4)}V${Y(2)}H${X(10)}V${Y(9)}H${X(24)}V${Y(14)}H${X(28)}`;
  const fig = figure('0 0 520 206', 'The total: for each date, the work due by it divided by the days before it; the steepest wins', [
    `<line x1="${X(0)}" y1="${Y(0)}" x2="${X(28)}" y2="${Y(0)}" class="axis"/>`,
    `<line x1="${X(0)}" y1="${Y(0)}" x2="${X(0)}" y2="${Y(16)}" class="axis"/>`,
    text(X(28), Y(0) + 18, 'days →', 'small dim', 'end'),
    text(X(0) - 6, Y(16) + 4, 'h due', 'small dim', 'end'),
    `<path d="${stairs}" class="stairs"/>`,
    pts.map(([d, hh], i) => `<line x1="${X(0)}" y1="${Y(0)}" x2="${X(d)}" y2="${Y(hh)}" class="${i === 1 ? 'slope best' : 'slope'}"/>`).join(''),
    pts.map(([d, hh]) => `<circle cx="${X(d)}" cy="${Y(hh)}" r="4" class="${d === 10 ? 'dot best' : 'dot'}"/>`).join(''),
    text(X(4) + 8, Y(2) + 16, '2 h by day 4 → 0.5', 'small'),
    text(X(10) - 10, Y(9) - 10, '9 h by day 10 → 0.9 h/day', 'small acc strong', 'end'),
    text(X(24) - 6, Y(14) - 10, '14 h by day 24 → 0.6', 'small', 'end'),
  ].join(''));
  return section('today', 'Today and the total',
    pair([
      p('The ', h('strong', {}, 'three cards'), ' are the projects whose next step waits for nothing, in this order: target passed first, then what a skipped day would make them ask. Two projects that both ask 1 h/day differ: 60 h in 60 days asks 1.02 h/day after a day off, 3 h in 3 days asks 1.5. The second goes first, and its card says ', h('span', { class: 'skip' }, 'Skip today: +0.5 h/day'), ' (shown from +0.1 h/day, 6 min; the same for "a day off" next to the total).'),
      p('The ', h('strong', {}, 'total'), ' ("To keep every date") is not the sum of the bars. Each piece of work is counted once, at the first date that needs it. For each date, the work due by it ÷ the days before it: the steepest line wins. Weekly projects are added on top.'),
      formula('To keep every date: ≈ ', h('span', { class: 'accent' }, '0.9 h/day'), ' · 6.3 h/week'),
      p('After the steepest date, the line starts again from it: the pace can only go down. Deadlines draws this staircase with your plan, and lets you try a pace for a period (holidays at 2 h/day): the other days are worked out again around it. Keep several periods and show one or another to compare; two that overlap are never shown together.'),
    ], fig));
}

function projectSection() {
  const fig = figure('0 0 520 172', '/project reads the plan, Focus and the files, proposes the changes in the chat, then applies them once you agree', [
    block(120, 0, 120, 32, 'box soft', 'Focus: hours') + block(280, 0, 120, 32, 'box soft', 'Course files, repo'),
    `<path d="M180 32 L220 70" class="flow" marker-end="url(#arrow)"/><path d="M340 32 L300 70" class="flow" marker-end="url(#arrow)"/>`,
    block(0, 72, 110, 40, 'box', 'Project') + block(180, 72, 160, 40, 'box run', '/project in Claude Code') + block(410, 72, 110, 40, 'box acc', 'You agree'),
    `<path d="M110 92 H176" class="flow" marker-end="url(#arrow)"/>`,
    text(143, 86, 'context', 'small', 'middle'),
    `<path d="M340 92 H406" class="flow" marker-end="url(#arrow)"/>`,
    text(373, 86, 'proposal', 'small', 'middle'),
    `<path d="M465 112 C 465 160, 55 160, 55 116" class="flow" marker-end="url(#arrow)"/>`,
    text(260, 166, 'it applies them at once (undoable)', 'small', 'middle'),
  ].join(''));
  return section('project', '/project: the only planner',
    pair([
      p('The app has no AI. ', h('code', {}, '/project'), ' in Claude Code reads the plan, works with everything the computer knows, and gives you a ', h('strong', {}, 'proposal'), ' in the chat: the idea of the changes, in more detail only when the change is small. Once you agree, it applies it at once; ask it to undo if needed.'),
      h('div', { class: 'g-cmd' }, h('code', {}, '/project'), h('span', {}, 'Brings everything up to date: closes the deleted projects, measures Focus, checks what was really done, asks about the steps you deleted, splits the projects with no step left.')),
      h('div', { class: 'g-cmd' }, h('code', {}, '/project …'), h('span', {}, 'Followed by what you want, in plain French: "replanifie IDM", "TDL et le projet PF sont liés", "je pars du 20 au 27". One proposal, for one project or several.')),
    ], fig));
}

function learnSection() {
  const fig = figure('0 0 520 56', 'You check and delete steps; /project compares and asks; its notebook gives the next hours and steps', [
    block(0, 8, 118, 40, 'box', 'You check, delete'),
    `<path d="M120 28 H140" class="flow" marker-end="url(#arrow)"/>`,
    block(144, 8, 118, 40, 'box run', '/project compares'),
    `<path d="M264 28 H284" class="flow" marker-end="url(#arrow)"/>`,
    block(288, 8, 100, 40, 'box acc', 'Notebook'),
    `<path d="M390 28 H410" class="flow" marker-end="url(#arrow)"/>`,
    block(414, 8, 106, 40, 'box', 'Hours, steps'),
  ].join(''));
  return section('learn', 'How /project learns',
    pair([
      p('The app keeps, without showing them, what ', h('code', {}, '/project'), ' learns from: the steps you checked, the steps you deleted, the Focus hours, and Claude\'s notebook.'),
      p('At each pass, Claude checks what was really done (files, repo, Focus) against your checks: the less it can see elsewhere, the more your checks count. It asks why when a deleted step looked important. Then it rewrites its notebook: how long each kind of work takes you, and which steps matter.'),
      p('The hours are a trend, to rank and spread the work, never a promise. You do not edit them: if one feels wrong, tell ', h('code', {}, '/project'), '.'),
    ], fig));
}
