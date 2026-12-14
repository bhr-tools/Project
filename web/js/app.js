// Project: the page of the morning (Today), the projects and their steps,
// the deadlines on a timeline, the links between projects and a guide. The server
// works everything out; this file holds the state, the routing, the keys
// and the undo, and each view draws itself.
import { h, clear, icon, registerIcons, isMobile } from '/kit/js/dom.js';
import { toast, openMenu, topModal } from '/kit/js/overlay.js';
import { initKeys } from '/kit/js/keys.js';
import { displayKey } from '/kit/js/keymap.js';
import { createUndo } from '/kit/js/undo.js';
import { tabBar } from '/kit/js/tabbar.js';
import { createLock } from '/kit/js/lock.js';
import { registerApp, onResume } from '/kit/js/connection.js';
import { edgeSwipe } from '/kit/js/swipe.js';
import { api, setUnauthorized } from './api.js';
import { renderToday, todayKeys } from './today.js';
import { renderProjects, projectKeys, foldSteps } from './projects.js';
import { renderDeadlines, deadlineKeys } from './deadlines.js';
import { renderLinks } from './links.js';
import { renderGuide } from './guide.js';
import { renderLate, blocked } from './late.js';
import { openProposal, openSettings, openProjectDialog } from './dialogs.js';

// Feather-style stroke icons, 16 px like the kit's.
const icons16 = (map) => Object.fromEntries(Object.entries(map).map(([k, v]) => [k, v.replace('<svg ', '<svg width="16" height="16" ')]));
registerIcons(icons16({
  today: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="9"/><path d="M9 12l2 2 4-4"/></svg>',
  list: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 6h16M4 12h16M4 18h10"/></svg>',
  flag: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 21V4M5 4h11l-2 4 2 4H5"/></svg>',
  link: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="6" cy="6" r="2.5"/><circle cx="18" cy="18" r="2.5"/><path d="M8.5 6H14a4 4 0 0 1 4 4v5.5"/></svg>',
  settings: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><circle cx="12" cy="12" r="3"/><path d="M19.4 15a1.65 1.65 0 0 0 .33 1.82l.06.06a2 2 0 1 1-2.83 2.83l-.06-.06a1.65 1.65 0 0 0-1.82-.33 1.65 1.65 0 0 0-1 1.51V21a2 2 0 1 1-4 0v-.09A1.65 1.65 0 0 0 9 19.4a1.65 1.65 0 0 0-1.82.33l-.06.06a2 2 0 1 1-2.83-2.83l.06-.06A1.65 1.65 0 0 0 4.68 15a1.65 1.65 0 0 0-1.51-1H3a2 2 0 1 1 0-4h.09A1.65 1.65 0 0 0 4.6 9a1.65 1.65 0 0 0-.33-1.82l-.06-.06a2 2 0 1 1 2.83-2.83l.06.06A1.65 1.65 0 0 0 9 4.68a1.65 1.65 0 0 0 1-1.51V3a2 2 0 1 1 4 0v.09a1.65 1.65 0 0 0 1 1.51 1.65 1.65 0 0 0 1.82-.33l.06-.06a2 2 0 1 1 2.83 2.83l-.06.06A1.65 1.65 0 0 0 19.4 9a1.65 1.65 0 0 0 1.51 1H21a2 2 0 1 1 0 4h-.09a1.65 1.65 0 0 0-1.51 1z"/></svg>',
  plus: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M12 5v14M5 12h14"/></svg>',
  copy: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><rect x="9" y="9" width="12" height="12" rx="2"/><path d="M5 15V5a2 2 0 0 1 2-2h10"/></svg>',
  terminal: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 17l6-6-6-6M12 19h8"/></svg>',
  arrowLeft: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M19 12H5M12 19l-7-7 7-7"/></svg>',
  arrowRight: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M5 12h14M12 5l7 7-7 7"/></svg>',
  note: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M14 2H6a2 2 0 0 0-2 2v16a2 2 0 0 0 2 2h12a2 2 0 0 0 2-2V8z"/><path d="M14 2v6h6M8 13h8M8 17h5"/></svg>',
  eye: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M1 12s4-8 11-8 11 8 11 8-4 8-11 8-11-8-11-8z"/><circle cx="12" cy="12" r="3"/></svg>',
  eyeOff: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M17.94 17.94A10.07 10.07 0 0 1 12 20c-7 0-11-8-11-8a18.45 18.45 0 0 1 5.06-5.94M9.9 4.24A9.12 9.12 0 0 1 12 4c7 0 11 8 11 8a18.5 18.5 0 0 1-2.16 3.19m-6.72-1.07a3 3 0 1 1-4.24-4.24"/><path d="M1 1l22 22"/></svg>',
  book: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M4 19.5A2.5 2.5 0 0 1 6.5 17H20V3H6.5A2.5 2.5 0 0 0 4 5.5z"/><path d="M4 19.5A2.5 2.5 0 0 0 6.5 22H20v-5"/></svg>',
  inbox: '<svg viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="2" stroke-linecap="round" stroke-linejoin="round"><path d="M22 12h-6l-2 3h-4l-2-3H2"/><path d="M5.45 5.11L2 12v6a2 2 0 0 0 2 2h16a2 2 0 0 0 2-2v-6l-3.45-6.89A2 2 0 0 0 16.76 4H7.24a2 2 0 0 0-1.79 1.11z"/></svg>',
}));

