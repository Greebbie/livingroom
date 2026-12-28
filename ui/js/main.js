import { api, init, fixtureName } from './api.js';
import { h, upcoming, markdown } from './dom.js';
import { Room } from './room.js';
import { Roster } from './roster.js';
import { messageCard } from './cards.js';
import { newMoveIn, moveInView } from './movein.js';
import { residentPage, reread } from './resident.js';
import { line, pick } from './forms.js';
import { shell } from './shell.js';
import { t, speak } from './i18n.js';

const $ = id => document.getElementById(id);
const sheet = $('sheet');

let state = null;       // body of /api/state
let live = false;       // a real state has arrived at least once
let view = null;        // null | {name:'inbox'|'card'|'doc'|'movein', ...}
let options = null;     // body of /api/options
let messages = null;    // body.messages of /api/messages
let notice = '';        // one line at the top of the sheet
let down = false, dragging = false;
const busy = new Set(); // message ids with a request in flight
const drafts = {};      // unsent chat text per resident

let lastHtml = '';      // what the sheet shows

// Before the room, so its first frame already uses the right clock.
const start = await init();
const names = () => { $('room').setAttribute('aria-label', t`房间`); sheet.setAttribute('aria-label', t`面板`); lastHtml = ''; };
addEventListener('language', () => { names(); options = null; if (live) loadOptions(); });
if (fixtureName) document.documentElement.classList.add('still');
const room = new Room($('room'), () => api.now(), {
  door: () => openMoveIn(), mail: () => openInbox(), open: id => visit(id), frame: (id, k) => roster.frame(id, k),
  empty: () => { if (view && !filling()) close(); },
});
const kept = {}; // a fixture starts afresh each time
names();
const memory = {
  get(key) { try { return fixtureName ? kept[key] : localStorage.getItem(key); } catch { return kept[key]; } },
  set(key, value) { kept[key] = value; try { if (!fixtureName) localStorage.setItem(key, value); } catch { /* private window */ } },
};
const roster = new Roster(room, memory, { open: id => visit(id) });
// ?room=tall asks for the higher room; the desktop app also changes it on the spot.
function roomSize(tall) { room.resize(tall ? 'tall' : 'low'); document.documentElement.style.setProperty('--room', room.height + 'px'); fitWindow(sheet.className); }
const residentOf = id => state.residents.find(r => r.id === id);

// ---- room ----
export function doing(r) {
  if (down) return t`后台未连接`;
  if (r.unread > 0) return t`有 ${r.unread} 项新内容`;
  if (r.pending > 0) return t`等待确认`;
  if (r.run) return r.run.step || t`工作中`;
  if (r.limit) return r.limit;
  if (r.resting) return r.rest_until ? t`休息至${upcoming(r.rest_until, api.now())}` : t`休息中`;
  return r.next ? t`${upcoming(r.next.at, api.now())} 运行` : r.watching ? t`等待“${r.watching}”中的新文件` : t`暂无安排`;
}

function drawRoom() {
  if (!state) return;
  const n = state.mailbox.unread, w = state.mailbox.waiting, selected = view?.name === 'card' ? view.id : null;
  room.set({
    residents: state.residents, flag: n > 0, doorOpen: !state.residents.length || dragging || view?.name === 'movein', selected, label: doing,
    mailLabel: t`信箱` + (n ? t` · ${n} 项未读` : w ? t` · ${w} 项待处理` : ''),
  });
  roster.set(room.list, doing, selected);
}
// Clicking somebody, on the shelf or in the roster.
function visit(id) { openCard(id); room.reveal(room.list.findIndex(a => a.r.id === id)); }

