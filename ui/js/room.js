// The room: a window that tells the time, a door, a letterbox and one long shelf of residents.
// Three layers: the far wall, the shelf that pans, and the hall corner that the shelf slides behind.
import { RED, PAPER, CREAM, OCHRE, f2, g, pen, S, F, L, O, dab, box } from './pen.js';
import { resident, figure, LOW } from './animals.js';
import { t } from './i18n.js';
import { motion, works, SHUT } from './motion.js';

export const W = 576;
const HALL = 98, SLOT = 90, FIRST = HALL + 14, TOP = 50; // the wall above TOP belongs to the window's grip
const SIZES = {
  low: { h: 168, y: 136, door: [11, 48, 40, 124], post: [59, 72], win: [494, 11, 62, 27] },
  tall: { h: 324, y: 246, floor: 288, door: [12, 156, 44, 132], post: [61, 184], win: [330, 62, 112, 74] },
};
// Up to four stand apart from each other in the middle of the shelf; from five on it is full.
const layout = n => { const gap = n > 4 ? SLOT : [0, SLOT, 150, 128, 108][n]; return i => n > 4 ? FIRST + i * SLOT : (HALL + W) / 2 - n * gap / 2 + i * gap + (gap - SLOT) / 2; };
const reduced = matchMedia('(prefers-reduced-motion: reduce)');

// ---------- time of day ----------
const PHASES = [[5, 'morning'], [8, 'day'], [17, 'dusk'], [19.5, 'night']];
function phaseAt(date) {
  const h = date.getHours() + date.getMinutes() / 60;
  let p = 'night';
  for (const [from, name] of PHASES) if (h >= from) p = name;
  return p;
}
function msToNextPhase(date) {
  const s = date.getHours() * 3600 + date.getMinutes() * 60 + date.getSeconds();
  const next = PHASES.map(([h]) => h * 3600).find(t => t > s) ?? (24 + 5) * 3600;
  return (next - s) * 1000 + 50;
}
const SKY = { morning: '#bfe0e6', day: '#9fd0e8', dusk: '#f2a97a', night: '#1f2547' };
export const theme = t => t === 'night'
  ? { wall: '#4a4260', floor: '#3a3350', door: '#6f7689', wood: '#8c5b3a', frame: '#8c5b3a', box: '#6f7689', cal: '#cdbfa6', shade: '#f5c86a', rest: '#3f6652', out: '#f5c86a' }
  : { wall: t === 'dusk' ? '#d9b79a' : '#e6d7bd', floor: '#d3c0a1', door: '#c99564', wood: '#c99564', frame: PAPER, box: '#8a8f9c', cal: PAPER, shade: '#f5c86a', rest: '#7fa087', out: PAPER };

// ---------- things ----------
function windowAt([x, y, w, h], t, c) {
  const at = (px, py) => `${x + w * px},${y + h * py}`, cloud = (px, py, k) => F([[0, .1], [.05, -.06], [.14, -.12], [.22, -.04], [.32, .02], [.32, .1]].map(([a, b]) => at(px + a * k, py + b * k)).join(' '), PAPER);
  let s = box(x - 5, y - 5, w + 10, h + 10, c.frame) + box(x, y, w, h, SKY[t], { w: .8 });
  if (t === 'night') s += [[.2, .3], [.7, .22], [.86, .62]].map(([a, b]) => dab(x + w * a, y + h * b, 1.2, 1.2, CREAM)).join('') + F([[2, -7, 1], [-3.5, -5], [-6, 0], [-3.5, 5], [3, 6.5, 1], [-.5, 3], [-1.6, -1]].map(([a, b, c]) => ({ x: x + w * .34 + a, y: y + h * .45 + b, c })), '#f5c86a');
  if (t === 'morning') s += F(`${at(.12, .97)} ${at(.14, .72)} ${at(.25, .56)} ${at(.36, .72)} ${at(.38, .97)}`, '#f5c86a') + cloud(.6, .4, .8);
  if (t === 'day') s += cloud(.58, .42, 1);
  if (t === 'dusk') s += dab(x + w * .74, y + h * .6, Math.min(w, h) * .2, Math.min(w, h) * .2, '#f5c86a') + cloud(.12, .4, .9);
  return s + L(`${x + w / 2},${y - .5} ${x + w / 2 + .4},${y + h / 2} ${x + w / 2},${y + h + .5}`, .9) + box(x - 10, y + h + 5, w + 20, 5, c.frame);
}
const letterbox = ([x, y], c, up) => (up ? L(`${x + 25},${y + 10} ${x + 25.4},${y - 10}`, 1.2) + F(`${x + 26},${y - 10}* ${x + 36},${y - 8.6}* ${x + 35.4},${y - 2}* ${x + 26},${y - 2.6}*`, RED, { j: .6 }) : '')
  + S(`${x},${y + 18}* ${x},${y + 4} ${x + 5},${y - .5} ${x + 20},${y - .5} ${x + 25},${y + 4} ${x + 25},${y + 18}*`, c.box) + L(`${x + 6},${y + 7} ${x + 19},${y + 6.6}`, 1.1);
