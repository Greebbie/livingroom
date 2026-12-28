// One resident: the conversation, and the settings as a dense list edited in place.
import { api } from './api.js';
import { h, upcoming, past, first, hm, month } from './dom.js';
import { t, comma, isEn } from './i18n.js';
import { face, messageCard } from './cards.js';
import { shell } from './shell.js';
import { modeList, small, line, pick, text, secret, toggle, path, modelText, modelDraft, modelBody, modelForm, fromTrigger, triggerOf, whenForm, priceForm, priceRows, priced, usd } from './forms.js';

const RUN = { queued: '排队中', running: '运行中', waiting: '等待回复', done: '已完成', empty: '已结束，未交付成果', failed: '失败', interrupted: '已中断' };
const KIND = { chat: '你的请求', continuation: '继续处理', rerun: '重新运行', trial: '试运行' };

// c: what main.js offers: now, render, run, attempt, say, close, doing, options, cards, leave
export function residentPage(v, r, c) {
  const s = v.detail?.settings;
  return [
    h('div.head', null, face(r.appearance), h('h1', null, r.name),
      h('span.small.grow', { role: 'status' }, r.run && h('i.dot'), r.run ? r.run.step : c.doing({ ...r, limit: '' })),
      h('button.chipbtn', { title: t`更换模型`, onclick: () => { v.tab = 'settings'; open(v, 'model', c, true); } }, h('span', null, modelText(r.model))),
      r.resting ? h('button.quiet', { onclick: () => c.run(() => api.resume(r.id)) }, t`唤醒`) : h('button.quiet', { onclick: () => { v.rest = !v.rest; c.render(); } }, t`休息`),
      s && h('button.quiet', { 'data-act': 'home', onclick: () => shell.on ? native(shell.showFile(s.home), c) : (v.where = !v.where, c.render()) }, t`打开文件夹`),
      h('button.quiet', { onclick: c.close }, t`收起`)),
    v.rest && !r.resting && restLine(v, r, c),
    v.where && s && h('div.notice', null, whereIs(s.home, c)),
    r.limit && h('div.notice', { role: 'status' }, r.limit),
    h('div.tabs', { role: 'tablist' }, [['talk', t`对话`], ['settings', t`设置`]].map(([k, name]) => h('button', { role: 'tab', 'data-act': k, 'aria-selected': String(v.tab === k), onclick: () => { v.tab = k; c.render(); } }, name)),
      h('span.grow'), h('button.quiet', { 'data-act': 'trial', disabled: v.trying, onclick: () => trial(v, r, c) }, t`试运行`)),
    v.tab === 'talk'
      ? h('div.body', { 'data-scroll': 'talk', 'data-stick': '', role: 'tabpanel' }, v.detail && timeline(v.detail, r, c))
      : h('div.body.flush', { 'data-scroll': 'settings', role: 'tabpanel' }, s && settings(v, r, s, c)),
  ];
}
async function trial(v, r, c, automation) {
  if (v.trying) return;
  v.trying = true; v.tab = 'talk'; c.render();
  await c.run(() => api.trial(r.id, automation));
  v.trying = false; c.render();
}
function restLine(v, r, c) {
  const now = c.now(), at = (days, hour) => { const d = new Date(now); d.setDate(d.getDate() + days); d.setHours(hour, 0, 0, 0); return d; };
  const go = d => () => { v.rest = false; c.run(() => api.rest(r.id, d)); };
  return h('div.notice', null, h('span', null, t`休息至`), h('button.quiet', { onclick: go(at(1, 8)) }, t`明早 8:00`),
    h('button.quiet', { onclick: go(at((8 - now.getDay()) % 7 || 7, 8)) }, t`下周一 8:00`), h('button.quiet', { onclick: go(null) }, t`手动唤醒`));
}

