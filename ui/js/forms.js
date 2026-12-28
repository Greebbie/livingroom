// Small pieces shared by the resident page and the move-in screen.
import { h } from './dom.js';
import { shell } from './shell.js';
import { t } from './i18n.js';

export const small = (...kids) => h('span.small', null, kids);
export const line = (label, ...kids) => h('label.line', null, h('span', null, label), kids);
const titled = (el, title) => { if (title) el.title = title; return el; };

export function pick(keep, value, options, onchange) {
  // Options are [value, text]. The value is in the markup, so a change repaints.
  return h('select', { 'data-keep': keep, 'data-v': value, onchange: ev => onchange(ev.target.value) },
    options.map(([v, name, off]) => h('option', { value: v, selected: v === value, disabled: off }, name)));
}
export function text(keep, o, key, { after, ...more } = {}) { // after: once it is written down
  return h('input', { type: 'text', 'data-keep': keep, value: o[key] ?? '', autocomplete: 'off', spellcheck: 'false', ...more, oninput: ev => { o[key] = ev.target.value; after?.(); } });
}
export const secret = (keep, o, key, placeholder, more) => text(keep, o, key, { type: 'password', placeholder, ...more });

export const toggle = (on, label, onchange, disabled) => h('input', { type: 'checkbox', role: 'switch', checked: on, 'data-on': String(on), 'aria-label': label, disabled, onchange: ev => onchange(ev.target.checked) });

// A path can always be typed. In the desktop app it can also be picked.
export function path(keep, o, key, { redraw, title, file, done, ...more } = {}) {
  const input = text(keep, o, key, more);
  if (!shell.on) return input;
  return h('span.path', null, input, h('button.b2', { type: 'button', 'aria-label': file ? t`选择文件` : t`选择文件夹`, onclick: async ev => {
    ev.preventDefault();
    const p = file ? await shell.pickFile(title) : await shell.pickFolder(input.value, title);
    if (!p) return;
    // The field on screen may be a newer copy of this one.
    const now = document.querySelector(`[data-keep="${CSS.escape(keep)}"]`);
    if (now) now.value = p;
    o[key] = p; redraw?.(); done?.();
  } }, t`选择…`));
}

// ---- permission modes ----
export const modeList = (modes, o, key, redraw, said = {}) => h('div.modes', { role: 'radiogroup', 'aria-label': t`权限` }, modes.map(m =>
  h('label', null, h('input', { type: 'radio', name: 'mode', value: m.name, checked: o[key] === m.name, 'data-on': String(o[key] === m.name), 'data-keep': 'mode' + m.name, onchange: () => { o[key] = m.name; redraw(); } }),
    h('b', null, m.title), h('span', null, m.detail, said[m.name] && h('span.hint', null, said[m.name])))));