export function door([x, y, w, h], c, ajar) {
  if (!ajar) return box(x, y, w, h, c.door) + box(x + 8, y + 9, w - 16, h * .32, null, { w: .7 }) + O(x + w - 7, y + h * .56, 2.2, 2.2, OCHRE, { w: .8 });
  // Hinged on the left and standing open into the room: light from outside, and the leaf seen at a slant.
  const e = x + w * .6, d = 6, leaf = (px, py) => { const X = x + (e - x) * px, k = d * px; return `${f2(X)},${f2(y + k + (h - k * 1.6) * py)}*`; };
  return box(x, y, w, h, c.out) + S(`${leaf(0, 0)} ${leaf(1, 0)} ${leaf(1, 1)} ${leaf(0, 1)}`, c.door) + S(`${leaf(.2, .08)} ${leaf(.8, .08)} ${leaf(.8, .4)} ${leaf(.2, .4)}`, null, { w: .7 }) + O(e - 4.4, y + h * .57, 1.8, 2.2, OCHRE, { w: .8 });
}
const calendar = (x, y, c) => { let d = ''; for (let i = 0; i < 3; i++) for (let j = 0; j < 4; j++) d += dab(x + 6 + j * 6.4, y + 16.5 + i * 7, .9, .9, i === 1 && j === 2 ? '#4a5d8f' : '#6f7689'); return g(box(x, y, 31, 38, c.cal) + box(x, y, 31, 9, '#4a5d8f') + d, `rotate(2.2 ${x + 15} ${y})`); };
export const lamp = (x, y, c) => L(`${x},${y} ${x - .6},${y - 10} ${x},${y - 20}`, 1.2) + S(`${x - 6},${y} ${x},${y - 3} ${x + 6},${y}`, c.wood, { w: .9 }) + S(`${x - 5},${y - 30}* ${x + 5},${y - 29.6}* ${x + 10.6},${y - 18}* ${x},${y - 16.8} ${x - 10},${y - 18}*`, c.shade);
const glow = (x, y, h) => F(`${x - 9},${y - 18}* ${x + 9},${y - 18}* ${x + 14.2 + h * 1.2},${y + h}* ${x},${y + h + 1.5} ${x - 14.2 - h * 1.2},${y + h}*`, '#d9b79a', { j: .6 });
const legs = (xs, y0, y1) => xs.map(x => L(`${x},${y0} ${x + .5},${(y0 + y1) / 2} ${x - .3},${y1}`, 1.2)).join('');
const cushion = (x, y, f) => S(`${x - 31},${y - 3} ${x - 27},${y - 8.6} ${x},${y - 7.4} ${x + 27},${y - 8.6} ${x + 31},${y - 3} ${x + 26},${y + .4} ${x - 26},${y + .4}`, f) + L(`${x - 25},${y - 4} ${x - 20},${y - 4.6}`, .7) + L(`${x + 20},${y - 4.6} ${x + 25},${y - 4}`, .7);
const svg = (w, h, s) => `<svg width="${w}" height="${h}" viewBox="0 0 ${w} ${h}" aria-hidden="true">${s}</svg>`;