const VIEWS = [
  { id: 'today', label: 'Today', icon: 'today' },
  { id: 'projects', label: 'Projects', icon: 'list' },
  { id: 'deadlines', label: 'Deadlines', icon: 'flag' },
  { id: 'links', label: 'Links', icon: 'link' },
  { id: 'guide', label: 'Guide', icon: 'book' },
];
// A phone keeps the views of each morning (Ben, 12-14): Deadlines, Links and
// the Guide are made for a big screen.
const PHONE_VIEWS = ['today', 'projects'];

const $ = (id) => document.getElementById(id);

export const app = {
  state: null,
  view: 'today',
  projectId: null, // the project open in Projects
  focusStep: null, // a step to show (followed from a link)
  undo: createUndo({ toast }),
  ui: {}, // per-view memory (open cards, zoom…)
  get offline() { return api.offline; },

  project(id) {
    return this.state?.projects.find((p) => p.id === id) || this.state?.closing.find((p) => p.id === id) || null;
  },
  step(id) {
    for (const p of [...(this.state?.projects || []), ...(this.state?.closing || [])]) {
      const s = p.steps.find((x) => x.id === id);
      if (s) return { step: s, project: p };
    }
    return null;
  },

  go(view, { project = null, step = null } = {}) {
    this.view = view;
    if (project != null) this.projectId = project;
    this.focusStep = step;
    // Phones: the Projects tab opens the list; a project is a page of its own.
    const hash = view === 'projects' && this.projectId && (project != null || !isMobile()) ? `#projects/${this.projectId}` : `#${view}`;
    if (location.hash !== hash) history.replaceState(null, '', hash);
    render();
    window.scrollTo(0, 0);
  },

  /** Runs a change: the answer's state is drawn; errors are shown. */
  async run(promise, { undo = null, done = null, failed = null } = {}) {
    let entry = null;
    if (undo) entry = this.undo.push({ label: undo.label, undo: async () => { await this.run(undo.run()); } });
    try {
      const res = await promise;
      if (res?.state) this.setState(res.state);
      if (done) done(res);
      return res;
    } catch (err) {
      entry?.cancel();
      toast(failed ? `${failed}: ${err.message}` : err.message, { type: 'error' });
      return null;
    }
  },

  setState(state) {
    this.state = state;
    render();
  },

  /**
   * Fetches the state and draws it. A failure says so: a line with Retry
   * while nothing is shown yet, else one toast (not one per tick).
   */
  async reload() {
    try {
      this.setState(await api.state());
      this.reloadFailed = false;
      return true;
    } catch (err) {
      if (err.status === 401) return false;
      if (!this.state) loadError(err, () => this.reload());
      else if (!this.reloadFailed) toast(`Could not refresh: ${err.message}`, { type: 'error' });
      this.reloadFailed = true;
      return false;
    }
  },
};

/** The first load failed: one line and a Retry, never a blank page. */
function loadError(err, retry) {
  clear($('view'), h('div', { class: 'empty load-error', attrs: { role: 'alert' } },
    h('p', {}, `Could not load Project: ${err.message}`),
    h('button', { type: 'button', class: 'button primary', onclick: retry }, 'Retry')));
}

