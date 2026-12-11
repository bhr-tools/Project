// Links: the projects tied to one another, one group at a time. Each project
// is a lane of its steps in order, folded down to its next step and the
// steps that wait or are waited for; a line goes from the awaited step to
// the one that waits. Projects without a link are only listed.
import { h, clear } from '/kit/js/dom.js';
import { app } from './app.js';
import { hours, shortDate, plural, colorDot } from './util.js';

const SVG = 'http://www.w3.org/2000/svg';

function svg(tag, attrs, ...children) {
  const el = document.createElementNS(SVG, tag);
  for (const [k, v] of Object.entries(attrs)) el.setAttribute(k, v);
  el.append(...children);
  return el;
}

/** The open links between steps of different projects, and the groups of projects they tie. */
function linkGroups(s) {
  const projectOf = new Map();
  for (const p of s.projects) for (const st of p.steps) if (!st.done) projectOf.set(st.id, p);
  const links = [];
  for (const p of s.projects) {
    for (const st of p.steps) {
      if (st.done) continue;
      for (const w of st.waits_for) {
        const q = projectOf.get(w);
        if (q && q.id !== p.id) links.push({ from: w, to: st.id, fromProject: q.id, toProject: p.id });
      }
    }
  }
  const parent = new Map();
  const find = (x) => { while (parent.get(x) !== x) x = parent.get(x); return x; };
  for (const l of links) {
    for (const id of [l.fromProject, l.toProject]) if (!parent.has(id)) parent.set(id, id);
    parent.set(find(l.fromProject), find(l.toProject));
  }
  const groups = new Map();
  for (const id of parent.keys()) {
    const root = find(id);
    if (!groups.has(root)) groups.set(root, { projects: [], links: [] });
    groups.get(root).projects.push(id);
  }
  for (const l of links) groups.get(find(l.toProject)).links.push(l);
  const order = (id) => s.projects.findIndex((p) => p.id === id); // most asked first
  const list = [...groups.values()].map((g) => {
    g.projects = laneOrder(g, order);
    g.key = [...g.projects].sort((a, b) => a - b).join('-');
    return g;
  });
  list.sort((a, b) => order(a.projects[0]) - order(b.projects[0]));
  const linked = new Set(parent.keys());
  return { groups: list, unlinked: s.projects.filter((p) => !linked.has(p.id)) };
}

/**
 * Orders the lanes of a group so that linked projects sit side by side: the
 * order with the shortest links (every order up to 7 projects; beyond, the
 * most asked first).
 */
function laneOrder(g, order) {
  const base = [...g.projects].sort((a, b) => order(a) - order(b));
  if (base.length > 7) return base;
  const cost = (perm) => g.links.reduce((sum, l) => sum + Math.abs(perm.indexOf(l.fromProject) - perm.indexOf(l.toProject)), 0);
  let best = base;
  let bestCost = cost(base);
  const permute = (prefix, rest) => {
    if (!rest.length) {
      const c = cost(prefix);
      if (c < bestCost) { best = prefix; bestCost = c; }
      return;
    }
    rest.forEach((x, i) => permute([...prefix, x], [...rest.slice(0, i), ...rest.slice(i + 1)]));
  };
  permute([], base);
  return best;
}