// ---- sheet ----
// An input method is lost when its field is replaced, so painting waits for it.
let composing = false;
sheet.addEventListener('compositionstart', () => { composing = true; });
sheet.addEventListener('compositionend', () => { composing = false; setTimeout(render); });
let lastName = '', fitted = false, followed = -1;
function render() {
  if (!state || composing) return;
  const empty = !state.residents.length;
  let kids = [], cls = '';
  if (view) { cls = 'open'; kids = VIEWS[view.name](); }
  else if (empty || notice || down) { cls = 'strip'; kids = notice || down ? [] : [h('p.strip-line', null, t`房间暂无居民。点击房门，让第一位居民入住。`)]; }
  const line = down ? t`与后台的连接已断开，正在重新连接。` : notice;
  if (line) kids = [h('div.notice', { role: 'status' }, h('span', null, line), !down && h('button.quiet', { onclick: () => { notice = ''; render(); } }, t`好`)), ...kids];
  kids = kids.flat(9).filter(Boolean);

  const name = view ? [view.name, view.id, view.tab, view.source].join() : '';
  const html = kids.map(k => k.outerHTML).join('') + [...busy];
  if (html !== lastHtml) {
    const keep = {}, scroll = {}, act = document.activeElement, focus = sheet.contains(act) && act.dataset.keep;
    const sel = focus && act.selectionStart != null ? [act.selectionStart, act.selectionEnd] : null;
    const pressed = !focus && sheet.contains(act) && act.dataset.act && [act.closest('[data-id]')?.dataset.id || '', act.dataset.act];
    if (name === lastName) {
      sheet.querySelectorAll('[data-loose]').forEach(e => { keep[e.dataset.keep] = e.value; });
      sheet.querySelectorAll('[data-scroll]').forEach(e => { scroll[e.dataset.scroll] = [e.scrollTop, e.scrollTop + e.clientHeight >= e.scrollHeight - 4]; });
    }
    const opened = [...sheet.querySelectorAll('details')].map(d => d.open);
    sheet.replaceChildren(...kids);
    if (name === lastName) sheet.querySelectorAll('details').forEach((d, i) => { if (opened[i] !== undefined) d.open = opened[i]; });
    // Other fields write into the view as they are typed in, and are painted from it.
    sheet.querySelectorAll('[data-loose]').forEach(e => { if (e.dataset.keep in keep) e.value = keep[e.dataset.keep]; });
    sheet.querySelectorAll('[data-scroll]').forEach(e => {
      const s = scroll[e.dataset.scroll], end = e.dataset.stick !== undefined;
      if (end && (!s || s[1] || Math.abs(s[0] - followed) < 2)) followed = follow(e);
      else if (s) e.scrollTop = s[0];
    });
    if (focus) { const e = sheet.querySelector(`[data-keep="${CSS.escape(focus)}"]`); e?.focus({ preventScroll: true }); if (sel && e) try { e.setSelectionRange(...sel); } catch { /* not a text field */ } }
    else if (pressed) sheet.querySelector((pressed[0] && `[data-id="${CSS.escape(pressed[0])}"] `) + `[data-act="${CSS.escape(pressed[1])}"]`)?.focus({ preventScroll: true });
    lastHtml = html;
    watchRead();
  }
  lastName = name;
  if (sheet.className !== cls || !fitted) { fitted = true; sheet.className = cls; fitWindow(cls); }
  sheet.inert = !cls;
}
// Where the message list should stand while the user has not scrolled it: at the first
// unread card, or else the last. A card with a progress line shows its end, where the result is.
function follow(pane) {
  const unread = new Set((view?.detail?.messages || []).filter(m => !m.read_at).map(m => m.id));
  const el = [...pane.children].find(c => unread.has(c.dataset.id)) || pane.lastElementChild;
  if (el) {
    const top = el.offsetTop - pane.offsetTop;
    pane.scrollTop = el.querySelector('.line5') ? top + el.offsetHeight + 12 - pane.clientHeight : top - 10;
  }
  return pane.scrollTop;
}
// The closed sheet gives its space back to the desktop. Browsers ignore this in an
// ordinary tab; the page is then plain paper below the room.
function fitWindow(cls) {
  const page = room.height + (cls === 'open' ? 436 : cls ? sheet.offsetHeight : 0);
  if (shell.on) return shell.height(page);
  const target = page + outerHeight - innerHeight;
  if (Math.abs(target - outerHeight) > 1) resizeTo(outerWidth, target);
}
// What is about the app and not about somebody in it.
async function openSettings() { show({ name: 'app' }); const v = view, r = await attempt(() => api.settings()); if (r && view === v) { v.s = r; render(); } }
function appSettings() {
  const s = view.s;
  return [h('div.head', null, h('h1.grow', null, t`设置`), closeBtn()),
    h('div.body', null, s && [
      line(t`语言 / Language`, pick('lang', s.language, [['', t`跟随系统`], ['zh', '中文'], ['en', 'English']], async x => { const r = await run(() => api.setLanguage(x)); if (r) { view.s = r; render(); } })),
      line(t`数据位置`, h('span.path', null, h('span.where', null, s.home), shell.on ? h('button.quiet', { type: 'button', onclick: async () => { const wrong = await shell.showFile(s.home); if (wrong) say(wrong); } }, t`打开文件夹`) : null)),
      line(t`版本`, h('span', null, s.version))])];
}
const closeBtn = () => h('button.quiet', { onclick: close }, t`收起`);
function close() { view = null; notice = ''; sections = null; drawRoom(); render(); }
function show(v) { view = v; notice = ''; drawRoom(); render(); }
const say = text => { notice = text; render(); };
async function run(fn) { notice = ''; const r = await attempt(fn); if (r) await refresh(); return r; }
async function attempt(fn) {
  try { return await fn(); } catch (e) { notice = e.message; render(); return undefined; }
}