function readHash() {
  const [view, id] = location.hash.replace(/^#/, '').split('/');
  if (VIEWS.some((v) => v.id === view)) app.view = view;
  if (view === 'projects' && id) app.projectId = Number(id);
}

let bar = null;

function render() {
  const s = app.state;
  if (!s) return;
  // A date has passed: nothing else until it is moved or removed.
  const late = blocked();
  document.body.classList.toggle('late-gate', late);
  if (late) {
    clear($('tabs'));
    $('phone-title').textContent = s.late.length === 1 ? 'A date has passed' : `${s.late.length} dates have passed`;
    $('fab').hidden = true;
    renderLate($('view'));
    return;
  }
  if (isMobile() && !PHONE_VIEWS.includes(app.view)) {
    app.view = 'today';
    history.replaceState(null, '', '#today');
  }
  // Header: tabs (desktop), the alerts count, settings, lock.
  clear($('tabs'), VIEWS.map((v, i) => h('button', {
    type: 'button', class: ['tab', app.view === v.id && 'active'], title: `${v.label} (${displayKey(String(i + 1))})`,
    onclick: () => app.go(v.id),
  }, v.label)));
  bar?.setActive(app.view);
  document.body.dataset.view = app.view;
  if (app.view !== 'projects') foldSteps(); // the page is left: its steps fold
  const main = $('view');
  const title = { today: 'Today', projects: 'Projects', deadlines: 'Deadlines', links: 'Links', guide: 'Guide' }[app.view];
  $('phone-title').textContent = title;
  // Phones: the list of projects adds with the round + (the dialog chooses project or task).
  $('fab').hidden = app.view !== 'projects' || location.hash.includes('/');
  if (app.view === 'today') renderToday(main);
  else if (app.view === 'projects') renderProjects(main);
  else if (app.view === 'deadlines') renderDeadlines(main);
  else if (app.view === 'links') renderLinks(main);
  else renderGuide(main);
}

function keyTable() {
  if (blocked()) return [{ keys: ['u'], label: 'Undo', group: 'General', run: () => app.undo.run() }];
  const views = VIEWS.map((v, i) => ({ keys: [String(i + 1)], label: v.label, group: 'Views', run: () => app.go(v.id) }));
  const general = [
    { keys: ['u'], label: 'Undo', group: 'General', run: () => app.undo.run() },
    { keys: ['a'], label: 'New project', group: 'General', run: () => openProjectDialog(null) },
    { keys: ['t'], label: 'New single task', group: 'General', run: () => openProjectDialog(null, 'task') },
    { keys: [','], label: 'Settings', group: 'General', run: () => openSettings() },
  ];
  if (app.state?.proposals.length) {
    general.push({ keys: ['p'], label: 'Review the proposal', group: 'General', run: () => openProposal(app.state.proposals[0].id) });
  }
  let own = [];
  if (app.view === 'today') own = todayKeys();
  else if (app.view === 'projects') own = projectKeys();
  else if (app.view === 'deadlines') own = deadlineKeys();
  return [...views, ...own, ...general];
}

async function start() {
  readHash();
  window.addEventListener('hashchange', () => { readHash(); render(); });
  bar = tabBar($('tabbar'), VIEWS.filter((v) => PHONE_VIEWS.includes(v.id)), { onSelect: (id) => app.go(id) });
  $('settings').append(icon('settings'));
  $('settings').onclick = () => openSettings();
  $('fab').append(icon('plus'));
  $('fab').onclick = () => openProjectDialog(null);
  initKeys({ table: keyTable, helpTitle: 'Project' });

  registerApp({ appName: 'Project' });
  // Phones: a project is a page pushed over the list; the swipe from the left edge goes back.
  edgeSwipe($('view'), () => {
    if (isMobile() && app.view === 'projects' && location.hash.includes('/')) {
      history.replaceState(null, '', '#projects');
      render();
      window.scrollTo(0, 0);
    }
  });

  const lock = createLock({ appName: 'Project', onUnlocked: () => app.reload() });
  setUnauthorized(() => { if (!topModal()) lock.showLogin(); });
  try {
    await lock.start();
  } catch (err) {
    loadError(err, () => location.reload());
    return;
  }
  if (!lock.status.no_auth) {
    const b = lock.button();
    $('lock').append(b);
  }
  // Today changes at midnight, and the page may stay open for days: reload
  // when the page comes back, the network returns or the day changes.
  onResume(() => { if (lock.status.authenticated || lock.status.no_auth) app.reload(); });
  setInterval(() => { if (!document.hidden) app.reload(); }, 10 * 60 * 1000);
}

start();
window.projectApp = app;
export { isMobile, openMenu };
