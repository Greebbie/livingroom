// Moving in, on one screen: where from, what comes over, what is still missing.
import { api } from './api.js';
import { h } from './dom.js';
import { face } from './cards.js';
import { shell } from './shell.js';
import { t } from './i18n.js';
import { small, line, pick, text, secret, path, modelDraft, modelForm, modelBody, modeList, trouble, runsOn, usesFree } from './forms.js';

const SOURCES = { sample: '示例', new: '新建', resident: '.resident', orca: 'Orca', openclaw: 'OpenClaw', folder: '文件夹' };
const GROUPS = { ready: '可直接使用', reconnect: '需重新连接', left: '不迁移' };

// With a preview somebody has sent a file, and where else residents come from is not the question.
export function newMoveIn(preview) {
  const v = { name: 'movein', arrived: !!preview, source: preview?.source || 'sample', src: { name: '', purpose: '', resident: '', openclaw: '', folder: '' } };
  if (preview) take(v, preview);
  return v;
}
function take(v, p) {
  v.preview = p;
  v.form = { name: p.name, dir: p.default_delivery_dir, blanks: Object.fromEntries(p.blanks.map(b => [b.key, b.default])), services: Object.fromEntries(p.services.map(s => [s.name, { base_url: s.base_url, api_key: '' }])) };
  v.model = modelDraft(p.model); v.mode = p.suggested_permission === 'ask' ? 'ask' : 'accept-edits'; v.open = v.does = false; // whether the model form is, and the list of what it can do
  if (p.connection) Object.assign(v.model, { connection_id: 'new', name: p.connection.name, base_url: p.connection.base_url });
}

// c: attempt, say, render, close, options, moved(resident)
export function moveInView(v, c) {
  const read = async body => {
    if (v.busy) return;
    v.busy = true; v.preview = null; c.render();
    const p = await c.attempt(() => api.preview(body));
    v.busy = false;
    if (p) take(v, p);
    c.render();
  };
  const p = v.preview, o = c.options;
  const ready = !!o?.executors.some(e => e.name === v.model?.executor && e.available);
  const go = async () => {
    if (v.busy) return;
    v.busy = true; c.render();
    const f = v.form, r = await c.attempt(() => api.moveIn({ token: p.token, name: f.name, blanks: f.blanks, services: f.services, delivery_dir: f.dir, model: modelBody(v.model), permission: v.mode }));
    v.busy = false; c.render();
    if (r) c.moved(r.resident);
  };
  const m = p && o && model(v, p, c);
  // The CLIs are still being asked: Orca keeps its place among the tabs for as long as this page is open, so none of the others move.
  v.early ||= !o;
  const there = k => o ? !!o.sources.find(s => s.kind === k)?.available : k !== 'orca';
  return [
    h('div.head', null, h('h1', null, v.arrived ? t`${v.form.name.trim() || p.name} 即将入住` : t`选择居民`), h('span.grow'), h('button.quiet', { onclick: c.close }, t`收起`)),
    !v.arrived && h('div.seg', { role: 'tablist' }, Object.entries(SOURCES).filter(([k]) => there(k) || k === 'orca' && v.early).map(([k, name]) =>
      h('button', { role: 'tab', 'data-act': k, 'aria-selected': String(v.source === k), disabled: !there(k), onclick: () => { v.source = k; v.preview = null; c.render(); } }, t(name)))),
    h('form.fill', { onsubmit: ev => { ev.preventDefault(); if (p) go(); } },
      p && lead(v, p, c, m),
      h('div.body', { 'data-scroll': 'mv' + !!p + !!m?.open }, !p && source(v, c, read), v.busy && !p && small(t`正在读取…`),
        p && [m?.open && h('div.model', null, modelForm(v.model, o, m.redraw, 'mm', c, m.bad)), table(v, p, c, m), blanks(v, p, c)]),
      p && h('div.foot.btns', null, h('button.b1', { disabled: v.busy || !ready }, t`入住`), !v.arrived && h('button.quiet', { type: 'button', onclick: () => { v.preview = null; c.render(); } }, t`返回`))),
  ];
}