// ---- messages ----
const long = new Set(); // mailbox cards shown whole
const cardCtx = () => ({
  now: api.now(), busy, appearanceOf: id => residentOf(id)?.appearance,
  act: press, open: openDoc, talk: m => openCard(m.resident_id, { context: m }),
  long: id => long.has(id), more: id => { if (!String(getSelection())) { long.add(id); render(); } },
});
async function press(m, a, text) {
  if (busy.has(m.id)) return;
  busy.add(m.id); render();
  const from = view, r = await attempt(() => api.act(m.id, a.key, text));
  busy.delete(m.id);
  if (r) {
    patchMessage(r.message);
    if (r.delivery_id && view === from) await openDoc(r.message);
  }
  render(); refresh();
}
function patchMessage(m) {
  for (const list of [messages, view?.detail?.messages]) {
    const i = list ? list.findIndex(x => x.id === m.id) : -1;
    if (i >= 0) list[i] = m;
  }
}

// Seeing a message for a second counts as reading it. Reading is never resolving.
const timers = new Map();
const seen = new IntersectionObserver(es => {
  for (const e of es) {
    const id = e.target.dataset.id;
    if (!e.isIntersecting) { clearTimeout(timers.get(id)); timers.delete(id); }
    else if (!timers.has(id)) timers.set(id, setTimeout(() => { timers.delete(id); markRead(id); }, 1000));
  }
}, { threshold: .6 });
const reading = new Set();
function markRead(id) {
  if (reading.has(id) || document.hidden) return;
  reading.add(id);
  api.read(id).then(r => { patchMessage(r.message); render(); }).catch(() => {}).finally(() => reading.delete(id));
}
function watchRead() {
  // Re-rendering must not restart the second for a card that is still there.
  seen.disconnect();
  const unread = new Set([...(messages || []), ...(view?.detail?.messages || [])].filter(m => !m.read_at).map(m => m.id));
  const here = new Set();
  sheet.querySelectorAll('.card[data-id]').forEach(c => { if (unread.has(c.dataset.id)) { here.add(c.dataset.id); seen.observe(c); } });
  for (const [id, t] of timers) if (!here.has(id)) { clearTimeout(t); timers.delete(id); }
}