// ---- conversation ----
const took = (a, b) => { const s = Math.round((new Date(b) - new Date(a)) / 1000); return s < 60 ? t`${s} 秒` : s < 3600 ? t`${Math.round(s / 60)} 分钟` : t`${(s / 3600).toFixed(1)} 小时`; };
const count = n => new Intl.NumberFormat(isEn() ? 'en-US' : 'zh-CN', { notation: n < 1e4 ? 'standard' : 'compact', useGrouping: isEn(), maximumFractionDigits: 1 }).format(n);
const spent = x => x && (x.usd != null ? (x.estimated ? t`约 ${usd(x.usd)}` : usd(x.usd)) : t`用量 ${count(x.tokens_in + x.tokens_out)}`);
function runLine(u, c) {
  const clock = d => hm(new Date(d)), from = u.started_at || u.created_at, days = past(from, c.now());
  const when = days.includes(':') ? days : `${days} ${clock(from)}`; // older days come without a time
  return h('p.runline' + (['empty', 'failed', 'interrupted'].includes(u.status) ? '.bad' : ''), null,
    [u.ended_at && clock(u.ended_at) !== clock(from) ? `${when}–${clock(u.ended_at)}` : when, u.kind === 'trial' && u.name ? t`试运行：${u.name}` : u.name || t(KIND[u.kind] || u.kind),
      u.ended_at && u.started_at && took(u.started_at, u.ended_at), u.status === 'running' ? u.step || t(RUN.running) : t(RUN[u.status] || u.status), spent(u.cost), u.reason].filter(Boolean).join(' · '));
}
function timeline(d, r, c) {
  const oldest = d.messages.length === 50 ? +new Date(d.messages[49].created_at) : 0;
  const items = [...d.messages.map(m => [+new Date(m.created_at), 0, m]), ...d.runs.map(u => [+new Date(u.ended_at || u.started_at || u.created_at), 1, u]).filter(x => x[0] >= oldest)]
    .sort((a, b) => a[0] - b[0] || a[1] - b[1]);
  if (!items.length) return h('p.small', null, t`暂无对话。`);
  return items.map(([, k, x]) => k ? runLine(x, c) : messageCard(x, c.cards(), { who: false }));
}