// ---- the model editor ----
// How much a model thinks before it answers: the names the CLIs have, in plain words.
const EFFORT = { low: '快速', medium: '标准', high: '细致', xhigh: '深入', max: '最深' };
const effort = e => t(EFFORT[e] || e || '');
export const modelText = (m, short) => [m.executor_title, m.model || !short && t`默认模型`, !short && effort(m.effort), m.connection_name].filter(Boolean).join(' · ');
export const modelDraft = m => ({ executor: m.executor, model: m.model, effort: m.effort, connection_id: m.connection_id || '', name: '', base_url: '', api_key: '', prices: priceRows() });
export const usd = v => '$' + (v > 0 && v < 0.01 ? v.toFixed(4) : v.toFixed(2).replace(/\.00$/, ''));
// What the owner pays per million tokens, by model. Without an entry the built-in list counts.
const PRICE = [['in', '输入'], ['out', '输出'], ['cached', '缓存']];
export const priceRows = (prices = {}) => [...Object.entries(prices).map(([m, p]) => ({ model: m === '*' ? '' : m, in: p.in, out: p.out, cached: p.cached || '' })), { model: '' }];
export function priceForm(keep, o, options, redraw) {
  const known = m => options.prices[m.trim().toLowerCase().split('/').pop()];
  return h('div.prices', null, small(t`单价：美元/百万词元，留空使用内置单价。`), o.prices.map((p, i) => h('span.when', null,
    text(`${keep}pm${i}`, p, 'model', { placeholder: t`模型名称（留空匹配全部）`, 'aria-label': t`模型名称`, list: keep + 'pl', onchange: redraw }),
    PRICE.map(([k, name]) => text(`${keep}p${k}${i}`, p, k, { inputmode: 'decimal', placeholder: `${t(name)} ${known(p.model)?.[k] ?? ''}`, 'aria-label': t`${t(name)}单价` })))),
  h('datalist', { id: keep + 'pl' }, Object.keys(options.prices).map(m => h('option', { value: m }))),
  h('button.quiet', { type: 'button', onclick: () => { o.prices.push({ model: '' }); redraw(); } }, t`+ 模型`));
}
export function priced(o) {
  const prices = {};
  for (const p of o.prices) {
    const v = PRICE.map(([k]) => String(p[k] ?? '').trim());
    if (!v.some(Boolean)) continue;
    if (!v[0] || !v[1] || !v.every(x => +x >= 0)) throw new Error(t`请填写输入和输出单价（美元/百万词元）。`);
    prices[p.model.trim() || '*'] = { in: +v[0], out: +v[1], ...(v[2] && { cached: +v[2] }) };
  }
  return { prices };
}
export function modelBody(d) {
  const b = { executor: d.executor, model: d.model, effort: d.effort, connection_id: d.connection_id };
  if (d.connection_id === 'new') { b.connection_id = ''; b.connection = { name: d.name, base_url: d.base_url, api_key: d.api_key, ...priced(d) }; }
  return b;
}
// What there is to work with on this machine, and one press to get something if
// there is nothing. c: attempt, say, recheck(), signIn(name), install(go)
const mb = n => Math.round(n / 1e6);
const lookAgain = c => h('button.b3', { type: 'button', 'data-act': 'recheck', disabled: c.checking, onclick: c.recheck }, c.checking ? t`正在扫描…` : t`重新扫描`);
// A CLI signs in by itself. In the desktop app one press opens a terminal that
// does it; in a browser the command can be copied.
const signIn = (ex, c) => shell.on ? h('button.b1', { type: 'button', 'data-act': 'signin', onclick: () => c.signIn(ex.name) }, t`登录`)
  : h('button.b3', { type: 'button', 'data-act': 'copylogin', onclick: () => navigator.clipboard.writeText(ex.sign_in).then(() => c.say(t`命令已复制。`), () => c.say(t`浏览器禁止自动复制，请手动复制命令。`)) }, t`复制命令`);
const installing = i => i.state === 'downloading' || i.state === 'checking', cutShort = i => i.state === 'failed' || i.state === 'stopped';
function installer(i, c, ...more) {
  return h('div.btns', null, installing(i) ? [h('progress', { max: i.size, value: String(i.done), 'aria-label': t`下载进度` }), small(i.state === 'checking' ? t`正在校验并解压…` : `${mb(i.done)} / ${mb(i.size)} MB`), i.state === 'downloading' && h('button.quiet', { type: 'button', 'data-act': 'stop', onclick: () => c.install(false) }, t`暂停下载`), i.source && small(t`正在从 ${i.source} 下载`)]
    : [h('button.b1', { type: 'button', 'data-act': 'install', onclick: () => c.install(true) }, i.done ? t`继续下载` : t`安装 opencode（${mb(i.size)} MB）`), cutShort(i) && [small(i.message || t`已暂停（${mb(i.done)} MB）`), ownFile(c)], more]);
}
// The same archive, from somebody who could download it.
function ownFile(c) {
  const file = h('input', { type: 'file', accept: '.zip,.tgz', hidden: true, 'data-keep': 'ownfile', onchange: ev => ev.target.files[0] && c.install(ev.target.files[0]) });
  return [!shell.on && file, h('button.quiet', { type: 'button', 'data-act': 'ownfile', onclick: async () => {
    if (!shell.on) return file.click();
    const p = await shell.pickFile(t`选择 opencode 压缩包`, 'archive'); if (p) c.install({ path: p });
  } }, t`使用已下载的压缩包`)];
}
const nameOf = (d, options) => d.connection_id === 'new' ? d.name.trim() || d.base_url.trim().replace(/^https?:\/\/|\/.*$/g, '') || t`其他服务` : options.connections.find(x => x.id === d.connection_id)?.name;

