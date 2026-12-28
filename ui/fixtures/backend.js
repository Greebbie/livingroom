// An in-memory stand-in for the core, so every screen opens without it.
// It answers the routes in docs/API.md well enough to click through.
import { english } from './en.js';
import { FIXTURES, DETAIL, BLANK, MINUTED, EMPTIED, MORNINGS, DOCS, FILES, OPTIONS, LEGACY, BOTS, PREVIEWS, LOOKS, DATE, BROKEN, opAt, opDone, makeProposal, newcomer } from './data.js';

export function makeFixture(name, time, params) {
  const f = structuredClone(FIXTURES[name] || FIXTURES.empty);
  const [hh, mm] = (time || f.time || '10:20').split(':').map(Number), base = +new Date(...DATE, hh, mm), t0 = performance.now();
  const now = () => new Date(base + performance.now() - t0);
  const residents = f.residents, messages = f.messages || [];
  // ?scroll=120 opens the sheet scrolled, for screenshots.
  if (f.view && params.get('scroll')) f.view.scroll = +params.get('scroll');
  if (f.view?.context) f.view.context = params.get('lang') === 'en' ? english(f.view.context) : f.view.context;
  const homes = {}, files = { ...FILES }, options = structuredClone(OPTIONS);
  const home = id => homes[id] ||= structuredClone(DETAIL[id] || BLANK);
  if (name === 'finished') home('yan').runs = [EMPTIED];
  if (name === 'result') home('yan').runs = structuredClone(MORNINGS);
  if (name === 'handover') home('mi').runs = [MINUTED];
  if (name === 'set-gemini') options.executors.push(structuredClone(LEGACY));
  if (name === 'bare') for (const e of options.executors) Object.assign(e, { available: false, version: '', signed_in: '', note: `未找到 ${e.program}`, sign_in: '' });
  if (name === 'scanning-bare') options.sources.find(s => s.kind === 'orca').available = false;
  if (name === 'movein-signin') for (const e of options.executors) if (e.name !== 'codex') e.available = false;
  if (name === 'broken') { home('yan').settings.problems['automations.json'] = BROKEN; files['automations.json'] = files['automations.json'].replace('"每日简报",', '"每日简报"'); }
  if (f.allowance) home('yan').settings.allowance = f.allowance;
  const ok = (id, fn) => { fn(home(id).settings); push(id); return { ok: true }; };
  const auto = id => Object.keys(DETAIL).concat('mi', 'zhang').flatMap(r => home(r).settings.automations).find(a => a.id === id);
  let on = null, choice = params.get('lang') || '', spoken = choice || 'zh';
  const said = x => spoken === 'en' ? english(x) : structuredClone(x);
  const state = () => said({ server_time: now().toISOString(), version: 'fixture', language: spoken, max_residents: f.max || 24, mailbox: box(), residents: structuredClone(residents) });
  const box = () => ({ unread: messages.filter(m => !m.read_at).length, waiting: messages.filter(m => m.needs_you).length });
  const push = id => { on?.state(state()); on?.change({ type: 'message', id, resident_id: '' }); };
  const who = id => residents.find(r => r.id === id);
  const put = m => { const i = messages.findIndex(x => x.id === m.id); if (i < 0) messages.unshift(m); else messages[i] = m; count(m.resident_id); push(m.id); return m; };
  const count = id => { const r = who(id), l = messages.filter(m => m.resident_id === id); if (r) { const asks = m => m.kind === 'permission' && m.needs_you; r.unread = l.filter(m => !m.read_at && !asks(m)).length; r.pending = l.filter(m => (m.read_at || asks(m)) && m.needs_you).length; } };
  const later = (ms, fn) => setTimeout(fn, ms);
  const decide = (m, resolution) => put({ ...m, read_at: m.read_at || now().toISOString(), needs_you: false, section: 'earlier', resolved_at: now().toISOString(), actions: [], resolution });

  const scanned = name.startsWith('scanning') && new Promise(done => addEventListener('fixture-scanned', done)); // a cold start asks every CLI
  const routes = [
    ['GET /state', () => state()],
    ['GET /messages', () => ({ messages: messages.filter(m => m.kind !== 'user'), mailbox: box() })],
    ['GET /residents/:id', id => { const d = home(id); return { resident: who(id), ...d, messages: messages.filter(m => m.resident_id === id) }; }],
    ['POST /residents/:id/allowance', id => ({ allowance: home(id).settings.allowance || null })],
    ['GET /deliveries/:id', id => ({ delivery: messages.map(m => m.delivery).concat(DETAIL.yan.deliveries).find(d => d && d.id === id), content: DOCS[id], raw_url: '' })],
    ['POST /messages/:id/read', id => { const m = messages.find(m => m.id === id); return { message: m.read_at ? m : put({ ...m, read_at: now().toISOString(), section: m.needs_you ? 'waiting' : 'earlier' }) }; }],
    ['POST /messages/:id/actions/:key', (id, b, key) => {
      const m = messages.find(m => m.id === id), a = m.actions.find(a => a.key === key), label = a?.label;
      if (a?.open) return { message: put({ ...m, read_at: m.read_at || now().toISOString(), section: 'earlier' }), run: null, delivery_id: m.delivery.id };
      if (m.operation && (key === 'confirm' || key === 'retry')) {
        const pace = name === 'handover' ? .6 : 1;
        later(700 * pace, () => put(opAt(m, 'submitting'))); later(1500 * pace, () => put(opAt(m, 'verifying'))); later(2400 * pace, () => put(opDone(m)));
        return { message: put(opAt(m, 'confirmed')), run: null };
      }
      if (m.kind === 'permission') {
        const r = who(m.resident_id), p = home(r.id).settings.permission;
        if (key === 'auto') { const x = p.modes.find(x => x.name === 'auto'); Object.assign(p, { mode: x.name, title: x.title, detail: x.detail }); }
        r.run = { ...r.run, step: '工作中' }; later(900, () => { r.run = null; push(r.id); });
        return { message: decide(m, { allow: '已允许一次', always: '已允许本次运行', deny: '已拒绝', auto: '已允许，权限改为自动运行' }[key]), run: null };
      }
      if (m.kind === 'budget') { if (key === 'raise') home(m.resident_id).settings.budget.cap = +b.text; return { message: decide(m, key === 'raise' ? `上限已改为 $${b.text}` : label), run: null }; }
      if (m.kind === 'ask' && key === 'opt1') later(600, () => put({ ...makeProposal(), read_at: null }));
      return { message: m.kind === 'delivery' ? m : decide(m, label), run: m.kind === 'delivery' ? {} : null };
    }],
    ['GET /settings', () => ({ language: choice, in_use: spoken, home: '/Users/me/Library/Application Support/LivingRoom', version: '0.2.2' })],
    ['PATCH /settings', (_, b) => { choice = b.language; spoken = choice || 'zh'; on?.state(state()); return { language: choice, in_use: spoken, home: '/Users/me/Library/Application Support/LivingRoom', version: '0.2.2' }; }],
    ['GET /options(?:\\?fresh=1)?', () => options],
    ['GET /install', () => ({ install: options.install })],
    ['POST /install', (_, b) => {
      const i = options.install, ready = () => { i.state = 'ready'; Object.assign(options.executors.find(e => e.name === 'opencode'), { available: true, version: i.version, private: true, signed_in: 'no', free: 'opencode/deepseek-free', models: ['opencode/deepseek-free'], note: '未登录，可使用其免费模型，或填写自己的密钥' }); on?.change({ type: 'install' }); };
      if (b instanceof Blob || b?.path) { if (b.size < 10) throw new Error('未安装：此文件不是经过校验的 opencode 2.6.7 压缩包，请使用未经修改的 opencode-darwin-arm64.zip。'); ready(); return { install: i }; }
      const tick = () => {
        if (i.state !== 'downloading') return;
        if (i.done >= 6e7) i.source = 'npmmirror.com'; // as if the first had become too slow
        i.done = Math.min(i.size, i.done + 2e7); on?.change({ type: 'install', id: 'opencode', resident_id: '' });
        if (i.done < i.size) return later(150, tick);
        i.state = 'checking'; on?.change({ type: 'install' });
        later(300, ready);
      };
      i.state = 'downloading'; i.source ||= 'github.com'; later(150, tick); return { install: i };
    }],
    ['DELETE /install', () => { options.install.state = 'stopped'; return { install: options.install }; }],
    ['GET /sources/orca', () => ({ bots: BOTS })],
    ['POST /previews', (_, b) => { const p = { ...(PREVIEWS[b?.source] || PREVIEWS.resident) }; if (b?.name) p.name = b.name; if (b?.purpose) p.purpose = b.purpose; return p; }],
    ['POST /residents', (_, b) => {
      if (name === 'handover') { // moves in, works for a moment and comes back with something to confirm
        const r = newcomer(); residents.push(r); push(r.id);
        later(500, () => { r.run = { id: 'u_1', kind: 'automation', name: '整理会议记录', step: '正在整理今天的会议记录', started_at: now().toISOString() }; push(r.id); });
        later(2000, () => { r.run = null; put(makeProposal()); });
        return { resident: r };
      }
      const r = { ...structuredClone(FIXTURES.day.residents[0]), name: b.name, run: null, next: null }; residents.push(r);
      home('yan').settings.automations.forEach(a => { a.enabled = false; }); home('yan').runs = []; push(r.id); return { resident: r };
    }],
    ['PATCH /residents/:id', (id, b) => {
      const r = who(id), s = home(id).settings;
      if (b.name) r.name = b.name; if (b.delivery_dir !== undefined) s.delivery_dir = b.delivery_dir;
      if (b.role !== undefined) r.role = b.role;
      if (b.permission) { const m = s.permission.modes.find(x => x.name === b.permission); Object.assign(s.permission, { mode: m.name, title: m.title, detail: m.detail }); }
      if (b.budget !== undefined) s.budget.cap = b.budget || null;
      if (b.notifications) Object.assign(s.notifications, b.notifications);
      if (b.model) {
        const m = b.model;
        if (m.connection) { const c = { id: 'c_' + options.connections.length + 1, name: m.connection.name || m.connection.base_url, base_url: m.connection.base_url, has_key: true, used_by: 1 }; options.connections.push(c); m.connection_id = c.id; }
        r.model = { executor: m.executor, executor_title: options.executors.find(e => e.name === m.executor).title, model: m.model, effort: m.effort, connection_id: m.connection_id, connection_name: options.connections.find(c => c.id === m.connection_id)?.name || '' };
      }
      push(id); return { resident: r };
    }],
    ['POST /residents/:id/look', id => { const l = Object.values(LOOKS), r = who(id); r.appearance = l[(l.findIndex(x => x.species === r.appearance.species) + 1) % l.length]; push(id); return { resident: r }; }],
    ['POST /reload', () => ({ server_time: now().toISOString() })],
    ['GET /residents/:id/files?path=:path', (id, _, path) => { const p = decodeURIComponent(path), text = files[p] ?? '# ' + p + '\n'; return { path: p, text, version: text }; }],
    ['PUT /residents/:id/files', (id, b) => {
      if (/\.json$/.test(b.path)) { try { JSON.parse(b.text); } catch { throw new Error(said(`未保存：${BROKEN}。`)); } delete home(id).settings.problems[b.path]; }
      if (b.version !== (files[b.path] ?? '# ' + b.path + '\n')) throw new Error('这个文件刚刚被修改，请重新打开。');
      files[b.path] = b.text; push(id); return { path: b.path, text: b.text, version: b.text };
    }],
    ['POST /residents/:id/skills', id => { ok(id, s => s.skills.push({ name: 'added', description: '新添加的技能。', enabled: true })); return { added: ['added'], skipped: [] }; }],
    ['PATCH /residents/:id/skills/:name', (id, b, name) => ok(id, s => { s.skills.find(k => k.name === name).enabled = b.enabled; })],
    ['DELETE /residents/:id/skills/:name', (id, _, name) => ok(id, s => { s.skills = s.skills.filter(k => k.name !== name); })],
    ['PUT /residents/:id/tools/:name', (id, b, name) => ok(id, s => {
      const old = s.tools.find(t => t.name === name), t = { name, url: b.url, command: b.command, args: b.args, enabled: b.enabled, keys: b.keys.map(k => ({ name: k, set: !!b.values?.[k] || !!old?.keys.find(x => x.name === k)?.set })) };
      if (old) Object.assign(old, t); else s.tools.push(t);
    })],
    ['DELETE /residents/:id/tools/:name', (id, _, name) => ok(id, s => { s.tools = s.tools.filter(k => k.name !== name); })],
    ['POST /residents/:id/automations', (id, b) => { ok(id, s => s.automations.push({ id: 's_new', resident_id: id, when_text: b.cron, enabled: true, next_at: null, today: { status: 'none', at: null }, ...b })); return { automation: {} }; }],
    ['PATCH /automations/:id', (id, b) => { const a = auto(id); Object.assign(a, b); if (b.cron) { a.when_text = b.cron; a.on = null; } if (b.on) { a.cron = ''; a.when_text = '“' + b.on.folder.split('/').pop() + '”有新文件时'; a.next_at = null; a.today = { status: 'watching', at: null }; } push(id); return { automation: a }; }],
    ['DELETE /automations/:id', id => { for (const d of Object.values(homes)) d.settings.automations = d.settings.automations.filter(a => a.id !== id); push(id); return { ok: true }; }],
    ['POST /automations/:id/today', (id, b) => { const a = auto(id); a.today = b.action === 'skip' ? { status: 'skipped', at: null } : { status: 'postponed', at: `2026-12-26T${b.at}:00+08:00` }; push(id); return { automation: a }; }],
    ['PATCH /connections/:id', (id, b) => { const c = options.connections.find(c => c.id === id); Object.assign(c, { name: b.name, base_url: b.base_url, prices: b.prices }); return { connection: c }; }],
    ['DELETE /connections/:id', id => { options.connections = options.connections.filter(c => c.id !== id); return { ok: true }; }],
    ['POST /residents/:id/export', (id, b) => ({ path: `${b.dir}/${who(id).name}-export` })],
    ['POST /residents/:id/trial', id => {
      const r = who(id); r.run = { id: 'u_1', kind: 'trial', name: '', step: '正在查看第 1 个来源', started_at: now().toISOString() }; push(id);
      later(2500, () => { r.run = null; const m = structuredClone(FIXTURES.inbox.messages[1]); put({ ...m, resident_id: id, delivery: { ...m.delivery, trial: true } }); });
      return { run: { id: 'u_1' } };
    }],
    ['POST /residents/:id/rest', (id, b) => { Object.assign(who(id), { resting: true, rest_until: b.until || null }); push(id); return { resident: who(id) }; }],
    ['POST /residents/:id/resume', id => { Object.assign(who(id), { resting: false, rest_until: null }); push(id); return { resident: who(id) }; }],
    ['POST /residents/:id/moveout', id => { residents.splice(residents.indexOf(who(id)), 1); push(id); return { ok: true, kept_path: '' }; }],
    ['POST /residents/:id/chat', (id, b) => ({ message: put({ ...structuredClone(FIXTURES.card.messages[2]), id: 'm_' + performance.now(), resident_id: id, body: b.text, created_at: now().toISOString() }), run: {} })],
  ].map(([k, fn]) => [new RegExp('^' + k.replace(/(\/files)\?/, '$1\\?').replace(/:\w+/g, '([^/]+)') + '$'), fn]);

  return {
    view: f.view,
    transport: {
      now, raw: () => '#',
      async call(method, path, body) {
        if (path.startsWith('/options')) await scanned;
        for (const [re, fn] of routes) {
          const m = `${method} ${path}`.match(re);
          if (m) return said(m.length > 1 ? fn(m[1], body, m[2]) : fn(null, body));
        }
        throw new Error('fixture: ' + method + ' ' + path);
      },
      events(h) {
        on = h; queueMicrotask(() => h.state(state()));
        // For the click-through: lose the connection, miss a message, come back.
        // The owner has signed in, in a terminal.
        addEventListener('fixture-login', () => Object.assign(options.executors.find(e => e.name === 'codex'), { signed_in: 'yes', note: '已登录', sign_in: '' }));
        addEventListener('fixture-down', () => h.down());
        // The owner changes a file in another program.
        addEventListener('fixture-edit', e => Object.assign(files, e.detail));
        addEventListener('fixture-up', () => {
          const r = residents[0];
          messages.unshift({ ...structuredClone(FIXTURES.card.messages[1]), id: 'm_missed', resident_id: r.id, resident_name: r.name, title: '运行中断', read_at: null });
          r.run = null; r.unread = 1; h.state(state());
        });
      },
    },
  };
}