const ground = (w, z, c) => `<rect width="${w}" height="${z.h}" fill="${c.wall}"/>` + (z.floor ? `<rect y="${z.floor}" width="${w}" height="${z.h - z.floor}" fill="${c.floor}"/>` : '');
function wall(z, t) {
  const c = theme(t); pen(3);
  let s = ground(W, z, c) + windowAt(z.win, t, c);
  if (z.floor) {
    const y = z.floor, x = z.win[0];
    if (t === 'day') s += F(`${x - 6},${y + 6}* ${x + 92},${y + 6}* ${x + 78},${z.h - 6}* ${x - 26},${z.h - 6}*`, c.wall);
    s += L([0, 1, 2, 3, 4].map(i => ({ x: i * W / 4, y: y + (i % 2 ? .4 : -.3) })), 1.1) + L(`150,${y + 19} 230,${y + 18.6} 300,${y + 19}`, .5) + L(`420,${y + 24} 470,${y + 23.6} 540,${y + 24}`, .5);
  }
  return svg(W, z.h, s);
}
function hall(z, t, flag, ajar) {
  const c = theme(t); pen(3);
  return svg(HALL, z.h, ground(HALL, z, c) + (z.floor ? L(`0,${z.floor} 50,${z.floor + .4} ${HALL},${z.floor}`, 1.1) : '') + door(z.door, c, ajar) + letterbox(z.post, c, flag)
    + L([0, .25, .5, .75, 1].map((k, i) => ({ x: HALL - 1 + (i % 2 ? .3 : -.2), y: k * (z.floor || z.h + 2) })), .9));
}
function shelf(z, t, list, end) {
  const c = theme(t), Y = z.y, x0 = HALL + 8, foot = z.floor ? z.floor + 9 : z.h + 1, at = [];
  for (let x = x0 + 22; x < end - 60; x += 206) at.push(x); at.push(end - 22);
  let s = '';
  list.forEach((a, i) => { pen(20 + i); if (a.pose === 'write' && t === 'night') s += glow(a.x + 52, Y - 11, 9); if (a.pose === 'cal') s += calendar(a.x + 31, Y - 66, c); });
  pen(5); s += legs(at, Y + 6, foot) + box(x0, Y, end - x0, 7, c.wood);
  list.forEach((a, i) => { pen(40 + i);
    if (a.pose === 'write') s += legs([a.x + 23, a.x + 56], Y - 8, Y) + box(a.x + 17, Y - 11, 46, 4.2, c.wood) + lamp(a.x + 52, Y - 11, c);
    if (a.pose === 'rest') s += cushion(a.x, Y, a.q.mark % 2 ? '#7b5a80' : c.rest); });
  return s;
}

// ---------- what a resident is doing, from the server's record of it ----------
// First match wins, in the order docs/api.md gives.
function poseOf(r, q) {
  if (r.unread > 0) return ['front', 'dot'];
  if (r.pending > 0) return ['front', 'ring'];
  if (r.run) {
    const step = r.run.step || '';
    if (/看|读|找|查|搜|\b(read|look|search|check)/i.test(step)) return ['read'];
    if (/日程|日历|排期|安排|\b(schedul|calendar)/i.test(step) && !LOW[q.sp]) return ['cal'];
    return ['write'];
  }
  return r.resting ? ['rest'] : ['sit'];
}
const PLACE = { front: 44, sit: 45, read: 42, write: 26, cal: 30, rest: 46 };

// A strip of paper with a drawn edge, for the few words the room ever shows.
export const edge = (w, h, seed) => { pen(seed, 1); return `<svg class="edge" width="${w}" height="${h}" aria-hidden="true">${box(1.5, 1.5, w - 3, h - 3, null, { w: .95 })}</svg>`; };
export function paper(el, text) {
  if (el.dataset.text === text) return;
  el.dataset.text = text; el.textContent = text;
  el.insertAdjacentHTML('beforeend', edge(el.offsetWidth, el.offsetHeight, 11));
}

const el = (tag, cls, parent, props = {}) => { const e = document.createElement(tag); e.className = cls; Object.assign(e, props); parent.append(e); return e; };
const clamp = (v, a, b) => Math.max(a, Math.min(b, v));

