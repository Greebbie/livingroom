// Element helper, dates in plain words, and a small safe Markdown renderer.
import { t, isEn } from './i18n.js';

export function h(tag, props, ...kids) {
  const [name, ...cls] = tag.split('.'), el = document.createElement(name || 'div');
  if (cls.length) el.className = cls.join(' ');
  for (const [k, v] of Object.entries(props || {})) {
    if (v == null || v === false) continue;
    if (k.startsWith('on')) el.addEventListener(k.slice(2), v);
    else if (k === 'value') el.value = v;
    else if (k === 'checked') el.checked = v;
    else el.setAttribute(k, v === true ? '' : v);
  }
  el.append(...kids.flat(9).filter(k => k != null && k !== false && k !== ''));
  return el;
}

// The browser knows the names of months and weekdays.
const named = (d, o) => new Intl.DateTimeFormat(isEn() ? 'en-US' : 'zh-CN', o).format(d);
const monthDay = d => named(d, { month: isEn() ? 'short' : 'long', day: 'numeric' });
export const month = (d, timeZone) => named(d, { month: 'long', ...(timeZone && { timeZone }) });
const day0 = d => new Date(d.getFullYear(), d.getMonth(), d.getDate());
const dayDiff = (a, b) => Math.round((day0(a) - day0(b)) / 864e5);
export const hm = d => `${d.getHours()}:${String(d.getMinutes()).padStart(2, '0')}`;

export function upcoming(iso, now) {
  const d = new Date(iso), n = dayDiff(d, now);
  if (n === 0) return t`今天 ${hm(d)}`;
  if (n === 1) return d.getHours() < 11 ? t`明早 ${hm(d)}` : t`明天 ${hm(d)}`;
  if (n > 1 && n < 7) return `${named(d, { weekday: 'short' })} ${hm(d)}`;
  return `${monthDay(d)} ${hm(d)}`;
}
// For a time that stands alone, as "tomorrow 8:00" does not in English.
export const first = s => s && s[0].toUpperCase() + s.slice(1);
export function past(iso, now) {
  const d = new Date(iso), n = dayDiff(now, d);
  if (n === 0) return hm(d);
  if (n === 1) return t`昨天 ${hm(d)}`;
  return monthDay(d);
}
export function isoLocal(d) {
  const p = n => String(n).padStart(2, '0'), o = -d.getTimezoneOffset(), a = Math.abs(o);
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())}T${p(d.getHours())}:${p(d.getMinutes())}:00${o < 0 ? '-' : '+'}${p(a / 60 | 0)}:${p(a % 60)}`;
}

const safeUrl = u => /^https?:\/\//i.test(u || '') ? u : null;
export const link = (u, text) => safeUrl(u) ? h('a', { href: u, target: '_blank', rel: 'noopener noreferrer' }, text) : text;

function inline(text) {
  const out = [], re = /\*\*(.+?)\*\*|`([^`]+)`|\[([^\]]+)\]\(([^)\s]+)\)|(https?:\/\/[^\s<>()，。；、]+)|\*([^\s*](?:[^*]*[^\s*])?)\*/g;
  let i = 0, m;
  while ((m = re.exec(text))) {
    out.push(text.slice(i, m.index));
    out.push(m[1] ? h('strong', null, m[1]) : m[2] ? h('code', null, m[2]) : m[3] ? link(m[4], m[3]) : m[5] ? link(m[5], m[5]) : h('em', null, m[6]));
    i = re.lastIndex;
  }
  out.push(text.slice(i));
  return out;
}

export function markdown(src) {
  const root = h('div.doc'), lines = String(src || '').replace(/\r/g, '').split('\n');
  const cells = l => l.trim().replace(/^\||\|$/g, '').split('|').map(c => c.trim());
  const special = /^(#{1,6}\s|[-*+]\s|\d+[.)]\s|>|```|\||(-{3,}|\*{3,})\s*$)/;
  for (let i = 0; i < lines.length;) {
    const l = lines[i]; let m;
    if (!l.trim()) { i++; continue; }
    if (l.startsWith('```')) {
      const code = []; i++;
      while (i < lines.length && !lines[i].startsWith('```')) code.push(lines[i++]);
      i++; root.append(h('pre', null, code.join('\n'))); continue;
    }
    if ((m = l.match(/^(#{1,6})\s+(.*)/))) { root.append(h('h' + Math.min(m[1].length, 3), null, inline(m[2]))); i++; continue; }
    if (/^(-{3,}|\*{3,})\s*$/.test(l)) { root.append(h('hr')); i++; continue; }
    if (l.startsWith('|') && /^\|?[\s:|-]+$/.test(lines[i + 1] || '')) {
      const t = h('table', null, h('tr', null, cells(l).map(c => h('th', null, inline(c))))); i += 2;
      while (i < lines.length && lines[i].startsWith('|')) t.append(h('tr', null, cells(lines[i++]).map(c => h('td', null, inline(c)))));
      root.append(t); continue;
    }
    const item = /^\s*(?:[-*+]|\d+[.)])\s+(.*)/;
    if (item.test(l)) {
      const from = l.match(/^\s*(\d+)/), list = h(from ? 'ol' : 'ul', { start: from && from[1] !== '1' && from[1] });
      while (i < lines.length && (m = lines[i].match(item))) { list.append(h('li', null, inline(m[1]))); i++; }
      root.append(list); continue;
    }
    if (l.startsWith('>')) {
      const q = [];
      while (i < lines.length && lines[i].startsWith('>')) q.push(lines[i++].replace(/^>\s?/, ''));
      root.append(h('blockquote', null, inline(q.join(' ')))); continue;
    }
    const para = [lines[i++]];
    while (i < lines.length && lines[i].trim() && !special.test(lines[i])) para.push(lines[i++]);
    root.append(h('p', null, inline(para.join(' '))));
  }
  return root;
}
