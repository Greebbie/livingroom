import { isoLocal } from './dom.js';
import { shell } from './shell.js';
import { t } from './i18n.js';

// The only module that talks to the core (docs/api.md). In fixture mode the
// same calls go to an in-memory stand-in instead.
const params = new URLSearchParams(location.search);
export const fixtureName = params.get('fixture');

// Decisions need a token (docs/api.md, POST /api/session). The desktop app hands
// it over; in a browser the address from the terminal carries a code for it. It
// is kept nowhere but here.
let token = '';
async function session() {
  if (shell.on) { token = await shell.token(); return; }
  const code = new URLSearchParams(location.hash.slice(1)).get('k');
  if (!code) return;
  history.replaceState(null, '', location.pathname + location.search);
  token = (await transport.call('POST', '/session', { code })).token;
}

let transport = {
  async call(method, path, body, again) {
    const opt = { method, headers: token ? { 'X-LivingRoom-Token': token } : {} };
    if (body instanceof Blob) { opt.body = body; opt.headers['Content-Type'] = 'application/octet-stream'; }
    else if (method !== 'GET') { opt.body = JSON.stringify(body || {}); opt.headers['Content-Type'] = 'application/json'; }
    let res;
    try { res = await fetch('/api' + path, opt); }
    catch { throw new Error(t`无法连接后台服务，服务可能未运行。`); }
    const data = await res.json().catch(() => null);
    // No token yet, or the service behind the desktop app was replaced by a new one.
    if (data?.error?.code === 'no_token' && shell.on && !again) { await session(); return this.call(method, path, body, true); }
    if (!res.ok) throw new Error(data?.error?.message || t`后台服务返回 ${res.status}，未说明原因。`);
    return data;
  },
  events(on) {
    const es = new EventSource('/api/events');
    es.addEventListener('state', e => on.state(JSON.parse(e.data)));
    es.addEventListener('change', e => on.change(JSON.parse(e.data)));
    es.onerror = () => {
      on.down();
      // The browser reconnects by itself after a dropped line, but not after an HTTP error.
      if (es.readyState === EventSource.CLOSED) setTimeout(() => this.events(on), 3000);
    };
  },
  now: () => new Date(),
  raw: id => `/api/deliveries/${encodeURIComponent(id)}/raw`,
};

// Returns what the fixture wants on screen first, or null.
export async function init() {
  // In the desktop app the first decision asks for it: the app answers nobody before shell.ready.
  if (!fixtureName) { if (!shell.on) await session().catch(() => {}); return null; }
  const { makeFixture } = await import('../fixtures/backend.js');
  const f = makeFixture(fixtureName, params.get('time'), params);
  transport = f.transport;
  return f.view;
}

const e = encodeURIComponent;
const get = p => transport.call('GET', p), post = (p, b) => transport.call('POST', p, b), patch = (p, b) => transport.call('PATCH', p, b);
const put = (p, b) => transport.call('PUT', p, b), del = p => transport.call('DELETE', p);
const home = (id, rest = '') => `/residents/${e(id)}${rest}`;
export const api = {
  now: () => transport.now(),
  events: on => transport.events(on),
  state: () => get('/state'),
  settings: () => get('/settings'),
  setLanguage: language => patch('/settings', { language }),
  reload: () => post('/reload'), // look at the files again
  options: fresh => get('/options' + (fresh ? '?fresh=1' : '')),
  // true: download it, false: stop, a file or { path }: take it from there
  install: go => go === undefined ? get('/install') : go ? post('/install', go === true ? undefined : go) : del('/install'),
  orcaBots: () => get('/sources/orca'),
  preview: b => post('/previews', b),
  moveIn: b => post('/residents', b),
  resident: id => get(home(id)),
  edit: (id, b) => patch(home(id), b),
  look: id => post(home(id, '/look')),
  allowance: id => post(home(id, '/allowance')), // look again how much of the subscription is used
  file: (id, path) => get(home(id, `/files?path=${e(path)}`)),
  saveFile: (id, b) => put(home(id, '/files'), b),
  addSkills: (id, b) => post(home(id, '/skills'), b),
  skill: (id, name, enabled) => patch(home(id, `/skills/${e(name)}`), { enabled }),
  dropSkill: (id, name) => del(home(id, `/skills/${e(name)}`)),
  tool: (id, name, b) => put(home(id, `/tools/${e(name)}`), b),
  dropTool: (id, name) => del(home(id, `/tools/${e(name)}`)),
  addAutomation: (id, b) => post(home(id, '/automations'), b),
  automation: (id, b) => patch(`/automations/${e(id)}`, b),
  dropAutomation: id => del(`/automations/${e(id)}`),
  today: (id, b) => post(`/automations/${e(id)}/today`, b),
  saveConnection: (id, b) => patch(`/connections/${e(id)}`, b),
  dropConnection: id => del(`/connections/${e(id)}`),
  trial: (id, automation) => post(home(id, '/trial'), automation ? { automation_id: automation } : {}),
  rest: (id, until) => post(home(id, '/rest'), until ? { until: isoLocal(until) } : {}),
  resume: id => post(home(id, '/resume')),
  moveOut: (id, keep) => post(home(id, '/moveout'), { keep_deliveries: keep }),
  chat: (id, text, ctx) => post(home(id, '/chat'), ctx ? { text, context_message_id: ctx } : { text }),
  exportUrl: (id, memory) => `/api${home(id, '/export')}${memory ? '?memory=1' : ''}`,
  exportFolder: (id, b) => post(home(id, '/export'), b),
  messages: () => get('/messages'),
  read: id => post(`/messages/${e(id)}/read`),
  act: (id, key, text) => post(`/messages/${e(id)}/actions/${e(key)}`, text === undefined ? {} : { text }),
  delivery: id => get(`/deliveries/${e(id)}`),
  rawUrl: id => transport.raw(id),
};