export class Room {
  // on: { door(), mail(), open(id), empty() } are clicks; frame(id, motion) hears about every drawing of a working resident.
  constructor(root, clock, on) {
    Object.assign(this, { root, clock, on, size: 'low', list: [], p: 0, max: 0, tick: 0, timer: 0, moved: false, scene: null, looks: new Map() });
    this.stage = el('div', 'stage', root);
    this.back = el('div', 'layer', this.stage);
    this.view = el('div', 'view', this.stage);
    this.shelf = el('div', 'shelf', this.view);
    this.shelf.innerHTML = '<svg aria-hidden="true"><g></g><g></g></svg>';
    [this.still, this.cast] = this.shelf.querySelectorAll('g');
    this.slip = el('div', 'slip', this.shelf, { hidden: true });
    this.front = el('div', 'layer hall', this.stage);
    this.art = el('div', '', this.front);
    this.door = this.spot('door', this.front, () => on.door());
    this.mail = this.spot('mail', this.front, () => on.mail());
    this.tag = el('div', 'slip tag', root, { hidden: true }); this.tag.setAttribute('role', 'tooltip');
    this.spots = new Map();
    this.pan(this.view, () => this.max, TOP);
    this.view.addEventListener('scroll', () => { this.view.scrollLeft = 0; }); // focusing somebody out of sight; p does that
    root.addEventListener('click', ev => { if (this.moved) { this.moved = false; ev.stopPropagation(); } else if (!ev.target.closest('button, .roster')) on.empty(); }, true);
    document.addEventListener('visibilitychange', () => this.wake());
    reduced.addEventListener('change', () => this.wake());
  }

  spot(key, parent, onclick) {
    const b = el('button', 'spot', parent, { type: 'button', onclick }), show = () => this.say(b);
    b.dataset.key = key;
    b.onmouseenter = show; b.onmouseleave = b.onblur = () => this.hush();
    b.onfocus = () => { if (b.matches(':focus-visible')) { const i = this.list.findIndex(a => a.r.id === key); if (i >= 0) this.reveal(i); show(); } };
    return b;
  }

  // ----- words -----
  say(b, x, y) { // under the shelf for a resident, beside the door and the letterbox, or at x, y
    this.said = b;
    const text = b.dataset.tip || b.getAttribute('aria-label'), a = this.list.find(a => a.r.id === b.dataset.key), z = SIZES[this.size];
    this.tag.hidden = false; paper(this.tag, text);
    if (a) { x = a.mid - this.shift() - this.tag.offsetWidth / 2; y = z.y + 9; }
    else if (x === undefined) { x = b.offsetLeft + (b === this.door ? b.offsetWidth + 7 : 4); y = b === this.door ? z.y - 6 : b.offsetTop + b.offsetHeight + 4; }
    this.tag.style.left = Math.round(clamp(x, a ? HALL + 4 : 4, W - 4 - this.tag.offsetWidth)) + 'px';
    this.tag.style.top = y + 'px';
  }
  hush() { this.tag.hidden = true; this.said = null; }

  // ----- one number, p from 0 to 1, moves the shelf and the roster -----
  shift() { return Math.round(this.p * this.max); }
  go(p, smooth) {
    this.p = clamp(p, 0, 1);
    this.root.classList.toggle('smooth', !!smooth);
    this.shelf.style.transform = `translateX(${-this.shift()}px)`;
    this.onmove?.();
    if (this.said && this.list.some(a => a.r.id === this.said.dataset.key)) this.hush();
    if (this.scene && !document.hidden) this.act();
  }
  // The smallest move that shows somebody whole. The roster narrows the range to what shows the entry too.
  reveal(i) {
    const a = this.list[i];
    if (!a) return;
    const range = (from, to, room, max, pad) => max > 0 ? [clamp((to + pad - room) / max, 0, 1), clamp((from - pad) / max, 0, 1)] : [0, 1];
    const s = range(a.left - HALL, a.left + SLOT - HALL, W - HALL, this.max, 4), e = this.entry?.(i, range) || [0, 1];
    const lo = Math.max(s[0], e[0]), hi = Math.min(s[1], e[1]), [from, to] = lo > hi ? s : [lo, hi];
    this.go(clamp(this.p, from, to), true);
  }
  pan(target, max, top = 0) {
    target.addEventListener('wheel', ev => {
      const d = Math.abs(ev.deltaX) > Math.abs(ev.deltaY) ? ev.deltaX : ev.deltaY, m = max() || this.max;
      if (m && d) { ev.preventDefault(); this.go(this.p + d / m); }
    }, { passive: false });
    target.addEventListener('pointerdown', ev => {
      const m = max(), x = ev.clientX, p = this.p;
      this.moved = false;
      if (ev.button || !m || ev.clientY - this.root.getBoundingClientRect().top < top) return;
      this.root.classList.add('panning'); // also tells shell.js not to move the window
      const move = e => { const d = e.clientX - x; if (Math.abs(d) > 4) { this.moved = true; this.root.classList.add('dragging'); } if (this.moved) this.go(p - d / m); };
      const up = () => { for (const [k, f] of [['pointermove', move], ['pointerup', up], ['pointercancel', up]]) removeEventListener(k, f); this.root.classList.remove('panning', 'dragging'); };
      addEventListener('pointermove', move); addEventListener('pointerup', up); addEventListener('pointercancel', up);
    });
  }