// ---- settings ----
// One editor is open at a time. v.ed holds what is being typed in it.
function open(v, key, c, force) {
  const same = v.open === key && !force;
  v.open = same ? null : key; v.sub = null; v.ed = null;
  c.say('');
  if (!same) document.querySelector(`[data-set="${key}"]`)?.scrollIntoView({ block: 'nearest' });
}
function settings(v, r, s, c) {
  // Done with an editor: close it. Lists stay open.
  const save = async (fn, keep) => { if (await c.run(fn)) { v.ed = null; v.sub = null; if (!keep) v.open = null; c.render(); } };
  const row = (key, name, value, body, extra) => [
    h('div.set' + (v.open === key ? '.on' : ''), { 'data-set': key },
      h('button.set-go', { 'data-act': 'set-' + key, 'aria-expanded': String(v.open === key), onclick: () => open(v, key, c) }, h('b', null, name), h('span', null, value)), extra),
    v.open === key && h('div.editor', null, body())];
  const on = l => l.filter(x => x.enabled);
  const next = [r.next && t`下次运行：${upcoming(r.next.at, c.now())}`, r.watching && t`等待“${r.watching}”中的新文件`].filter(Boolean).join(' · ') || (s.automations.length ? t`全部关闭` : '');
  // A file that cannot be read shows on its row; what was read before stays in force.
  const bad = (at, value) => { const f = Object.keys(s.problems).find(p => p.startsWith(at)); return f ? h('strong', null, t`${f}：${s.problems[f]}`) : value; };
  const off = s.skills.find(k => k.problem);
  return [
    row('soul', t`角色设定`, r.purpose || 'SOUL.md', () => fileEditor(v, r, 'SOUL.md', c, save)),
    row('model', t`模型`, noGemini(r, c) ? h('strong', null, noGemini(r, c)) : modelText(r.model), () => modelEditor(v, r, s, c, save)),
    row('permission', t`权限`, `${s.permission.title} · ${s.permission.detail}`, () => permission(v, r, s, c, save)),
    row('budget', t`预算`, budgetText(s.budget), () => budget(v, r, s, c, save)),
    allowance(s.allowance, c.now()),
    row('skills', t`技能`, off ? h('strong', null, t`${off.name}：${off.problem}`) : s.skills.length ? `${on(s.skills).length}/${s.skills.length} · ${comma(s.skills.map(x => x.name))}` : t`无`, () => skills(v, r, s, c, save)),
    row('memory', t`记忆`, s.memory.facts ? t`${s.memory.facts} 条 · ${s.memory.latest}` : s.memory.files.length ? t`${s.memory.files.length} 个文件` : t`暂无`, () => memory(v, r, s, c, save)),
    row('automations', t`日程`, bad('automations.json', [s.automations.length ? `${on(s.automations).length}/${s.automations.length}` : t`无`, next].filter(Boolean).join(' · ')), () => automations(v, r, s, c, save)),
    row('tools', t`工具`, bad('tools.json', s.tools.length ? `${on(s.tools).length}/${s.tools.length} · ${comma(s.tools.map(x => x.name))}` : t`无`), () => tools(v, r, s, c, save)),
    (s.actions.length > 0 || s.services.length > 0 || bad('actions/')) && row('actions', t`外部操作`, bad('actions/', comma(s.actions.map(x => x.title))), () => actions(v, r, s, c, save)),
    row('dir', t`成果位置`, s.delivery_dir || t`仅保存在 LivingRoom 中`, () => {
      v.ed ||= { dir: s.delivery_dir };
      return form(() => save(() => api.edit(r.id, { delivery_dir: v.ed.dir })), v, c, line(t`文件夹`, path('dir', v.ed, 'dir', { redraw: c.render, title: t`成果位置`, placeholder: t`留空则仅保存在 LivingRoom 中` })));
    }),
    row('notify', t`通知`, comma(NOTICES.filter(([k]) => s.notifications[k]).map(x => t(x[1]))) || t`全部关闭`, () => [NOTICES.map(([k, name, more]) =>
      h('div.item', { 'data-id': k }, toggle(s.notifications[k], t(name), x => c.run(() => api.edit(r.id, { notifications: { [k]: x } }))), h('span.main', null, h('b', null, t(name)), h('span', null, t(more))))),
    !shell.on && small(t`仅在桌面应用中可用`)]),
    row('look', t`形象`, [face(r.appearance), [r.name, r.role].filter(Boolean).join(' · ')], () => {
      v.ed ||= { name: r.name, role: r.role };
      return form(() => save(() => api.edit(r.id, { name: v.ed.name, role: v.ed.role })), v, c, line(t`名称`, text('nm', v.ed, 'name', { maxlength: 40 })),
        line(t`岗位`, text('rl', v.ed, 'role', { maxlength: 40, placeholder: t`留空则显示用途` })));
    }, h('button.quiet', { 'data-act': 'look', onclick: () => c.run(() => api.look(r.id)) }, t`更换形象`)),
    row('leave', t`导出 / 搬离`, '', () => [exporting(v, r, c), h('div.apart', null, h('p', null, t`将删除日程、记忆和对话。成果位置中的文件不受影响。`),
      h('div.btns', null, h('button.b2', { onclick: () => c.leave(r, true) }, t`搬离并保留成果`), h('button.b2', { onclick: () => c.leave(r, false) }, t`搬离并删除成果`)))]),
  ];
}
const cancel = (v, c, sub) => h('button.quiet', { type: 'button', onclick: () => { v.ed = null; if (sub) v.sub = null; else v.open = null; c.render(); } }, t`取消`);
const form = (submit, v, c, ...kids) => h('form', { onsubmit: ev => { ev.preventDefault(); submit(); } }, kids, h('div.btns', null, h('button.b1', null, t`保存`), cancel(v, c)));

const NOTICES = [['needs_permission', '需要批准', '包括提问、外部操作和预算提醒'], ['task_complete', '运行完成', ''], ['could_not_finish', '运行失败', '']];
function permission(v, r, s, c, save) {
  const p = s.permission, d = v.ed ||= { mode: p.mode };
  return h('form', { onsubmit: ev => { ev.preventDefault(); save(() => api.edit(r.id, { permission: d.mode })); } },
    modeList(p.modes, d, 'mode', c.render),
    h('div.btns', null, h('button.b1', null, t`保存`), cancel(v, c), small(t`外部操作始终需要确认。`)));
}

const budgetText = b => [(b.estimated ? t`约 ${usd(b.used)}` : usd(b.used)) + (b.cap != null ? ` / ${usd(b.cap)}` : t` · 未设上限`), b.tokens_in + b.tokens_out > 0 && t`用量 ${count(b.tokens_in + b.tokens_out)}`, b.full && t`已用完，暂停运行`].filter(Boolean).join(' · ');
function budget(v, r, s, c, save) {
  const b = s.budget, d = v.ed ||= { cap: b.cap ?? '' }, at = new Date(b.resets_at);
  return form(() => String(d.cap).trim() && !(+d.cap > 0) ? c.say(t`请输入大于 0 的金额，单位为美元。`) : save(() => api.edit(r.id, { budget: +d.cap || 0 })), v, c,
    line(t`每月上限`, h('span.when', null, text('bg', d, 'cap', { inputmode: 'decimal', placeholder: t`美元，留空则不设上限` }))),
    small(t`${month(at, b.timezone !== 'Local' && b.timezone)} 1 日重置。“约”为估算值，订阅登录同样计入上限。`, b.unpriced > 0 && t`有 ${b.unpriced} 次运行因模型单价未知而未计入，可在“模型”的连接中填写单价。`));
}