export function renderLinks(main) {
  const s = app.state;
  const { groups, unlinked } = linkGroups(s);
  let group = groups.find((g) => g.key === app.ui.linkGroup) || groups[0];
  if (group) app.ui.linkGroup = group.key;
  const name = (id) => app.project(id)?.name || '';

  const aside = h('aside', { class: 'link-groups' },
    h('p', { class: 'muted small' }, 'Only projects tied to another one show here, one group at a time.'),
    h('div', { class: 'list-label' }, 'Linked groups'),
    groups.length ? groups.map((g) => h('button', {
      type: 'button', class: ['list-item', 'group-item', g === group && 'active'],
      onclick: () => { app.ui.linkGroup = g.key; app.setState(app.state); },
    }, h('span', { class: 'list-name' }, g.projects.map(name).join(' · ')),
    h('span', { class: 'list-meta' }, `${plural(g.projects.length, 'project')} · ${plural(g.links.length, 'link')}`)))
      : h('p', { class: 'muted small' }, 'No link yet. A step waits for a step of another project with “Waits for…” on the step.'),
    unlinked.length ? [
      h('div', { class: 'list-label' }, `Without links · ${unlinked.length}`),
      h('p', { class: 'muted small unlinked' }, unlinked.map((p) => p.name).join(', ')),
    ] : null);

  const pane = h('div', { class: 'link-pane' });
  clear(main, h('div', { class: 'links' }, aside, pane));
  if (!group) return;

  const inGroup = new Set();
  for (const l of group.links) { inGroup.add(l.from); inGroup.add(l.to); }
  const lanes = group.projects.map((pid) => {
    const p = app.project(pid);
    const open = p.steps.filter((st) => !st.done);
    const chips = [];
    let folded = 0;
    open.forEach((st, i) => {
      const linkedHere = inGroup.has(st.id);
      if (i === 0 || linkedHere) {
        if (folded) chips.push(h('span', { class: 'fold', title: `${plural(folded, 'step')} between` }, `+${folded}`));
        folded = 0;
        const waits = group.links.some((l) => l.to === st.id);
        const awaited = group.links.some((l) => l.from === st.id);
        chips.push(h('a', {
          class: ['chip', i === 0 && 'next', waits && 'waits', awaited && 'awaited'], href: `#projects/${p.id}`,
          dataset: { step: String(st.id) }, title: st.title,
          onclick: (e) => { e.preventDefault(); app.go('projects', { project: p.id, step: st.id }); },
        }, st.title, st.milestone ? h('span', { class: 'chip-sub' }, `◆ ${shortDate(st.milestone)}`) : null));
      } else {
        folded++;
      }
    });
    if (folded) chips.push(h('span', { class: 'fold', title: `${plural(folded, 'step')} after` }, `+${folded}`));
    if (p.unsplit > 0) chips.push(h('span', { class: 'chip-rest' }, `then ≈ ${hours(p.unsplit)} not split yet`));
    return h('div', { class: 'lane' },
      h('a', { class: 'lane-name', href: `#projects/${p.id}`, onclick: (e) => { e.preventDefault(); app.go('projects', { project: p.id }); } },
        colorDot(p), p.name, h('span', { class: 'lane-sub' }, p.date ? `${shortDate(p.date)} · ` : p.weekly ? 'weekly · ' : '', `${(p.demand || 0).toFixed(1)} h/d`)),
      h('div', { class: 'lane-steps' }, chips));
  });

  const lines = svg('svg', { class: 'link-lines', 'aria-hidden': 'true' },
    svg('defs', {}, svg('marker', { id: 'arrow', viewBox: '0 0 10 10', refX: '9', refY: '5', markerWidth: '7', markerHeight: '7', orient: 'auto-start-reverse' },
      svg('path', { d: 'M0 0 L10 5 L0 10 z', class: 'arrow-head' }))));
  const canvas = h('div', { class: 'link-canvas' }, lanes, lines);
  // Each link runs down its own track in the gap next to the column that
  // waits: the gaps widen with the number of links they carry.
  const column = new Map(group.projects.map((id, i) => [id, i]));
  const gapOf = (l) => (column.get(l.toProject) > column.get(l.fromProject) ? column.get(l.toProject) - 1 : column.get(l.toProject));
  const perGap = new Map();
  for (const l of group.links) perGap.set(gapOf(l), (perGap.get(gapOf(l)) || 0) + 1);
  // …within the width there is: columns keep at least 150 px.
  const room = lanes.length > 1 ? ((pane.clientWidth || 900) - 8 - lanes.length * 150) / (lanes.length - 1) : 160;
  const gapWidth = Math.max(36, Math.min(160, 28 + 10 * Math.max(0, ...perGap.values()), room));
  canvas.style.gridTemplateColumns = `repeat(${lanes.length}, minmax(150px, 230px))`;
  canvas.style.columnGap = `${gapWidth}px`;
  pane.append(
    h('div', { class: 'link-head' }, h('strong', {}, group.projects.map(name).join(' · ')),
      h('span', { class: 'muted small' }, 'One project per column, its steps from top to bottom: the next one and the linked ones, the others folded (+N). A line goes from the awaited step to the one that waits.')),
    canvas,
    h('div', { class: 'tl-legend' },
      h('span', { class: 'legend-item' }, h('span', { class: 'chip-mini next' }), 'next'),
      h('span', { class: 'legend-item' }, h('span', { class: 'chip-mini waits' }), 'waits for another project'),
      h('span', { class: 'legend-item' }, h('span', { class: 'chip-mini awaited' }), 'awaited by another project')));

  const draw = () => {
    if (!canvas.isConnected) return;
    const box = canvas.getBoundingClientRect();
    lines.setAttribute('width', box.width);
    lines.setAttribute('height', box.height);
    for (const old of lines.querySelectorAll('path.link')) old.remove();
    const rect = (id) => canvas.querySelector(`[data-step="${id}"]`)?.getBoundingClientRect();
    const items = group.links.map((l) => {
      const a = rect(l.from);
      const b = rect(l.to);
      if (!a || !b) return null;
      const right = column.get(l.toProject) > column.get(l.fromProject);
      return { l, a, b, right, gap: gapOf(l) };
    }).filter(Boolean);

    // Where a line leaves or reaches a step: spread along its side, in the
    // order of the other ends, so lines on one step never share a point.
    const ends = new Map(); // "step:side" → [{ item, other y }]
    const addEnd = (key, item, otherY) => { if (!ends.has(key)) ends.set(key, []); ends.get(key).push({ item, otherY }); };
    for (const it of items) {
      addEnd(`${it.l.from}:${it.right ? 'r' : 'l'}`, it, it.b.top + it.b.height / 2);
      addEnd(`${it.l.to}:${it.right ? 'l' : 'r'}`, it, it.a.top + it.a.height / 2);
    }
    const endY = new Map(); // item → { y1, y2 }
    for (const [key, list] of ends) {
      const [id] = key.split(':');
      const r = rect(Number(id));
      list.sort((x, y) => x.otherY - y.otherY);
      list.forEach(({ item }, k) => {
        const y = r.top + (r.height * (k + 1)) / (list.length + 1) - box.top;
        const e = endY.get(item) || {};
        if (Number(id) === item.l.from) e.y1 = y; else e.y2 = y;
        endY.set(item, e);
      });
    }

    // A link between columns that are not side by side goes round the
    // columns in between: down to a corridor under their steps, across,
    // and up. Each vertical run gets its own track in its gap.
    const lanesEls = [...canvas.querySelectorAll('.lane')];
    const bottomOf = (col) => lanesEls[col].getBoundingClientRect().bottom - box.top;
    const corridors = new Map(); // "from-to columns" → count, to stack them
    const runs = []; // { it, gap, y } vertical runs to place
    for (const it of items) {
      const ca = column.get(it.l.fromProject);
      const cb = column.get(it.l.toProject);
      const { y1, y2 } = endY.get(it);
      if (Math.abs(ca - cb) === 1) {
        runs.push({ it, gap: it.gap, key: y1 + y2, role: 'only' });
        continue;
      }
      const lo = Math.min(ca, cb);
      const hi = Math.max(ca, cb);
      let floor = 0;
      for (let c = lo + 1; c < hi; c++) floor = Math.max(floor, bottomOf(c));
      const n = corridors.get(`${lo}-${hi}`) || 0;
      corridors.set(`${lo}-${hi}`, n + 1);
      it.corridor = floor + 16 + n * 8;
      runs.push({ it, gap: it.right ? ca : ca - 1, key: y1 + it.corridor, role: 'out' });
      runs.push({ it, gap: it.gap, key: it.corridor + y2, role: 'in' });
    }
    const byGap = new Map();
    for (const r of runs) { if (!byGap.has(r.gap)) byGap.set(r.gap, []); byGap.get(r.gap).push(r); }
    const gapLeft = (g) => lanesEls[g].getBoundingClientRect().right - box.left; // the gap after column g
    for (const [g, list] of byGap) {
      list.sort((x, y) => x.key - y.key);
      const span = gapWidth - 28;
      list.forEach((r, k) => {
        r.x = gapLeft(g) + 14 + (list.length > 1 ? (span * k) / (list.length - 1) : span / 2);
      });
    }
    let maxY = 0;
    for (const it of items) {
      const { y1, y2 } = endY.get(it);
      const x1 = (it.right ? it.a.right : it.a.left) - box.left;
      const x2 = (it.right ? it.b.left : it.b.right) - box.left;
      const mine = runs.filter((r) => r.it === it);
      let d;
      if (mine.length === 1) {
        const xm = mine[0].x;
        d = Math.abs(y1 - y2) < 1 ? `M${x1} ${y1} H${x2}` : `M${x1} ${y1} H${xm} V${y2} H${x2}`;
      } else {
        const out = mine.find((r) => r.role === 'out').x;
        const inn = mine.find((r) => r.role === 'in').x;
        d = `M${x1} ${y1} H${out} V${it.corridor} H${inn} V${y2} H${x2}`;
        maxY = Math.max(maxY, it.corridor);
      }
      lines.append(svg('path', { d, class: 'link', 'marker-end': 'url(#arrow)' }));
    }
    // Corridors below the columns need room.
    canvas.style.paddingBottom = maxY > box.height - 12 ? `${maxY - box.height + 24}px` : '';
  };
  requestAnimationFrame(draw);
  if (!window.__linksResize) {
    window.__linksResize = true;
    window.addEventListener('resize', () => { if (app.view === 'links') app.setState(app.state); });
  }
}