  // ----- the scene -----
  resize(size) { if (size !== this.size) { this.size = size; if (this.scene) this.set(this.scene); } }
  get height() { return SIZES[this.size].h; }

  // scene: { residents, flag, doorOpen, selected, mailLabel, label(r) }
  set(scene) {
    this.scene = scene;
    const z = SIZES[this.size], ids = new Set(scene.residents.map(r => r.id)), at = layout(scene.residents.length);
    this.root.style.height = z.h + 'px';
    this.list = scene.residents.map((r, i) => {
      const key = JSON.stringify(r.appearance);
      let l = this.looks.get(r.id);
      if (l?.key !== key) this.looks.set(r.id, l = { key, q: resident(r.appearance) });
      const [pose, mark] = poseOf(r, l.q), left = at(i);
      return { r, q: l.q, pose, mark, left, mid: left + SLOT / 2, x: left + PLACE[pose] + (pose === 'front' || pose === 'sit' ? l.q.seed % 7 - 3 : 0) };
    });
    for (const id of this.looks.keys()) if (!ids.has(id)) this.looks.delete(id);
    this.end = Math.max(W - 12, FIRST + this.list.length * SLOT + 2);
    this.max = this.end - (W - 12);
    if (document.hidden) { this.stale = true; return; } // drawn when somebody looks again
    this.paint();
    this.loop();
  }

  paint() {
    const z = SIZES[this.size], s = this.scene, now = phaseAt(this.clock()), svgEl = this.still.parentNode;
    this.stale = false;
    if (this.phase && this.phase !== now && !reduced.matches) this.dissolve();
    this.phase = now; this.root.dataset.time = now;
    once(this.back, now + z.h, () => wall(z, now));
    once(this.art, [now, z.h, !!s.flag, !!s.doorOpen].join(), () => hall(z, now, s.flag, s.doorOpen));
    once(this.still, [now, z.h, this.end, this.list.map(a => a.pose === 'front' || a.pose === 'sit' || a.pose === 'read' ? '' : a.pose + a.x + a.q.mark)].join(), () => shelf(z, now, this.list, this.end));
    svgEl.setAttribute('width', this.end + 12); svgEl.setAttribute('height', z.h);
    this.view.style.height = z.h + 'px';

    const old = new Map([...this.cast.children].map(n => [n.dataset.id, n]));
    this.list.forEach((a, i) => {
      const key = [this.looks.get(a.r.id).key, a.pose, a.mark].join();
      let n = old.get(a.r.id);
      if (n?.dataset.key !== key) {
        const m = document.createElementNS('http://www.w3.org/2000/svg', 'g');
        m.dataset.id = a.r.id; m.dataset.key = key;
        m.parts = figure(a.q, a.pose, a.mark).map(p => { const e = document.createElementNS('http://www.w3.org/2000/svg', 'g'); m.append(e); return { p, e, at: null, lines: null }; });
        n?.remove(); n = m;
      }
      old.delete(a.r.id);
      if (this.cast.children[i] !== n) this.cast.insertBefore(n, this.cast.children[i] || null);
      attr(n, 'transform', `translate(${a.x},${z.y - (a.pose === 'rest' ? 6 : 0)})`);
      a.node = n;
    });
    for (const n of old.values()) n.remove();

    const place = (b, x, y, w, h, label) => { for (const [k, v] of Object.entries({ left: x, top: y, width: w, height: h })) if (b.style[k] !== v + 'px') b.style[k] = v + 'px'; attr(b, 'aria-label', label); if (this.said === b) this.say(b); };
    const [dx, dy, dw, dh] = z.door, [px, py] = z.post;
    place(this.door, dx - 2, dy - 2, dw + 4, dh, t`居民入住`);
    place(this.mail, px - 3, py - 13, 40, 34, s.mailLabel || t`信箱`);
    const gone = new Map(this.spots);
    for (const a of this.list) {
      let b = this.spots.get(a.r.id);
      if (!b) this.spots.set(a.r.id, b = this.spot(a.r.id, this.shelf, () => this.on.open(a.r.id)));
      gone.delete(a.r.id);
      place(b, a.left + 1, z.y - 86, SLOT - 2, 100, `${a.r.name} · ${s.label(a.r)}`);
    }
    for (const [id, b] of gone) { if (this.said === b) this.hush(); b.remove(); this.spots.delete(id); }

    const on = this.list.find(a => a.r.id === s.selected);
    this.slip.hidden = !on;
    if (on) { paper(this.slip, on.r.name); this.slip.style.left = Math.round(on.mid - this.slip.offsetWidth / 2) + 'px'; this.slip.style.top = z.y + 9 + 'px'; }
    this.go(this.p, this.root.classList.contains('smooth'));
  }

