// Message cards and the operation card.
import { h, past, first, link } from './dom.js';
import { t } from './i18n.js';
import { avatar, resident } from './animals.js';

export function face(appearance) {
  const box = document.createElement('template');
  box.innerHTML = avatar(resident(appearance), 26);
  const s = box.content.firstElementChild;
  s.classList.add('face'); s.setAttribute('aria-hidden', 'true');
  s.dataset.look = Object.values(appearance).join(); // so that a new look is a visible change
  return s;
}

const CLASS = { primary: 'button.b1', secondary: 'button.b2', text: 'button.b3' };
const STEPS = [['proposed', '等待确认'], ['confirmed', '已确认'], ['submitting', '提交中'], ['verifying', '核实中'], ['succeeded', '已完成']];

export function progress(op) {
  const at = s => STEPS.findIndex(([k]) => k === s);
  let now = at(op.state), stuck = '';
  if (now < 0) {
    now = Math.max(0, ...op.log.map(l => at(l.state)));
    stuck = { declined: t`未执行`, failed: t`已停止`, needs_human: t`需要处理` }[op.state] || op.state;
  }
  const done = op.state === 'succeeded';
  return h('ol.line5', { 'aria-label': t`进度` }, STEPS.map((x, i) =>
    h('li' + (i < now || (done && i === now) ? '.past' : i === now ? (stuck ? '.stuck' : '.now') : ''),
      i === now ? { 'aria-current': 'step' } : null, i === now ? stuck || t(x[1]) : '')));
}

// The external number is only ever shown from op.result, which the core has read back.
function resultLine(op) {
  const { result, summary } = op, id = result && result.id;
  if (!summary) return id ? link(result.url, id) : null;
  if (!id || !summary.includes(id)) return [summary, id ? [' ', link(result.url, id)] : null];
  const i = summary.indexOf(id);
  return [summary.slice(0, i), link(result.url, id), summary.slice(i + id.length)];
}

function operation(op) {
  const settled = op.state === 'succeeded' || op.state === 'declined';
  return [
    h('div.pvbox', { 'data-scroll': 'pv' + op.id, tabindex: '0' }, h('table.pv', null, h('thead', null, h('tr', null, h('th', null, t`项目`), h('th', null, t`内容`, op.target && h('span', null, t`提交至 `, op.target.replace(/^https?:\/\//, ''))))),
      h('tbody', null, op.preview.map(p => h('tr', null, h('th', { scope: 'row' }, p.label), h('td', null, p.value)))))),
    settled || (op.result && op.summary) || op.state === 'failed' || op.state === 'needs_human'
      ? h('p.result', { role: 'status' }, resultLine(op) || op.reason) : null,
    op.reason && op.summary && !op.summary.includes(op.reason) && h('p.small', null, op.reason),
    op.followups.filter(f => f.reason).map(f => h('p.small', null, t`${f.title}：${f.reason}`)),
  ];
}

// ctx: { now, busy, appearanceOf, act(m, action, text), open(m), talk(m), long(id), more(id) }
// In the mailbox (who) a card is a title, two lines and its buttons. In a conversation it is whole.
export function messageCard(m, ctx, { who = true } = {}) {
  if (m.kind === 'user') return h('p.mine', { 'data-id': m.id }, m.body);
  const op = m.operation, all = m.actions.filter(a => !a.input), buttons = all.filter(a => a.key !== 'auto'), auto = all.find(a => a.key === 'auto'), inputs = m.actions.filter(a => a.input);
  const looks = ctx.appearanceOf(m.resident_id), when = h('span.small.when', null, first(past(m.created_at, ctx.now))), 
    clip = who && m.kind !== 'permission' && !ctx.long(m.id); // what is to be allowed is shown, not hinted at
  const title = m.title || (who ? m.body.split('\n')[0] : ''), body = m.title || !who ? m.body : m.body.split('\n').slice(1).join('\n');
  return h('article.card' + (m.section === 'earlier' && !op ? '.done' : ''), { 'data-id': m.id },
    title && h('div.top', null, who && looks && face(looks),
      who && h('button.who', { onclick: () => ctx.talk(m), title: t`与 ${m.resident_name} 讨论此事` }, m.resident_name),
      h('h2', null, m.delivery ? h('button', { onclick: () => ctx.open(m) }, m.title) : title), when),
    body.trim() && h('div.say-it', null, h('p' + (m.kind === 'permission' ? '.code' : '') + (clip ? '.clip' : ''), clip ? { onclick: () => ctx.more(m.id) } : null, body), !title && when),
    !who && m.delivery?.saved_to && h('p.small.saved', null, t`已保存至 ${m.delivery.saved_to}`),
    op && operation(op),
    (buttons.length > 0 || inputs.length > 0) && h('div.btns', null, buttons.map(a =>
      h(CLASS[a.style] || 'button.b2', { 'data-act': a.key, disabled: ctx.busy.has(m.id), onclick: () => ctx.act(m, a) }, a.label)),
    inputs.map(a => h('form.answer', { onsubmit: ev => {
      ev.preventDefault();
      const text = ev.target.elements.t.value.trim();
      if (text) ctx.act(m, a, text);
    } }, h('input', { type: 'text', name: 't', 'data-keep': m.id + a.key, 'data-loose': '', 'aria-label': a.label, placeholder: m.kind === 'budget' ? t`新上限（美元）` : a.label, autocomplete: 'off' }),
      h('button.b2', { disabled: ctx.busy.has(m.id) }, m.kind === 'budget' ? a.label : t`回复`)))),
    auto && h('button.quiet.auto', { 'data-act': 'auto', disabled: ctx.busy.has(m.id), onclick: () => ctx.act(m, auto) }, auto.label), // changes the setting, so it is no button like the others
    op && op.state !== 'proposed' && op.state !== 'declined' && progress(op),
    m.resolution && !op && h('p.small', null, m.resolution));
}