// ---- inbox ----
let sections = null; // a message stays where it was while the inbox is open, unless it needs you or has been decided
async function openInbox() {
  sections = new Map(); show({ name: 'inbox' });
  await loadMessages();
}
async function loadMessages() {
  const r = await attempt(() => api.messages());
  if (r) { messages = r.messages; render(); }
}
function inbox() {
  const list = messages || [], by = { waiting: [], new: [], earlier: [] };
  for (const m of list) {
    const was = sections?.get(m.id);
    const s = was === 'new' && m.section === 'earlier' && !m.resolved_at ? 'new'
      : was === 'waiting' && m.section === 'earlier' && m.operation ? 'waiting' : m.section;
    sections?.set(m.id, s); by[s].push(m);
  }
  const ctx = cardCtx(), cards = l => l.map(m => messageCard(m, ctx));
  const sec = (name, l) => l.length > 0 && [h('div.sec', null, name, h('i', null, String(l.length))), cards(l)];
  return [
    h('div.head', null, h('h1.grow', null, t`信箱`), h('button.quiet', { 'data-act': 'app', onclick: openSettings }, t`设置`), closeBtn()),
    h('div.body', { 'data-scroll': 'inbox' },
      messages && !by.waiting.length && !by.new.length && h('p.small', null, t`暂无待处理事项。`),
      sec(t`待处理`, by.waiting), sec(t`新内容`, by.new),
      by.earlier.length > 0 && h('details', null, h('summary.sec', null, t`更早`, h('i', null, String(by.earlier.length))), cards(by.earlier))),
  ];
}

// ---- a delivery ----
async function openDoc(m) { await openDelivery(m.delivery, m, view); }
async function openDelivery(d, message, from) {
  show({ name: 'doc', id: d.id, d, message, from, content: undefined });
  const v = view, r = await attempt(() => api.delivery(d.id));
  if (message && !message.read_at) markRead(message.id);
  if (r && view === v) { v.content = r.content; v.d = r.delivery; render(); }
}
function doc() {
  const { d, content, message, from } = view, r = residentOf(d.resident_id);
  return [
    h('div.head', null, h('button.quiet', { onclick: () => { const v = from || { name: 'inbox' }; show(v); refresh(); } }, t`返回`),
      h('h1.grow', null, d.title), closeBtn()),
    h('div.body', { 'data-scroll': 'doc' },
      content === undefined ? null : content === null ? h('p', null, d.summary || t`无法在此显示这个文件。`) : markdown(content),
      h('p.small', null, d.saved_to ? t`已保存至 ${d.saved_to}` : t`仅保存在 LivingRoom 中。`, '  ',
        h('a', { href: api.rawUrl(d.id), download: d.file_name }, t`下载`))),
    r && sayLine(r, { id: d.message_id || message?.id, title: d.title }, () => {}),
  ];
}