// The one thing that keeps a resident from working like this, in a sentence, with
// what to do about it; null if there is nothing. k is the prefix of the model form,
// keyElsewhere says that the key is asked for in another place.
export function trouble(d, options, c, k, keyElsewhere) {
  const ex = options.executors.find(e => e.name === d.executor), own = d.connection_id !== '', i = options.install;
  const go = key => h('button.b3', { type: 'button', 'data-act': 'fill', onclick: () => document.querySelector(`[data-keep="${k}${key}"]`)?.focus() }, t`填写`);
  if (!options.executors.some(e => e.available)) return i.offered ? { say: t`本机尚未安装可用的运行引擎，可安装免费的 opencode。`, act: installer(i, c) } : { say: t`本机尚未安装可用的运行引擎，请先安装下列任一引擎。`, act: lookAgain(c) };
  if (!own && ex?.signed_in === 'no' && !ex.free) return { say: ex.sign_in && !shell.on ? [t`${ex.title} 尚未登录。请在终端中运行 `, h('code', null, ex.sign_in), t` 登录。`] : t`${ex.title} 尚未登录。`, act: [ex.sign_in && signIn(ex, c), lookAgain(c)], signIn: true };
  const base = d.connection_id === 'new' ? d.base_url.trim() : options.connections.find(x => x.id === d.connection_id)?.base_url;
  if (own && !d.model.trim() && (base || d.executor === 'opencode')) return { say: t`请填写 ${nameOf(d, options)} 使用的模型。`, act: go('model') };
  if (d.connection_id === 'new' && !d.api_key.trim() && !keyElsewhere) return { say: t`请填写 ${nameOf(d, options)} 的密钥。`, act: go('key') };
  return null;
}
// What it runs on, in one line, for somebody who does not need to know more.
export function runsOn(d, options) {
  const ex = options.executors.find(e => e.name === d.executor), own = d.connection_id !== '', free = usesFree(d, options);
  return [t`由 ${ex?.title || d.executor} 运行`, !free && d.model.trim(), own ? nameOf(d, options) : free ? t`免费模型` : ex?.signed_in === 'yes' ? t`已登录` : t`登录状态未知`].filter(Boolean).join(' · ');
}
export const usesFree = (d, options) => { const ex = options.executors.find(e => e.name === d.executor); return d.connection_id === '' && ex?.signed_in === 'no' && !!ex.free; };

// told: the trouble, if any, already stands above the form.
function readiness(d, options, c, told) {
  const ex = options.executors.find(e => e.name === d.executor), none = !options.executors.some(e => e.available), i = options.install;
  const own = d.connection_id !== '';
  return h('div.ready' + (none ? '.none' : ''), null,
    none && !told && h('p', null, h('b', null, t`本机尚未安装可用的运行引擎。`), i.offered ? t` 可安装 opencode，自带免费模型，无需注册。` : t` 请安装下列任一引擎。`),
    !none && ex && !told?.signIn && h('div.btns', null, h('p' + (ex.available && (own || ex.signed_in !== 'no' || ex.free) ? '.small' : '.why'), null, own ? t`使用自选服务和密钥` : ex.note,
      !own && ex.sign_in && !shell.on && [ex.signed_in === 'no' ? t`。如需登录，请在终端运行：` : t`。如尚未登录，请在终端运行：`, h('code', null, ex.sign_in)]), !own && ex.sign_in && signIn(ex, c), lookAgain(c)),
    !none && ex?.free && !own && ex.signed_in === 'no' && h('p.small', null, t`部分免费模型会保留你发送的内容，请勿用于处理内部资料。`),
    none && told && i.offered && h('div.btns', null, lookAgain(c)),
    !(none && told) && (none && i.offered || installing(i) || cutShort(i)) && installer(i, c, none && lookAgain(c)),
    none && !told && !i.offered && lookAgain(c),
    options.executors.some(e => !e.available && !e.version) && h('details.looked', null, h('summary', null, t`已扫描位置`),
      options.executors.map(e => h('p', null, h('code', null, e.program), ' ', `${e.title} · ${e.available ? e.version : e.note}`)), h('p', null, t`已扫描的文件夹：`, options.looked.join(' · '))));
}
const chosen = e => e.title + (e.available ? (e.version ? ' ' + e.version : '') + (e.signed_in === 'no' && !e.free ? t`（未登录）` : '') : e.version ? t`（版本过旧）` : t`（未安装）`);
export function modelForm(d, options, redraw, k = 'md', c, told) {
  const ex = options.executors.find(e => e.name === d.executor), set = (key, reset) => v => { d[key] = v; reset?.(); redraw(); };
  const put = (key, value) => { d[key] = value; const el = document.querySelector(`[data-keep="${k}${key}"]`); if (el) el.value = value; };
  const live = told !== undefined && { after: redraw }; // what is said above changes with these two
  return h('div.grid', null,
    titled(line(t`运行引擎`, pick(k + 'ex', d.executor, [!ex && [d.executor, t`${d.executor}（已不可用）`, true], ...options.executors.map(e => [e.name, chosen(e), !e.available])].filter(Boolean),
      set('executor', () => { const e = options.executors.find(x => x.name === d.executor); put('model', e.signed_in === 'no' && e.free || ''); d.effort = ''; }))), ex?.path),
    line(t`模型`, text(k + 'model', d, 'model', { list: k + 'models', placeholder: d.executor === 'opencode' ? t`服务商/模型` : t`默认`, ...live }),
      ex?.models.length > 0 && h('datalist', { id: k + 'models' }, ex.models.map(m => h('option', { value: m })))),
    line(t`思考深度`, ex?.efforts.length ? pick(k + 'ef', d.effort, [['', t`默认`], ...ex.efforts.map(e => [e, effort(e)])], set('effort')) : h('span.small', null, t`不可调整`)),
    line(t`连接`, pick(k + 'co', d.connection_id, [['', t`本机登录`], ...options.connections.map(c => [c.id, c.name]), ['new', t`其他服务（使用密钥）…`]], set('connection_id'))),
    readiness(d, options, c, told),
    d.connection_id === 'new' && [
      line(t`服务地址`, text(k + 'url', d, 'base_url', { placeholder: t`https://…（留空使用官方服务）` })),
      line(t`密钥`, secret(k + 'key', d, 'api_key', t`仅保存在本机`, live)),
      line(t`名称`, text(k + 'nm', d, 'name', { placeholder: t`默认使用地址` })), priceForm(k, d, options, redraw)]);
}

