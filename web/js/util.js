// Formatting shared by the views.
import { h, icon } from '/kit/js/dom.js';
import { toast } from '/kit/js/overlay.js';

/** The project's colour, as a dot before its name. */
export function colorDot(p) {
  const dot = h('span', { class: 'color-dot', attrs: { 'aria-hidden': 'true' } });
  if (p.color) dot.style.setProperty('--project', p.color);
  return dot;
}

const WEEKDAYS = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];
const MONTHS = ['Jan', 'Feb', 'Mar', 'Apr', 'May', 'Jun', 'Jul', 'Aug', 'Sep', 'Oct', 'Nov', 'Dec'];
const DAY_LETTERS = ['Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat', 'Sun'];

export const weekdayNames = DAY_LETTERS;

export function parseDay(s) {
  const [y, m, d] = s.split('-').map(Number);
  return new Date(Date.UTC(y, m - 1, d));
}

/** Days from a to b (YYYY-MM-DD). */
export function daysBetween(a, b) {
  return Math.round((parseDay(b) - parseDay(a)) / 86400000);
}

/** "Mon 28 Dec" (with the year when it is not this year's). */
export function dateLabel(s, today) {
  if (!s) return '';
  const d = parseDay(s);
  let out = `${WEEKDAYS[d.getUTCDay()]} ${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
  if (today && today.slice(0, 4) !== s.slice(0, 4)) out += ` ${d.getUTCFullYear()}`;
  return out;
}

/** Days to a date, said plainly: "24 days left", "1 day left", "due today", "3 days late". */
export function daysLeft(s, today) {
  const d = daysBetween(today, s);
  if (d === 0) return 'due today';
  return d > 0 ? `${plural(d, 'day')} left` : `${plural(-d, 'day')} late`;
}

/** Short form for narrow places: "24 d", "today", "−3 d". */
export function daysShort(s, today) {
  const d = daysBetween(today, s);
  return d === 0 ? 'today' : d > 0 ? `${d} d` : `−${-d} d`;
}

/**
 * What a dated project aims for. Before its target (some days before its
 * date, a setting), the target leads and the date is said quietly; once the
 * target is passed (over), the date itself, in red.
 * main: "5 days to target" / "3 days left"; short: "5 d"; quiet: "date 15 Dec (10 d)".
 */
export function aim(p, today) {
  if (!p.date) return null;
  if (p.over || !p.target || p.target === p.date) {
    return { over: !!p.over, day: p.date, main: daysLeft(p.date, today), short: daysShort(p.date, today), quiet: shortDate(p.date) };
  }
  const d = daysBetween(today, p.target);
  return {
    over: false, day: p.target,
    main: d === 0 ? 'target today' : `${plural(d, 'day')} to target`,
    short: daysShort(p.target, today),
    quiet: `date ${shortDate(p.date)} (${daysShort(p.date, today)})`,
  };
}

/** The aim as nodes: the main part (red when over), then the quiet one. */
export function aimNodes(p, today) {
  const a = aim(p, today);
  return [h('span', { class: ['aim', a.over && 'over'] }, a.main), ' · ', h('span', { class: 'quiet' }, a.quiet)];
}

/** "28 Dec". */
export function shortDate(s) {
  if (!s) return '';
  const d = parseDay(s);
  return `${d.getUTCDate()} ${MONTHS[d.getUTCMonth()]}`;
}

export function monthName(i) {
  return ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'][i];
}

/** 40 → "40 h", 34.9 → "35 h", 1.25 → "1.3 h". */
export function hours(x) {
  const v = x >= 10 ? Math.round(x) : Math.round(x * 10) / 10;
  return `${Number.isInteger(v) ? v : v.toFixed(1)} h`;
}

/** h/day, one decimal. */
export function pace(x) {
  return `${(Math.round(x * 10) / 10).toFixed(1)} h/day`;
}

export function plural(n, one, many = `${one}s`) {
  return `${n} ${n === 1 ? one : many}`;
}

/** What a project is, in a few words: its target and date, or its rhythm, and what is left. */
export function projectMeta(p, today) {
  const parts = [];
  if (p.date) parts.push(aimNodes(p, today));
  else if (p.weekly) parts.push(`Weekly · ${hours(p.weekly)} by Sunday`);
  else parts.push('No date');
  if (!p.weekly && p.left != null) parts.push(`≈ ${hours(p.left)} left`);
  if (p.open != null) parts.push(p.open ? `${plural(p.open, 'step')} planned` : 'no step left');
  return parts.flatMap((x, i) => (i ? [' · ', x] : [x]));
}

/** Copies text, with a fallback for pages served over plain http. */
export async function copyText(text) {
  try {
    await navigator.clipboard.writeText(text);
    return true;
  } catch {
    const area = document.createElement('textarea');
    area.value = text;
    area.style.position = 'fixed';
    area.style.opacity = '0';
    document.body.append(area);
    area.select();
    const ok = document.execCommand('copy');
    area.remove();
    return ok;
  }
}

/** Copies a Claude Code command and says so. */
export async function copyCommand(cmd) {
  const ok = await copyText(cmd);
  toast(ok ? `Copied: ${cmd}` : `Could not copy: ${cmd}`, ok ? {} : { type: 'error' });
  return ok;
}

/** A pill that shows a Claude Code command and copies it on a click. */
export function commandButton(cmd, title = 'Copy the command') {
  const button = h('button', {
    type: 'button', class: 'command', title: `${cmd} · ${title}`,
    onclick: async () => {
      if (await copyCommand(cmd)) {
        button.classList.add('copied');
        setTimeout(() => button.classList.remove('copied'), 1500);
      }
    },
  }, h('code', {}, cmd), icon('copy'), h('span', { class: 'copied-label' }, 'Copied'));
  return button;
}