// How much of the subscription is used, as the CLI says. Nothing to edit, so no button.
const span = m => m === 10080 ? t`一周` : m && m % 1440 === 0 ? t`${m / 1440} 天` : m && m % 60 === 0 ? t`${m / 60} 小时` : t`订阅`;
function allowance(a, now) {
  const said = (a?.windows || []).filter(w => w.used != null || w.reached);
  if (!said.length) return null;
  const again = w => w.resets_at && t`${past(w.resets_at, now).includes(':') ? hm(new Date(w.resets_at)) : upcoming(w.resets_at, now)} 重置`, much = w => w.used != null ? `${w.used}%` : t`已用完`;
  const first = said.filter(w => w.resets_at).sort((x, y) => new Date(x.resets_at) - new Date(y.resets_at))[0];
  return h('div.set', { 'data-set': 'allowance', title: said.map(w => [`${span(w.minutes)} ${much(w)}`, again(w)].filter(Boolean).join(comma(['', '']))).join('\n') }, h('span.set-go', null, h('b', null, t`订阅额度`), h('span', null, a.title,
    said.map(w => [` · ${span(w.minutes)} `, w.used != null && h('progress', { max: 100, value: String(w.used), 'aria-hidden': 'true' }), much(w)]), first && ` · ${again(first)}`, t` · 截至 ${past(a.as_of, now)}`)));
}

// ---- files ----
// Every part of a resident that is a file can be edited here as plain text, or
// anywhere else: in the desktop app one click away, in a browser by its path.
const native = async (answer, c) => { const wrong = await answer; if (wrong) c.say(wrong); };
const whereIs = (p, c) => [h('span.where', null, p), h('button.quiet', { type: 'button', 'data-act': 'copy', onclick: () => navigator.clipboard.writeText(p).then(() => c.say(t`路径已复制。`), () => c.say(t`浏览器不允许复制，请手动选中路径并复制。`)) }, t`复制路径`)];
function fileLinks(s, name, c) {
  const sep = s.home.includes('\\') ? '\\' : '/', p = [s.home, ...name.split('/')].join(sep);
  return shell.on ? [h('span.grow'), h('button.quiet', { type: 'button', 'data-act': 'open', onclick: () => native(shell.openFile(p), c) }, t`打开文件`), h('button.quiet', { type: 'button', 'data-act': 'show', onclick: () => native(shell.showFile(p), c) }, t`在文件夹中显示`)] : whereIs(p, c);
}
// Loaded when opened and saved against the version that was read.
function fileEditor(v, r, name, c, save, keep) {
  const s = v.detail.settings;
  if (v.ed?.path !== name) {
    const ed = v.ed = { path: name };
    c.attempt(() => api.file(r.id, name)).then(f => { if (f && v.ed === ed) { Object.assign(ed, f, { was: f.text }); c.render(); } });
  }
  if (v.ed.text === undefined) return h('div.btns', null, small(t`正在读取 `, name), fileLinks(s, name, c));
  const bad = s.problems[name], why = bad ? t`${bad}。修正之前，将继续使用上一个有效版本。` : s.skills.find(k => name === `skills/${k.name}/SKILL.md`)?.problem;
  return h('form', { onsubmit: ev => { ev.preventDefault(); save(() => api.saveFile(r.id, { path: name, text: v.ed.text, version: v.ed.version }), keep); } },
    why && h('p.why', { role: 'status' }, why),
    h('textarea.file', { 'data-keep': 'f' + name, 'aria-label': name, 'data-v': v.ed.version, spellcheck: 'false', value: v.ed.text, oninput: ev => { v.ed.text = ev.target.value; } }),
    h('div.btns', null, h('button.b1', null, t`保存`), cancel(v, c, keep), shell.on && small(name), fileLinks(s, name, c)));
}
// The open file again, unless something has been typed into it here.
export async function reread(v) {
  const ed = v.ed;
  if (ed?.was === undefined || ed.text !== ed.was) return;
  const f = await api.file(v.id, ed.path).catch(() => null);
  if (f && v.ed === ed && ed.text === ed.was) Object.assign(ed, f, { was: f.text });
}
// Below a list that is a file: the way to the file itself.
const asFile = (v, s, name, c, ...more) => h('div.btns', null, more, h('button.quiet', { type: 'button', 'data-act': 'text', onclick: () => { v.sub = name; v.ed = null; c.render(); } }, t`编辑 `, name), fileLinks(s, name, c));