// ---- times ----
const p2 = n => String(n).padStart(2, '0');
const WEEK = ['周日', '周一', '周二', '周三', '周四', '周五', '周六'];
function fromCron(cron) {
  const f = (cron || '0 8 * * *').split(' '), one = s => /^\d+$/.test(s), d = { kind: 'cron', time: '08:00', dow: '1', dom: '1', cron, folder: '', match: '' };
  if (f.length !== 5 || !one(f[0]) || !one(f[1]) || f[3] !== '*') return d;
  d.time = `${p2(f[1])}:${p2(f[0])}`;
  if (f[2] === '*' && f[4] === '*') d.kind = 'day';
  else if (f[2] === '*' && (f[4] === '1-5' || f[4] === 'mon-fri')) d.kind = 'work';
  else if (f[2] === '*' && one(f[4])) { d.kind = 'week'; d.dow = String(f[4] % 7); }
  else if (f[4] === '*' && one(f[2])) { d.kind = 'month'; d.dom = f[2]; }
  return d;
}
function toCron(d) {
  const [hh, mm] = d.time.split(':').map(Number), at = `${mm} ${hh}`;
  return { day: `${at} * * *`, work: `${at} * * 1-5`, week: `${at} * * ${d.dow}`, month: `${at} ${d.dom} * *`, cron: d.cron }[d.kind];
}
// The body of either trigger, for the API.
export const triggerOf = d => d.kind === 'folder' ? { on: { folder: d.folder, match: d.match.trim() } } : { cron: toCron(d) };
export const fromTrigger = a => a?.on ? { ...fromCron(), kind: 'folder', folder: a.on.folder, match: a.on.match } : fromCron(a?.cron);
export function whenForm(d, redraw, k) {
  const set = key => v => { d[key] = v; redraw(); };
  return h('span.when', null,
    pick(k + 'kind', d.kind, [['day', t`每天`], ['work', t`工作日`], ['week', t`每周`], ['month', t`每月`], ['cron', t`自定义时间`], ['folder', t`新文件`]], v => { if (v === 'cron') d.cron = d.kind === 'folder' ? '0 8 * * *' : toCron(d); set('kind')(v); }),
    d.kind === 'week' && pick(k + 'dow', d.dow, [1, 2, 3, 4, 5, 6, 0].map(i => [String(i), t(WEEK[i])]), set('dow')),
    d.kind === 'month' && pick(k + 'dom', d.dom, Array.from({ length: 31 }, (_, i) => [String(i + 1), t`${i + 1} 日`]), set('dom')),
    d.kind === 'folder' ? text(k + 'match', d, 'match', { placeholder: t`文件名，如 *.md（留空匹配全部）`, 'aria-label': t`文件名` })
      : d.kind === 'cron' ? text(k + 'cron', d, 'cron', { placeholder: t`分 时 日 月 周，如 0 8 * * 1-5` }) : h('input', { type: 'time', 'data-keep': k + 'time', required: true, value: d.time, oninput: ev => { d.time = ev.target.value; } }));
}