function source(v, c, read) {
  const s = v.src, sub = fn => ev => { ev.preventDefault(); ev.stopPropagation(); fn(); };
  // A form cannot hold another one, so Enter is caught by hand.
  const enter = fn => ({ onkeydown: ev => { if (ev.key === 'Enter' && !ev.isComposing) sub(fn)(ev); } });
  const from = () => read({ source: v.source, path: s[v.source] });
  if (v.source === 'sample') return !c.options ? small(t`正在扫描…`) : c.options.samples.map(x => h('div.item.sample', { 'data-id': x.id }, h('button.main', { type: 'button', 'data-act': 'sample', onclick: () => read({ source: 'sample', id: x.id }) },
    face(x.appearance), h('b', null, x.name), h('span', null, x.role), h('span.why-them', null, x.purpose))));
  if (v.source === 'new') {
    const make = () => read({ source: 'new', name: s.name, purpose: s.purpose });
    return h('div', enter(make), line(t`名称`, text('nn', s, 'name', { maxlength: 40, placeholder: t`小记` })), line(t`用途`, text('np', s, 'purpose', { placeholder: t`每晚将当天的支出整理成表。` })),
      h('div.btns', null, h('button.b1', { type: 'button', onclick: make }, t`继续`)));
  }
  if (v.source === 'orca') {
    if (!v.bots) { v.bots = []; v.wait = true; c.attempt(() => api.orcaBots()).then(r => { v.wait = false; if (r) v.bots = r.bots; c.render(); }); }
    return v.bots.length ? v.bots.map(b => h('div.item', { 'data-id': b.id }, h('button.main', { type: 'button', 'data-act': 'bot', onclick: () => read({ source: 'orca', id: b.id }) }, h('b', null, b.name), h('span', null, b.purpose)), small(b.agent, b.paused && t` · 已暂停`)))
      : small(v.wait ? t`正在读取 Orca…` : t`Orca 中没有 bot。`);
  }
  const file = h('input', { type: 'file', accept: '.resident,.zip', hidden: true, onchange: ev => ev.target.files[0] && read(ev.target.files[0]) });
  const words = { resident: [t`文件`, t`.resident 或 zip 文件的完整路径`], openclaw: [t`工作区`, t`工作区文件夹，或含 CLAW.md 的文件夹`], folder: [t`文件夹`, t`文件夹的完整路径`] }[v.source];
  if (v.source === 'openclaw' && !s.openclaw) s.openclaw = c.options?.sources.find(x => x.kind === 'openclaw')?.path || '';
  return h('div', enter(from), line(words[0], path('sp' + v.source, s, v.source, { file: v.source === 'resident', title: t`选择居民`, placeholder: words[1], redraw: c.render, done: from })),
    h('div.btns', null, h('button.b1', { type: 'button', onclick: from }, t`继续`), !shell.on && v.source === 'resident' && [file, h('button.b2', { type: 'button', onclick: () => file.click() }, t`选择文件…`)]));
}

// Whether what it runs on is fine, and whether the form for it is open: when asked for, or when something is wrong.
function model(v, p, c) {
  const bad = trouble(v.model, c.options, c, 'mm', !!p.connection && !v.open);
  return { bad, open: v.open || !!bad, redraw: () => { v.open = true; c.render(); } };
}

// Name and model stand above everything that scrolls, however long the table is.
function lead(v, p, c, m) {
  const o = c.options;
  return h('div.lead', null, h('div.who', null, face(p.appearance), text('fn', v.form, 'name', { required: true, maxlength: 40, 'aria-label': t`名称`, after: c.render }), h('span', null, p.purpose)),
    !m ? h('div.runs', null, small(t`正在扫描…`)) : m.bad ? h('div.runs.bad.btns', { role: 'status' }, h('p', null, m.bad.say), m.bad.act)
      : h('div.runs', null, h('p', null, runsOn(v.model, o)), h('button.quiet', { type: 'button', 'data-act': 'runs', 'aria-expanded': String(m.open), 'aria-label': t`更换运行引擎`, onclick: () => { v.open = !v.open; c.render(); } }, m.open ? t`完成` : t`更换`)),
    m && !m.open && usesFree(v.model, o) && h('p.small', null, t`部分免费模型会保留你发送的内容，请勿用于处理内部资料。`));
}