  // One time of day gives way to the next in four steps.
  dissolve() {
    const ghost = this.stage.cloneNode(true);
    ghost.inert = true; ghost.classList.add('ghost');
    ghost.querySelectorAll('[data-key]').forEach(e => e.removeAttribute('data-key'));
    this.stage.after(ghost);
    let k = 4;
    const step = () => { if (!--k) ghost.remove(); else { ghost.style.opacity = k / 4; setTimeout(step, 300); } };
    step();
  }

  // ----- the clock of the drawings: twelve a second while somebody in sight works -----
  wake() {
    if (document.hidden || !this.scene) return;
    if (this.stale || this.phase !== phaseAt(this.clock())) this.paint(); else this.act();
    this.loop();
  }
  loop() {
    clearTimeout(this.phaseTimer);
    if (document.hidden) { clearTimeout(this.timer); clearTimeout(this.blinkTimer); this.timer = this.blinkTimer = 0; return; }
    this.phaseTimer = setTimeout(() => this.wake(), Math.min(msToNextPhase(this.clock()), 15 * 60e3));
    if (!this.blinkTimer) this.rest();
    const step = () => {
      this.timer = 0;
      if (document.hidden || reduced.matches || !this.list.some(a => works(a.pose) && (this.on.frame || this.seen(a)))) return;
      this.tick++; this.act(true); this.timer = setTimeout(step, 1000 / 12);
    };
    if (!this.timer) step();
  }
  // Between two blinks somewhere in the room nothing is drawn at all.
  rest() {
    this.blinkTimer = setTimeout(() => {
      const can = this.list.filter(a => a.node && this.seen(a) && (a.pose === 'sit' || a.pose === 'front')), a = can[Math.random() * can.length | 0];
      let k = 0;
      const step = () => { if (this.list.includes(a)) this.draw(a, { blink: SHUT[k] || 0 }); if (k++ < SHUT.length) this.blinkTimer = setTimeout(step, 1000 / 12); else this.rest(); };
      if (a && !reduced.matches) step(); else this.rest();
    }, 6000 + Math.random() * 9000);
  }
  seen(a) { return a.mid > HALL + this.shift() - SLOT / 2 && a.mid < this.shift() + W + SLOT / 2; }
  // Draws the parts that moved, of those who can be seen.
  act(working) {
    for (const a of this.list) {
      if (!a.node || working && !works(a.pose)) continue;
      const m = motion(a.q, a.pose, reduced.matches ? -1 : this.tick);
      if (m.work !== undefined) this.on.frame?.(a.r.id, m.work);
      if (this.seen(a)) this.draw(a, m);
    }
  }
  draw(a, m) {
    for (const n of a.node.parts) {
      const at = n.p.at(m), key = n.p.key(m);
      if (n.lines !== key) { n.lines = key; n.e.innerHTML = n.p.lines(m); }
      if (n.at !== at) { n.at = at; n.e.setAttribute('transform', at); }
    }
  }
}
const attr = (e, k, v) => { if (e.getAttribute(k) !== v) e.setAttribute(k, v); };
function once(e, key, make) { if (e.drawn !== key) { e.drawn = key; e.innerHTML = make(); } }