// Somebody who ran on the Gemini CLI, on a computer that has it no more. Switching is up to the owner.
const successor = c => c.options.executors.find(e => e.name === 'antigravity' && e.available);
const noGemini = (r, c) => r.model.executor === 'gemini' && c.options && !c.options.executors.some(e => e.name === 'gemini') &&
  (successor(c) ? t`本机已找不到 Gemini CLI，Google 已用 Antigravity 取代它。` : t`本机已找不到 Gemini CLI，请选择其他运行引擎。`);
function modelEditor(v, r, s, c, save) {
  if (!c.options) return small(t`正在读取…`);
  const d = v.ed ||= modelDraft(r.model), used = c.options.connections.find(x => x.id === d.connection_id);
  const e = v.conn?.id === used?.id && used ? v.conn : null;
  const ex = c.options.executors.find(x => x.name === d.executor);
  return h('form', { onsubmit: ev => { ev.preventDefault(); save(() => api.edit(r.id, { model: modelBody(d) })); } },
    noGemini(r, c) && successor(c) && h('div.btns', null, h('button.b2', { type: 'button', 'data-act': 'successor', onclick: () => save(() => api.edit(r.id, { model: { executor: 'antigravity', model: '', effort: '', connection_id: '' } })) }, t`切换至 Antigravity`)),
    modelForm(d, c.options, c.render, 'md', c),
    used && !e && h('p.small', null, used.base_url || t`官方服务`, t` · ${used.used_by} 位居民正在使用 `, h('button.quiet', { type: 'button', onclick: () => { v.conn = { id: used.id, name: used.name, base_url: used.base_url, api_key: '', prices: priceRows(used.prices) }; c.render(); } }, t`编辑连接`),
      !used.used_by && [' ', h('button.quiet', { type: 'button', onclick: () => { d.connection_id = ''; c.run(() => api.dropConnection(used.id)); } }, t`删除连接`)]),
    e && h('div.grid.sub', null, line(t`服务地址`, text('curl', e, 'base_url')), line(t`密钥`, secret('ckey', e, 'api_key', t`地址不变时可留空`)), line(t`名称`, text('cnm', e, 'name')), priceForm('c', e, c.options, c.render),
      h('div.btns', null, h('button.b2', { type: 'button', onclick: async () => { if (await c.run(() => api.saveConnection(e.id, { name: e.name, base_url: e.base_url, api_key: e.api_key, ...priced(e) }))) { v.conn = null; c.render(); } } }, t`保存连接`),
        h('button.quiet', { type: 'button', onclick: () => { v.conn = null; c.render(); } }, t`取消`))),
    h('div.btns', null, h('button.b1', null, t`保存`), cancel(v, c)));
}

