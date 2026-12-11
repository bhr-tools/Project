// Calls to the server. Every change answers the new state, which the app
// draws at once.
import { ApiError } from '/kit/js/errors.js';
import { isOfflineCopy } from '/kit/js/connection.js';

let onUnauthorized = () => {};
export function setUnauthorized(fn) { onUnauthorized = fn; }

async function call(method, path, body) {
  let res;
  try {
    res = await fetch(path, {
      method,
      credentials: 'same-origin',
      headers: body !== undefined ? { 'Content-Type': 'application/json' } : {},
      body: body !== undefined ? JSON.stringify(body) : undefined,
    });
  } catch {
    throw new ApiError(method === 'GET' ? 'Cannot reach the server. Check your connection.' : 'This needs the connection: you are offline, nothing was changed.', 0);
  }
  const copy = isOfflineCopy(res); // shows or hides the offline pill (kit connection.js)
  if (method === 'GET') api.offline = copy;
  const data = res.status === 204 ? null : await res.json().catch(() => null);
  if (res.status === 401) onUnauthorized();
  if (!res.ok) throw new ApiError(data?.error || `Error ${res.status}`, res.status, data);
  return data;
}

export const api = {
  offline: false, // the last state read is the device's copy (read only)
  state: () => call('GET', '/api/state'),
  addProject: (body) => call('POST', '/api/projects', body),
  updateProject: (id, body) => call('PATCH', `/api/projects/${id}`, body),
  deleteProject: (id) => call('DELETE', `/api/projects/${id}`),
  reopenProject: (id) => call('POST', `/api/projects/${id}/reopen`, {}),
  resetProject: (id) => call('POST', `/api/projects/${id}/reset`, {}),
  forgetProject: (id) => call('POST', `/api/projects/${id}/forget`, {}),
  addStep: (projectId, body) => call('POST', `/api/projects/${projectId}/steps`, body),
  updateStep: (id, body) => call('PATCH', `/api/steps/${id}`, body),
  moveStep: (id, body) => call('POST', `/api/steps/${id}/move`, body),
  deleteStep: (id) => call('DELETE', `/api/steps/${id}`),
  link: (step, waitsFor) => call('POST', '/api/links', { step, waits_for: waitsFor }),
  unlink: (step, waitsFor) => call('DELETE', '/api/links', { step, waits_for: waitsFor }),
  restore: (snapshot) => call('POST', '/api/restore', snapshot),
  saveRecurrence: (id, body) => (id ? call('PATCH', `/api/recurrences/${id}`, body) : call('POST', '/api/recurrences', body)),
  deleteRecurrence: (id) => call('DELETE', `/api/recurrences/${id}`),
  moveRecurrence: (id, index) => call('POST', `/api/recurrences/${id}/move`, { index }),
  markRecurrence: (id, day, done) => call('POST', `/api/recurrences/${id}/done`, { day, done }),
  applyProposal: (id, chosen) => call('POST', `/api/proposals/${id}/apply`, { chosen }),
  dismissProposal: (id) => call('POST', `/api/proposals/${id}/dismiss`, {}),
  undoProposal: (id) => call('POST', `/api/proposals/${id}/undo`, {}),
  saveSettings: (body) => call('PATCH', '/api/settings', body),
  tokens: () => call('GET', '/api/tokens'),
  createToken: (name) => call('POST', '/api/tokens', { name }),
  deleteToken: (id) => call('DELETE', `/api/tokens/${id}`),
};