// ---- resident page ----
async function openCard(id, opt = {}) {
  show({ name: 'card', id, tab: opt.tab || 'talk', open: opt.open || null, sub: opt.sub || null, context: opt.context || null, detail: null });
  loadOptions(); await loadDetail();
}
async function loadDetail() {
  const v = view, r = await attempt(() => api.resident(v.id));
  if (r && view === v) { v.detail = r; render(); }
}
// Asking every CLI how it is takes seconds the first time, so that starts before anybody needs the answer.
const early = () => api.options().then(r => { if (!options) { options = r; settle(); render(); } }, () => {});
async function loadOptions(fresh) { const r = await attempt(() => api.options(fresh)); if (r) { options = r; settle(); render(); } }
// The model being chosen, in either place, moves on to an executor that is there.
function settle() {
  const d = view?.name === 'movein' ? view.model : null, e = d && options.executors.find(x => x.name === d.executor);
  if (!d || e?.available) return;
  const to = options.executors.find(x => x.available && (x.signed_in !== 'no' || x.free)) || options.executors.find(x => x.available);
  if (to) Object.assign(d, { executor: to.name, model: to.signed_in === 'no' ? to.free : '', effort: '' });
}
let signing = false; // a terminal was opened for it
const machine = {
  checking: false,
  async recheck() { machine.checking = true; render(); await loadOptions(true); machine.checking = false; render(); },
  // LivingRoom never sees the login: the CLI asks for it in a terminal of its own.
  async signIn(name) { const wrong = await shell.signIn(name); signing = !wrong; say(wrong || t`已打开终端。请按提示完成登录，然后返回此处。`); },
  async install(go) { const r = await attempt(() => api.install(go)); if (r) await installed(r.install); },
};
async function installed(i) {
  if (!options) return;
  const was = options.install.state;
  options.install = i;
  if (i.state === 'ready' && was !== 'ready') await loadOptions(true); else render();
}
let asking = false; // progress comes several times a second
async function progress() { if (asking || !options) return; asking = true; await api.install().then(r => installed(r.install), () => {}); asking = false; }
function card() {
  const v = view, r = residentOf(v.id);
  if (!r) return [h('div.head', null, h('h1.grow', null, t`这位居民已搬离`), closeBtn())];
  // How much of the subscription is used is asked for once each time the settings open.
  const login = v.tab === 'settings' && r.model.executor + r.model.connection_id;
  if (login !== v.login && (v.login = login)) api.allowance(v.id).catch(() => {}); // what is new comes as a change
  return [residentPage(v, r, { now: api.now, render, run, attempt, close, doing, options, cards: cardCtx, leave, say, ...machine }),
    v.tab === 'talk' && sayLine(r, v.context, () => { v.context = null; render(); })];
}
async function leave(r, keep) {
  const x = await attempt(() => api.moveOut(r.id, keep));
  if (!x) return;
  view = null; await refresh();
  notice = x.kept_path ? t`${r.name} 已搬离，成果保留在 ${x.kept_path}` : t`${r.name} 已搬离。`;
  drawRoom(); render();
}

function sayLine(r, context, drop) {
  return h('div.say', null,
    context && h('div.chip', null, t`关于：${context.title}`, view.name === 'card' && h('button.quiet', { onclick: drop }, t`移除`)),
    h('form', { onsubmit: async ev => {
      ev.preventDefault();
      const el = ev.target.elements.say, text = el.value.trim();
      if (!text) return;
      const ok = await attempt(() => api.chat(r.id, text, context?.id));
      if (!ok) return;
      delete drafts[r.id];
      const now = sheet.querySelector('[data-keep=say]'); if (now) now.value = '';
      if (view?.name === 'card' && view.id === r.id) { view.context = null; view.tab = 'talk'; await loadDetail(); }
      else await openCard(r.id);
      sheet.querySelector('[data-keep=say]')?.focus();
    } }, h('input', { type: 'text', name: 'say', 'data-keep': 'say', autocomplete: 'off', value: drafts[r.id] || '', placeholder: t`发消息给 ${r.name}…`, 'aria-label': t`发消息给 ${r.name}`, oninput: ev => { drafts[r.id] = ev.target.value; } }),
      h('button.b2', null, t`发送`)));
}

// ---- move-in ----
function roomFull() {
  if (state.residents.length < state.max_residents) return false;
  notice = t`房间已满，最多入住 ${state.max_residents} 位居民。`; render();
  return true;
}
function openMoveIn(preview) {
  if (view?.name === 'movein' && !preview || roomFull()) return;
  show(newMoveIn(preview)); loadOptions();
}
// A .resident file the desktop app was asked to open.
function packFromShell({ preview, error }) {
  if (error) return say(error);
  if (filling()) return say(view.preview.name === preview.name ? t`${preview.name} 的入住页面已打开。` : t`请先完成 ${view.preview.name} 的入住，再添加 ${preview.name}。`);
  openMoveIn(preview);
}
const filling = () => view?.name === 'movein' && !!view.preview;
async function moved(r) { // what is left to decide is which of its habits to switch on
  await refresh(); await openCard(r.id, { tab: 'settings', open: 'automations' });
  if (view?.detail?.settings.automations.length) say(t`${r.name} 已入住。请开启需要的日程。`); else if (view?.name === 'card') { view.open = null; render(); }
}

