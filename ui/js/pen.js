// The pen. Every line in the room is drawn with it: shapes are point lists ("x,y x,y*", * = corner)
// with a seeded wobble, a line that is heavier underneath and lighter inside, and a colour plate
// that sits a hair off the line. The same seed always gives the same drawing.
export const INK = '#221c2b', RED = '#e2513a', CREAM = '#efe3cc', PAPER = '#f4ecdc', PEACH = '#f2a97a', OCHRE = '#c9963e';
export const f2 = n => Math.round(n * 100) / 100;
export const g = (s, t) => `<g transform="${t}">${s}</g>`;
export const rng = a => () => { a = (a + 0x6d2b79f5) >>> 0; let t = a; t = Math.imul(t ^ t >>> 15, t | 1); t ^= t + Math.imul(t ^ t >>> 7, t | 61); return ((t ^ t >>> 14) >>> 0) / 4294967296; };

// ---------- the pen ----------
let W = 1.3, seedNow = 1, call = 0, plate = [.6, .45];
export const pen = (seed, w = 1.3) => { seedNow = seed; call = 0; W = w; const r = rng(seed * 77 + 5); plate = [.35 + r() * .5, .2 + r() * .5]; };
// Every moving part starts its lines from its own number, so drawing one again never changes another.
export const from = n => { call = n; };
// Draws something that changes shape but always uses up n lines.
export const hold = (n, fn) => { const c = call, s = fn(); call = c + n; return s; };
const P = s => typeof s !== 'string' ? s : s.trim().split(/\s+/).map(t => { const c = t.endsWith('*'), [x, y] = t.replace('*', '').split(','); return { x: +x, y: +y, c }; });
function curve(p, closed) {
  const n = p.length, out = [], N = closed ? n : n - 1;
  const tan = (i, a, b) => { const q = p[i]; if (q.c || (!closed && (i === 0 || i === n - 1))) return [(b.x - a.x), (b.y - a.y)]; const u = p[(i - 1 + n) % n], v = p[(i + 1) % n], l = Math.hypot(v.x - u.x, v.y - u.y) || 1, L = Math.hypot(b.x - a.x, b.y - a.y); return [(v.x - u.x) / l * L, (v.y - u.y) / l * L]; };
  for (let i = 0; i < N; i++) {
    const a = p[i], b = p[(i + 1) % n], m = tan(i, a, b), k = tan((i + 1) % n, a, b), s = Math.max(2, Math.ceil(Math.hypot(b.x - a.x, b.y - a.y) / 2));
    for (let j = 0; j < s; j++) { const t = j / s, t2 = t * t, t3 = t2 * t, h = 2 * t3 - 3 * t2 + 1, h1 = t3 - 2 * t2 + t, h2 = t3 - t2;
      out.push([h * a.x + h1 * m[0] + (1 - h) * b.x + h2 * k[0], h * a.y + h1 * m[1] + (1 - h) * b.y + h2 * k[1]]); }
  }
  if (!closed) out.push([p[n - 1].x, p[n - 1].y]);
  return out;
}
function hand(pts, closed, o) { // jitter the control points, then wobble the drawn line
  const r = rng(seedNow * 7919 + ++call * 104729), p = P(pts);
  let x0 = 1e9, x1 = -1e9, y0 = 1e9, y1 = -1e9; for (const q of p) { x0 = Math.min(x0, q.x); x1 = Math.max(x1, q.x); y0 = Math.min(y0, q.y); y1 = Math.max(y1, q.y); }
  const j = (o.j ?? 1) * Math.min(.55, .1 + Math.max(x1 - x0, y1 - y0) * .013);
  const c = curve(p.map(q => ({ x: q.x + (r() - .5) * 2 * j, y: q.y + (r() - .5) * 2 * j, c: q.c })), closed);
  const a = r() * 6.3, b = r() * 6.3;
  return { c: c.map(([x, y], i) => [x + Math.sin(i * .55 + a) * j * .3, y + Math.sin(i * .47 + b) * j * .3]), r };
}
function stroke(c, closed, w, col, r) {
  const n = c.length, N = closed ? n : n - 1, by = {}; let area = 0, last = null;
  for (let i = 0; i < n; i++) { const a = c[i], b = c[(i + 1) % n]; area += a[0] * b[1] - b[0] * a[1]; }
  const ph = r() * 6.3, sg = area > 0 ? 1 : -1;
  for (let i = 0; i < N; i++) {
    const a = c[i], b = c[(i + 1) % n], L = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1;
    let k = 1 + .13 * Math.sin(i * .31 + ph) + (closed === 1 ? .24 * -(b[0] - a[0]) / L * sg : 0);
    if (!closed) k *= .62 + .5 * Math.sin(Math.PI * Math.min(1, (i + .6) / N));
    const q = f2(Math.round(w * k * 6) / 6 || .3);
    by[q] = (by[q] || '') + (last === q ? '' : `M${f2(a[0])} ${f2(a[1])}`) + `L${f2(b[0])} ${f2(b[1])}`; last = q;
  }
  return Object.entries(by).map(([q, d]) => `<path d="${d}" fill="none" stroke="${col}" stroke-width="${q}" stroke-linecap="round" stroke-linejoin="round"/>`).join('');
}
const poly = c => 'M' + c.map(q => f2(q[0]) + ' ' + f2(q[1])).join('L') + 'Z';
const wash = (c, f) => `<path d="${poly(c)}" fill="${f}" transform="translate(${f2(plate[0])},${f2(plate[1])})"/>`;
// S: closed shape. o.open: fill it, but leave the last side unlined (ears, limbs joining a body)
export function S(pts, fill, o = {}) {
  const { c, r } = hand(pts, !o.open, o);
  return (fill ? wash(c, fill) : '') + (o.line === 0 ? '' : stroke(c, o.open ? 0 : 1, (o.w || 1) * W, o.col || INK, r));
}
export const F = (pts, fill, o = {}) => S(pts, fill, { ...o, line: 0 });
export const L = (pts, w = .8, col = INK) => { const { c, r } = hand(pts, 0, {}); return stroke(c, 0, w * W, col, r); };
export const ring = (x, y, rx, ry = rx, n = 8) => Array.from({ length: n }, (_, i) => ({ x: x + Math.cos(i / n * 6.283) * rx, y: y + Math.sin(i / n * 6.283) * ry }));
export const O = (x, y, rx, ry, f, o) => S(ring(x, y, rx, ry), f, o);
export const dab = (x, y, rx, ry, f) => F(ring(x, y, rx, ry, 7), f, { j: .8 }).replace(/ transform="[^"]*"/, '');
// limb: a tube along a centre line, w0 thick at the root and w1 at the tip, unlined where it joins
export function limb(pts, w0, w1, fill, o = {}) {
  const c = curve(P(pts), 0), n = c.length, st = Math.max(1, Math.round(n / 7)), a = [], b = [], at = i => { const p = c[Math.max(0, i - 1)], q = c[Math.min(n - 1, i + 1)], l = Math.hypot(q[0] - p[0], q[1] - p[1]) || 1; return [(q[0] - p[0]) / l, (q[1] - p[1]) / l]; };
  const put = i => { const [dx, dy] = at(i), w = (w0 + (w1 - w0) * i / (n - 1)) / 2; a.push({ x: c[i][0] - dy * w, y: c[i][1] + dx * w }); b.unshift({ x: c[i][0] + dy * w, y: c[i][1] - dx * w }); };
  for (let i = 0; i < n - 1; i += st) put(i); put(n - 1);
  const [dx, dy] = at(n - 1), e = c[n - 1];
  return S([...a, { x: e[0] + dx * w1 * .5, y: e[1] + dy * w1 * .5 }, ...b], fill, { open: 1, j: .5, ...o });
}
// a box drawn as four separate pen strokes that run a little past the corners
export function box(x, y, w, h, f, o = {}) {
  const r = rng(seedNow * 31 + ++call * 911), j = () => (r() - .5) * 1.1, v = () => r() * 1.5 - .2, c = [[x + j(), y + j()], [x + w + j(), y + j()], [x + w + j(), y + h + j()], [x + j(), y + h + j()]];
  let s = f ? wash(c, f) : '';
  for (let i = 0; i < 4; i++) { const a = c[i], b = c[(i + 1) % 4], l = Math.hypot(b[0] - a[0], b[1] - a[1]), dx = (b[0] - a[0]) / l, dy = (b[1] - a[1]) / l, e = v(), k = v();
    s += L([{ x: a[0] - dx * e, y: a[1] - dy * e }, { x: (a[0] + b[0]) / 2 + j() * .4, y: (a[1] + b[1]) / 2 + j() * .4 }, { x: b[0] + dx * k, y: b[1] + dy * k }], (o.w || 1) * (i === 2 ? 1.2 : 1)); }
  return s;
}