function table(v, p, c, m) {
  let group = '', what = '', n = 0;
  const modes = c.options?.modes || [], mode = modes.find(x => x.name === v.mode);
  // The maker may suggest more than the default. Then both stand next to each other, and the default is chosen.
  const more = ['auto', 'full-access'].includes(p.suggested_permission) && p.suggested_permission, why = p.suggested_permission_reason;
  const said = more && { [more]: why ? t`制作者建议：${why}` : t`制作者建议` };
  return [
    mode && h('div.mode-row', null, h('p', null, more || v.modes ? t`权限` : t`权限：${mode.title}。${mode.detail}。`), h('button.quiet', { type: 'button', 'data-act': 'mode', 'aria-expanded': String(!!v.modes), 'aria-label': t`更换权限`, onclick: () => { v.modes = !v.modes; c.render(); } }, v.modes ? t`完成` : more ? t`全部选项` : t`更换`)),
    (v.modes || more) && modeList(v.modes ? modes : modes.filter(x => ['accept-edits', more, v.mode].includes(x.name)), v, 'mode', c.render, said || {}),
    does(v, p, c),
    h('table.rows', null, h('tbody', null, p.rows.map(r => {
      const first = r.group !== group, again = !first && r.what === what;
      group = r.group; what = r.what;
      // What has to be filled in is asked for where it is mentioned.
      const ask = r.kind === 'service' ? service(v, p.services[n++]) : r.kind === 'connection' && m && !m.open && v.model.connection_id === 'new' && connection(v, p.connection);
      return h('tr.' + r.group + (first ? '.top' : '') + (ask ? '.ask' : ''), null, h('th', { scope: 'row' }, first && t(GROUPS[group])), h('td', null, !again && r.what), h('td', null, ask || r.detail));
    })))];
}
// What is in the files, for whoever wants to know before saying yes: one line until it is asked for.
function does(v, p, c) {
  if (!p.abilities.length && !p.unverified) return null;
  return [h('div.mode-row', null, h('p', null, t`居民可执行的操作`, p.unverified && t` · 制作者身份未经验证`), h('button.quiet', { type: 'button', 'data-act': 'does', 'aria-expanded': String(v.does), 'aria-label': t`查看居民可执行的操作`, onclick: () => { v.does = !v.does; c.render(); } }, v.does ? t`收起` : t`查看`)),
    v.does && h('div.does', null, p.unverified && h('p', null, t`请仅在信任发送者时入住。`), !p.abilities.length && h('p', null, t`无`),
      p.abilities.length > 0 && h('table.rows', null, h('tbody', null, p.abilities.map((a, i) => { const first = p.abilities[i - 1]?.what !== a.what; return h('tr' + (first ? '.top' : ''), null, h('th', { scope: 'row' }, first && a.what), h('td', null, a.detail)); }))))];
}
const service = (v, s) => [h('label', null, h('span', null, s.title), text('s' + s.name, v.form.services[s.name], 'base_url', { 'aria-label': t`${s.title} 的地址`, placeholder: t`网址，可稍后填写` })),
  s.needs_key && h('label', null, h('span'), secret('k' + s.name, v.form.services[s.name], 'api_key', t`密钥，仅保存在本机`, { 'aria-label': t`${s.title} 的密钥` }))];
const connection = (v, s) => h('label', null, h('span', null, s.name || s.base_url), secret('ckey', v.model, 'api_key', t`密钥，仅保存在本机`, { required: true, 'aria-label': t`${s.name || s.base_url} 的密钥` }));

function blanks(v, p, c) {
  const f = v.form;
  return h('div.need', null,
    p.blanks.map(b => line(b.label, b.options.length ? pick('b' + b.key, f.blanks[b.key], b.options.map(o => [o, o]), x => { f.blanks[b.key] = x; }) : text('b' + b.key, f.blanks, b.key, { required: b.required, placeholder: b.hint || (b.required ? '' : t`可留空`) }))),
    line(t`成果位置`, path('fd', f, 'dir', { redraw: c.render, title: t`成果位置`, placeholder: t`留空则仅保存在 LivingRoom 中` })));
}