let depth = 0;
addEventListener('dragenter', ev => { ev.preventDefault(); if (!depth++) { dragging = true; drawRoom(); } });
addEventListener('dragover', ev => ev.preventDefault());
addEventListener('dragleave', () => { if (!--depth) { dragging = false; drawRoom(); } });
addEventListener('drop', ev => {
  ev.preventDefault(); depth = 0; dragging = false; drawRoom();
  const f = ev.dataTransfer.files[0];
  if (f && !filling() && !roomFull()) attempt(() => api.preview(f)).then(p => p && openMoveIn(p));
});

// ---- wiring ----
const VIEWS = { inbox, card, doc, app: appSettings, movein: () => moveInView(view, { attempt, say, render, close, options, moved, ...machine }) };

// Reload whatever is on screen. Coalesced: at most one running, one queued.
let going = null, again = false;
function refresh() {
  if (going) { again = true; return going; }
  going = (async () => {
    do {
      again = false;
      const s = await attempt(() => api.state());
      if (s) { state = s; speak(s.language); }
      if (view?.name === 'inbox') await loadMessages();
      else if (view?.name === 'card') { await loadDetail(); if (view?.open === 'model') await loadOptions(); }
      drawRoom(); render();
    } while (again);
    going = null;
  })();
  return going;
}

// Back from an editor: the files may have changed there.
let looking = false;
addEventListener('focus', async () => {
  if (!live || down || looking) return;
  looking = true;
  // Back from a terminal, perhaps: is the CLI that was not signed in signed in now?
  if (sheet.querySelector('[data-act=signin], [data-act=copylogin]')) { if (signing) { signing = false; notice = ''; } machine.recheck(); }
  await api.reload().catch(() => {});
  if (view?.name === 'card') { await reread(view); await refresh(); }
  looking = false;
});

addEventListener('keydown', ev => { if (ev.key === 'Escape' && view && !filling() && !ev.isComposing) close(); });
roomSize(new URLSearchParams(location.search).get('room') === 'tall');

api.events({
  state(s) { const first = !live; live = true; state = s; speak(s.language); if (down) { down = false; notice = ''; } drawRoom(); render(); if (first && shell.on) shell.ready(packFromShell, roomSize, id => residentOf(id) && visit(id)); if (first) early();
    if (first && start) openFixture(start); else if (!first && view) refresh(); },
  // Single changes can be lost, but a `state` always follows them.
  change(c) { if (c.type === 'install') progress(); },
  down() {
    down = true;
    // What they are doing right now is no longer known, so nobody is shown working.
    state?.residents.forEach(r => { r.run = null; });
    state ||= { residents: [], mailbox: { unread: 0, waiting: 0 }, max_residents: 24 };
    drawRoom(); render();
  },
});

async function openFixture(v) {
  if (v.name === 'inbox') await openInbox();
  else if (v.name === 'card') await openCard(v.id, v);
  else if (v.name === 'doc') { await openInbox(); await openDoc(messages.find(m => m.id === v.message)); }
  else if (v.name === 'app') await openSettings();
  else if (v.name === 'movein') { openMoveIn(v.preview && await api.preview({ source: v.preview })); if (v.source) { view.source = v.source; render(); } }
  if (v.scroll) { await new Promise(r => setTimeout(r, 200)); sheet.querySelector('.body').scrollTop = v.scroll; }
}