function skills(v, r, s, c, save) {
  const add = async (body) => {
    const x = await c.run(() => api.addSkills(r.id, body));
    if (x) { v.ed = null; v.sub = null; c.say(x.skipped.length ? t`已添加：${comma(x.added)}；未添加：${comma(x.skipped)}` : t`已添加：${comma(x.added)}`); }
  };
  const zip = h('input', { type: 'file', accept: '.zip', hidden: true, onchange: ev => ev.target.files[0] && add(ev.target.files[0]) });
  return [
    s.skills.map(k => [h('div.item', { 'data-id': k.name }, toggle(k.enabled, k.name, x => c.run(() => api.skill(r.id, k.name, x))),
      h('button.main', { 'data-act': 'see', title: k.description, onclick: () => { v.sub = v.sub === k.name ? null : k.name; v.ed = null; c.render(); } }, h('b', null, k.name), k.problem ? h('strong', null, k.problem) : h('span', null, k.description)),
      h('button.quiet', { 'data-act': 'del', onclick: () => c.run(() => api.dropSkill(r.id, k.name)) }, t`删除`)),
    v.sub === k.name && fileEditor(v, r, `skills/${k.name}/SKILL.md`, c, save, true)]),
    v.sub === '+' ? h('form.item', { onsubmit: ev => { ev.preventDefault(); add({ path: v.ed.path }); } }, path('skp', v.ed ||= { path: '' }, 'path', { redraw: c.render, title: t`选择包含 SKILL.md 的文件夹`, placeholder: t`包含 SKILL.md 的文件夹的完整路径` }), h('button.b2', null, t`添加`), cancel(v, c, true))
      : h('div.btns', null, zip, h('button.quiet', { onclick: async () => {
        if (!shell.on) return zip.click();
        const p = await shell.pickFile(t`选择技能 zip 文件`); if (p) add({ path: p });
      } }, '+ zip'), h('button.quiet', { onclick: () => { v.sub = '+'; v.ed = { path: '' }; c.render(); } }, t`+ 文件夹`))];
}
function memory(v, r, s, c, save) {
  const files = s.memory.files.map(f => f.path);
  if (!files.includes('MEMORY.md')) files.unshift('MEMORY.md');
  const cur = v.sub || 'MEMORY.md', show = p => p.replace(/^memory\//, '').replace(/\.md$/, '');
  if (cur !== '+' && !files.includes(cur)) files.push(cur);
  return [
    h('div.files', null, files.map(p => h('button' + (p === cur ? '.on' : ''), { 'data-act': p, onclick: () => { v.sub = p; v.ed = null; c.render(); } }, p === 'MEMORY.md' ? p : show(p))),
      h('button', { onclick: () => { v.sub = '+'; v.ed = { name: '' }; c.render(); } }, t`+ 主题`)),
    cur === '+' ? h('form.item', { onsubmit: ev => { ev.preventDefault(); const n = v.ed.name.trim().replace(/[\\/:*?"<>|]/g, '-').replace(/\.md$/, ''); if (n) { v.sub = `memory/${n}.md`; v.ed = { path: v.sub, text: '', version: '' }; c.render(); } } },
      text('mnew', v.ed, 'name', { placeholder: t`主题名称` }), h('button.b2', null, t`创建`), cancel(v, c, true))
      : fileEditor(v, r, cur, c, save, true)];
}

const TODAY = (a, c) => {
  const at = a.today.at ? upcoming(a.today.at, c.now()) : '';
  if (!a.enabled) return t`已关闭`;
  return { pending: first(at), postponed: t`推迟至 ${at}`, skipped: t`今天跳过`, missed: t`今天未运行`, budget: t`预算用完，未运行`, watching: t`等待中`, no_folder: t`找不到文件夹`, fired: a.next_at ? t`下次运行：${upcoming(a.next_at, c.now())}` : t`今天已运行`, none: a.next_at ? t`下次运行：${upcoming(a.next_at, c.now())}` : '' }[a.today.status];
};
const draftOf = a => ({ id: a?.id || '+', name: a?.name || '', prompt: a?.prompt || '', timezone: a?.timezone || '', missed: a?.missed || 'catch_up', when: fromTrigger(a) });
function automations(v, r, s, c, save) {
  const edit = a => { v.sub = v.sub === (a?.id || '+') ? null : a?.id || '+'; v.ed = v.sub && draftOf(a); c.render(); };
  if (v.sub === 'automations.json' || s.problems['automations.json']) return fileEditor(v, r, 'automations.json', c, save, v.sub === 'automations.json');
  return [
    s.automations.map(a => [h('div.item', { 'data-id': a.id }, toggle(a.enabled, a.name, x => c.run(() => api.automation(a.id, { enabled: x }))),
      h('button.main', { 'data-act': 'edit', onclick: () => edit(a) }, h('b', null, a.name), h('span', null, a.when_text, a.timezone && ` ${a.timezone}`)), small(TODAY(a, c))),
    v.sub === a.id && automationForm(v, r, a, c, save)]),
    v.sub === '+' ? automationForm(v, r, null, c, save) : asFile(v, s, 'automations.json', c, h('button.quiet', { onclick: () => edit(null) }, t`+ 日程`))];
}
function automationForm(v, r, a, c, save) {
  const d = v.ed, k = 'a' + d.id, can = a?.enabled && ['pending', 'postponed'].includes(a.today.status);
  const body = () => ({ name: d.name, prompt: d.prompt, timezone: d.timezone, missed: d.missed, ...triggerOf(d.when) });
  return h('form.sub', { onsubmit: ev => { ev.preventDefault(); save(() => a ? api.automation(a.id, body()) : api.addAutomation(r.id, body()), true); } },
    can && h('div.btns.today', null, small(t`仅今天`), h('button.quiet', { type: 'button', onclick: () => save(() => api.today(a.id, { action: 'skip' }), true) }, t`跳过`),
      h('span.when', null, h('input', { type: 'time', 'data-keep': k + 'late', 'aria-label': t`推迟至`, value: d.late ??= hm(new Date(+c.now() + 3600e3)).padStart(5, '0'), oninput: ev => { d.late = ev.target.value; } })),
      h('button.quiet', { type: 'button', onclick: () => save(() => api.today(a.id, { action: 'postpone', at: d.late }), true) }, t`推迟`)),
    h('div.grid', null, line(t`名称`, text(k + 'n', d, 'name', { required: true })), line(t`触发方式`, whenForm(d.when, c.render, k)),
      d.when.kind === 'folder' ? h('div.wide', null, line(t`监视文件夹`, path(k + 'f', d.when, 'folder', { redraw: c.render, title: t`选择要监视的文件夹`, required: true, placeholder: t`完整路径，不存在时自动创建` }),
        shell.on && a?.on && h('button.quiet', { type: 'button', 'data-act': 'folder', onclick: () => native(shell.showFile(a.on.folder), c) }, t`打开`)), small(t`开启日程前已有的文件不计入。`))
        : [line(t`时区`, text(k + 'z', d, 'timezone', { placeholder: t`跟随系统` })), line(t`错过时`, pick(k + 'm', d.missed, [['catch_up', t`稍后补运行`], ['skip', t`跳过`]], x => { d.missed = x; }))]),
    h('textarea', { 'data-keep': k + 'p', 'aria-label': t`任务内容`, placeholder: t`任务内容`, required: true, value: d.prompt, oninput: ev => { d.prompt = ev.target.value; } }),
    h('div.btns', null, h('button.b1', null, t`保存`), cancel(v, c, true), a && [h('span.grow'),
      h('button.quiet', { type: 'button', onclick: () => trial(v, r, c, a.id) }, t`试运行`), h('button.quiet', { type: 'button', onclick: () => save(() => api.dropAutomation(a.id), true) }, t`删除`)]));
}

// A command line is typed as one line; quotes keep words together.
const split = s => (s.match(/"[^"]*"|'[^']*'|\S+/g) || []).map(w => w.replace(/^(["'])(.*)\1$/, '$2'));
const join = l => l.map(w => /\s/.test(w) ? `"${w}"` : w).join(' ');
function tools(v, r, s, c, save) {
  const body = (tool, more) => ({ url: tool.url, command: tool.command, args: tool.args, keys: tool.keys.map(k => k.name), enabled: tool.enabled, ...more });
  const edit = tool => { v.sub = v.sub === (tool?.name || '+') ? null : tool?.name || '+'; v.ed = v.sub && { name: tool?.name || '', where: tool ? tool.url || join([tool.command, ...tool.args]) : '', keys: (tool?.keys || []).map(k => k.name).join(' '), values: {}, enabled: tool?.enabled ?? true }; c.render(); };
  const lacks = tool => tool.keys.filter(k => !k.set).map(k => k.name);
  if (v.sub === 'tools.json' || s.problems['tools.json']) return fileEditor(v, r, 'tools.json', c, save, v.sub === 'tools.json');
  return [
    s.tools.map(tool => [h('div.item', { 'data-id': tool.name }, toggle(tool.enabled, tool.name, x => { if (x && lacks(tool).length) { v.sub = null; edit(tool); v.ed.enabled = true; c.render(); } else c.run(() => api.tool(r.id, tool.name, body(tool, { enabled: x }))); }),
      h('button.main', { 'data-act': 'edit', onclick: () => edit(tool) }, h('b', null, tool.name), h('span', null, tool.url || join([tool.command, ...tool.args]))), small(lacks(tool).length ? t`缺少 ${comma(lacks(tool))}` : tool.enabled ? t`已开启` : t`已关闭`)),
    v.sub === tool.name && toolForm(v, r, tool, c, save)]),
    v.sub === '+' ? toolForm(v, r, null, c, save) : asFile(v, s, 'tools.json', c, h('button.quiet', { onclick: () => edit(null) }, t`+ 工具`))];
}
function toolForm(v, r, tool, c, save) {
  const d = v.ed, keys = d.keys.split(/[\s,，、]+/).filter(Boolean);
  return h('form.sub', { onsubmit: ev => {
    ev.preventDefault();
    const http = /^https?:\/\//i.test(d.where.trim()), [command = '', ...args] = http ? [] : split(d.where);
    save(() => api.tool(r.id, tool ? tool.name : d.name.trim(), { url: http ? d.where.trim() : '', command, args, keys, enabled: d.enabled,
      values: Object.fromEntries(keys.filter(k => d.values[k]).map(k => [k, d.values[k]])) }), true);
  } }, !tool && line(t`名称`, text('tn', d, 'name', { required: true, placeholder: t`英文名称，例如 notion` })), !tool && small(t`地址或命令以及密钥由工具的提供方给出。`),
    line(t`地址或命令`, text('tw', d, 'where', { required: true, placeholder: t`https://… 或 npx -y some-mcp` })),
    line(t`所需密钥`, text('tk', d, 'keys', { placeholder: t`Authorization 或 API_KEY，以空格分隔，可留空`, onchange: c.render })),
    keys.map(k => line(k, secret('tv' + k, d.values, k, tool?.keys.find(x => x.name === k)?.set ? t`已保存，留空则保持不变` : t`仅保存在本机`))),
    h('div.btns', null, h('button.b1', null, d.enabled ? t`保存并开启` : t`保存`), cancel(v, c, true), tool && [h('span.grow'), h('button.quiet', { type: 'button', onclick: () => save(() => api.dropTool(r.id, tool.name), true) }, t`删除`)]));
}

function actions(v, r, s, c, save) {
  const file = a => `actions/${a.name}.json`, known = s.actions.map(file);
  const lost = Object.keys(s.problems).filter(p => p.startsWith('actions/') && !known.includes(p)).map(p => ({ name: p.slice(8, -5), title: p.slice(8) }));
  return [
    [...s.actions, ...lost].map(a => [h('div.item', { 'data-id': a.name }, h('button.main', { 'data-act': 'see', onclick: () => { v.sub = v.sub === file(a) ? null : file(a); v.ed = null; c.render(); } }, h('b', null, a.title),
      s.problems[file(a)] ? h('strong', null, s.problems[file(a)]) : h('span', null, a.last ? `${past(a.last.at, c.now())} · ${a.last.summary || t`等待确认`}` : t`尚未使用`))),
    v.sub === file(a) && fileEditor(v, r, file(a), c, save, true)]),
    s.services.map(x => [h('div.item', { 'data-id': 'svc' + x.name }, h('button.main', { 'data-act': 'svc', onclick: () => { const on = v.sub !== 'svc' + x.name; v.sub = on ? 'svc' + x.name : null; v.ed = on ? { base_url: x.base_url, api_key: '' } : null; c.render(); } }, h('b', null, x.title), h('span', null, x.base_url || t`未填写地址`)), small(x.has_key ? t`密钥已保存` : t`无密钥`)),
      v.sub === 'svc' + x.name && h('form.sub', { onsubmit: ev => { ev.preventDefault(); save(() => api.edit(r.id, { services: { [x.name]: { base_url: v.ed.base_url, api_key: v.ed.api_key } } }), true); } },
        line(t`地址`, text('su' + x.name, v.ed, 'base_url')), line(t`密钥`, secret('sk' + x.name, v.ed, 'api_key', x.has_key ? t`已保存，更换地址后需重新填写` : t`没有时可留空`)), h('div.btns', null, h('button.b1', null, t`保存`), cancel(v, c, true)))])];
}

function exporting(v, r, c) {
  const d = v.ed ||= { kind: 'resident', memory: false, dir: c.options?.documents || '' };
  return [
    h('div.btns', null, pick('xk', d.kind, [['resident', t`.resident 文件`], ['folder', t`${r.name}-export 文件夹（供 Orca 导入）`]], x => { d.kind = x; c.render(); }),
      h('label.check', null, h('input', { type: 'checkbox', checked: d.memory, 'data-on': String(d.memory), onchange: ev => { d.memory = ev.target.checked; c.render(); } }), t`包含记忆`), small(t`不含密钥、对话和成果`)),
    d.kind === 'folder' && line(t`导出位置`, path('xd', d, 'dir', { redraw: c.render, title: t`选择导出位置` })),
    h('div.btns', null, d.kind === 'folder'
      ? h('button.b1', { onclick: async () => { const x = await c.run(() => api.exportFolder(r.id, { dir: d.dir, memory: d.memory })); if (x) c.say(t`已导出至 ${x.path}`); } }, t`导出`)
      : h('a.b1', { href: api.exportUrl(r.id, d.memory), download: `${r.name}.resident` }, t`导出`), cancel(v, c))];
}
