// Residents: hand-inked animals, each species with its own body and its own way of sitting.
import { INK, RED, CREAM, PAPER, PEACH, OCHRE, f2, g, rng, pen, from, hold, S, F, L, O, ring, dab, limb } from './pen.js';

// ---------- appearance -> resident ----------
const COAT = { gray: '#8a8f9c', ochre: OCHRE, cream: CREAM, tan: '#d9a87c', brown: '#a8744f', umber: '#5a3a2a', peach: '#f2cfa9', plum: '#7b5a80', sage: '#7fa087', moss: '#5d8a6e', slate: '#6f7689', blue: '#4a5d8f', yellow: '#f5c86a', black: '#2b2330' };
const ALLHAT = 'beret beanie leaf flower cap straw', SMALL = 'leaf flower beret', TINY = 'leaf flower', NECK = 'scarf bandana glasses tie badge satchel bow';
// coats, wears and hats are also in internal/pack/look.go, and a test there compares them.
// up: height to clear with the red mark. hat: [x, y, scale, side x, side y]
export const SPECIES = {
  cat:      { coats: 'gray ochre cream tan brown', wears: NECK, hats: SMALL, up: 60, hat: [0, -11.6, .68, 4, -11] },
  fox:      { coats: 'ochre tan brown gray', wears: 'scarf bandana glasses tie satchel bow', hats: SMALL, up: 62, hat: [0, -10.4, .66, 4, -11] },
  bear:     { coats: 'umber brown cream gray', wears: NECK, hats: ALLHAT, up: 57, hat: [3, -12.4, .95, 2, -12] },
  rabbit:   { coats: 'cream peach gray tan', wears: NECK, hats: TINY, up: 72, hat: [11, -7.4, .8, 6, -8.6] },
  owl:      { coats: 'brown gray plum tan', wears: 'scarf bandana tie badge satchel bow', hats: ALLHAT, up: 55, hat: [0, -12, .82, -1.4, -12.8] },
  deer:     { coats: 'tan brown ochre', wears: 'scarf bandana tie badge satchel bow', hats: TINY, up: 71, hat: [9, -8, .8, 5, -9.6] },
  hedgehog: { coats: 'umber gray brown', wears: 'glasses bow', hats: 'leaf flower beanie', up: 46, hat: [5, -35, .9, -4, -33] },
  frog:     { coats: 'sage ochre moss', wears: 'scarf bandana tie badge satchel bow', hats: ALLHAT, up: 46, hat: [0, -7.6, .74, -4, -6] },
  penguin:  { coats: 'slate blue gray', wears: NECK, hats: ALLHAT, up: 51, hat: [0, -11.8, .95, 0, -11.6] },
  duck:     { coats: 'cream yellow tan sage', wears: NECK, hats: ALLHAT, up: 46, hat: [0, -11.6, .88, -1, -11.2] },
  mouse:    { coats: 'gray tan cream brown', wears: NECK, hats: SMALL, up: 50, hat: [0, -10, .66, 5, -8.6] },
  sheep:    { coats: 'cream gray tan', wears: 'scarf bandana glasses tie badge bow', hats: ALLHAT, up: 52, hat: [0, -15, .8, -3, -13] },
  squirrel: { coats: 'brown ochre gray umber', wears: NECK, hats: SMALL, up: 58, hat: [0, -11, .62, 3, -10.6] },
  koala:    { coats: 'gray tan brown', wears: NECK, hats: ALLHAT, up: 52, hat: [0, -11.8, .9, 2, -11.6] },
  turtle:   { coats: 'sage moss ochre', wears: 'scarf bandana glasses tie bow', hats: ALLHAT, up: 46, hat: [0, -10, .85, 0, -9.4] },
  seal:     { coats: 'gray cream slate tan', wears: 'scarf bandana glasses tie badge bow', hats: ALLHAT, up: 51, hat: [0, -11.6, .92, 0, -11.2] },
  elephant: { coats: 'gray slate tan', wears: 'scarf bandana satchel', hats: ALLHAT, up: 53, hat: [0, -12.2, .95, 1, -12] },
  panda:    { coats: 'black umber slate', wears: 'scarf bandana tie badge satchel bow', hats: ALLHAT, up: 55, hat: [0, -12.8, .95, 1, -12] },
};
const FLAT = ['cat', 'fox', 'squirrel', 'mouse']; // the hat sits between the ears and adds no height
const HATH = { beret: 6, beanie: 12, leaf: 9, flower: 4, cap: 7, straw: 8 };
const ACC_COL = ['#4a5d8f', OCHRE, '#7fa087', '#7b5a80', CREAM];
const NEAR = { '#a8744f': [OCHRE], '#d9a87c': [OCHRE, CREAM], '#f2cfa9': [CREAM, OCHRE], '#8a8f9c': ['#7fa087'], '#5a3a2a': ['#7b5a80', '#4a5d8f'], '#2b2330': ['#7b5a80', '#4a5d8f'], '#5d8a6e': ['#7fa087'], '#f5c86a': [OCHRE, CREAM], '#6f7689': ['#4a5d8f', '#7b5a80'] };
const DARK = ['#2b2330', '#5a3a2a'];
const accCols = body => ACC_COL.filter(c => c !== body && !(NEAR[body] || []).includes(c));
const PATTERN = ['plain', 'patch', 'blaze', 'freckles'];
// The appearance says what they are and wear. What makes this one this one comes from the seed.
export function resident(a) {
  const sp = SPECIES[a?.species] ? a.species : 'cat', S0 = SPECIES[sp], body = COAT[a?.coat] || COAT[S0.coats.split(' ')[0]];
  const seed = a?.seed || 1, r = rng((seed * 2654435761 + 2246) >>> 0), pick = l => l[Math.floor(r() * l.length)], s = () => r() * 2 - 1;
  const acc = a?.accessory || null, hat = a?.hat || null, cols = accCols(body), ac = pick(cols);
  const q = { seed, sp, body, acc, hat, held: a?.held || null, ac: acc === 'glasses' ? CREAM : ac, hc: pick(cols.filter(c => c !== ac)), coat: Math.max(0, PATTERN.indexOf(a?.pattern)),
    ear: [s() * 7, s() * 9], bent: r() < .3 ? (r() < .5 ? 0 : 1) : -1, tuft: !hat && r() < .4,
    gap: s() * 1.2, eyeY: s() * .8, sleepy: r() < .2, fat: 1 + s() * .08, tilt: s() * 6, side: r() < .5 ? -1 : 1, slouch: r(), mark: Math.floor(r() * 4), blush: r() < .65, size: 1 + s() * .05 };
  q.patch = q.coat === 1 ? (r() < .5 ? -1 : 1) : 0;
  if (sp === 'hedgehog' && q.held) q.held = 'mug'; // the paws reach nothing bigger
  return q;
}

// ---------- faces ----------
const LIGHT = [CREAM, '#f2cfa9', '#d9a87c'];
const other = q => q.body === CREAM ? '#d9a87c' : q.body === '#2b2330' ? '#8a8f9c' : q.body === '#d9a87c' || q.body === '#f2cfa9' ? CREAM : q.body === '#8a8f9c' ? CREAM : '#f2cfa9';
const eyeCol = q => DARK.includes(q.body) && q.sp !== 'hedgehog' ? PAPER : INK;
function eye(q, x, y, col, lid) { return hold(2, () => lidded(x, y, col, lid)); }
function lidded(x, y, col, lid) { // 0 open .. 1 shut
  if (lid > .8) return L(`${x - 2.3},${y - .2} ${x},${y + 1.3} ${x + 2.3},${y - .2}`, .95, col);
  if (lid > .3) return dab(x, y + .7, 1.7, .9, col); // half way down
  return dab(x, y, lid ? 1.2 : 1.5, lid ? 1.3 : 1.95, col); // some have smaller, sleepier beads
}
const lidOf = (q, m) => m.shut ? 1 : Math.max(m.blink || 0, q.sleepy ? .1 : 0);
const eyes = (q, m, dx, y, c = eyeCol(q)) => { const l = lidOf(q, m), d = dx + q.gap, u = m.up || 0; return eye(q, -d, y + q.eyeY - u, c, l) + eye(q, d, y + q.eyeY - u + .25, c, l); };
const blush = (q, x, y) => q.blush && LIGHT.includes(q.body) ? dab(-x, y, 2.6, 1.5, PEACH) + dab(x, y, 2.6, 1.5, PEACH) : '';
const nose = (x, y, c = INK, s = 1) => F(`${x - 1.7 * s},${y - .8 * s} ${x},${y - 1.2 * s} ${x + 1.7 * s},${y - .8 * s} ${x},${y + 1.2 * s}`, c, { j: .5 }).replace(/ transform="[^"]*"/, '');
const tuft = (q, x, y) => q.tuft ? L(`${x - 2},${y + 1} ${x - 3},${y - 3.5}`, .9) + L(`${x + .5},${y + .5} ${x + 1},${y - 4.5}`, .9) + L(`${x + 3},${y + 1} ${x + 4.5},${y - 2.5}`, .8) : '';
// an ear on the head: k = 0 left, 1 right. Local origin at its root.
const earAt = (q, m, k, x, y, s) => g(s, `translate(${k ? x : -x},${y}) rotate(${f2((k ? 1 : -1) * (q.ear[k] + (m.droop || 0)) + (k ? m.flick || 0 : 0))}) scale(${k ? 1 : -1},1)`);

function neckwear(q, y, side) { // hung from the chin, so it follows the head
  const t = side ? -7 : q.side * 6;
  if (q.acc === 'scarf') return S(`${t - 2.6},${y} ${t + 2.6},${y} ${t + 3.4},${y + 10}* ${t - 2.4},${y + 11}*`, q.ac) + S(`-11,${y - 5} 11,${y - 5} 11.5,${y + .5} 0,${y + 3.6} -11.5,${y + .5}`, q.ac);
  if (q.acc === 'bandana') { const d = side ? 3 : 0; return S(`-10.6,${y - 4} 10.6,${y - 4} ${8 + d * .5},${y + 2} ${d},${y + 9}* ${-8 + d},${y + 2}`, q.ac) + dab(-2.6 + d, y + 2.6, .8, .8, PAPER) + dab(2.4 + d, y + 3, .8, .8, PAPER) + dab(d, y + 5.6, .8, .8, PAPER); }
  if (q.acc === 'badge') { const d = side ? 4 : 0; return L(`${-7 + d},${y - 3} ${-3 + d},${y + 4} ${d},${y + 8}`, 1, q.ac) + L(`${7 + d},${y - 3} ${3 + d},${y + 4} ${d},${y + 8}`, 1, q.ac) + S(`${-3.6 + d},${y + 7}* ${3.8 + d},${y + 7}* ${3.6 + d},${y + 14.6}* ${-3.4 + d},${y + 14.8}*`, PAPER, { w: .8 }) + dab(d, y + 10, 1.4, 1.3, q.ac) + L(`${-1.8 + d},${y + 12.8} ${1.8 + d},${y + 12.8}`, .5); }
  return '';
}
function bow(q, x, y) { // the things knotted at the throat
  if (q.acc === 'tie') y += 1.4;
  if (q.acc === 'tie') return S(`${x - 1.4},${y} ${x + 1.4},${y} ${x + 3},${y + 9}* ${x + .2},${y + 12.6}* ${x - 2.8},${y + 9}*`, q.ac, { w: .9 }) + S(`${x - 2.4},${y - 2.4}* ${x + 2.4},${y - 2.4}* ${x + 1.4},${y + 1.4}* ${x - 1.4},${y + 1.4}*`, q.ac, { w: .9 });
  return q.acc !== 'bow' ? '' : S(`${x},${y} ${x - 6.5},${y - 3.6}* ${x - 6},${y + 3.4}*`, q.ac) + S(`${x},${y} ${x + 6.3},${y - 3.2}* ${x + 6.6},${y + 3.7}*`, q.ac) + dab(x, y, 1.4, 1.5, INK);
}
const specs = (q, dx, y) => q.acc !== 'glasses' ? '' : [-1, 1].map(k => O(k * (dx + q.gap), y + q.eyeY, q.small ? 5.6 : 4.5, q.small ? 5.4 : 4.3, CREAM, { w: .85 })).join('') + L(`${-dx - q.gap + 4.4},${y} 0,${y - .8} ${dx + q.gap - 4.4},${y}`, .8);
const spec1 = (q, x, y) => q.acc !== 'glasses' ? '' : L(`${x - 4},${y} ${x - 9},${y - .8}`, .7) + O(x, y, 4.3, 4.3, CREAM, { w: .85 });
const HATS = {
  beret: c => S('-10,1 -9,-5 0,-7.5 10,-5 11,.5 0,3', c) + L('0,-7.5 1,-10', 1.1),
  beanie: c => S('-9.6,1 -8.8,-6 -3.4,-11 3.4,-11 8.8,-6 9.6,1', c) + L('-3,-10 -3.4,-1', .6) + L('3,-10 3.4,-1', .6) + S('-10.4,-2 0,-3.6 10.4,-2 10.6,2.6 0,1.4 -10.6,2.6', c === CREAM ? '#d9a87c' : CREAM) + O(0, -12.6, 2.9, 2.7, c === CREAM ? '#d9a87c' : CREAM),
  leaf: () => L('0,1 .4,-3 0,-6', 1.1) + S('0,-5 -4,-10 -10,-9.6* -6,-4.4', '#7fa087', { w: .85 }) + S('0,-5.4 3,-11 9.4,-11.6* 6.6,-5.6', '#7fa087', { w: .85 }),
  flower: c => [0, 1, 2, 3, 4].map(i => O(Math.cos(i * 1.257 - 1.57) * 3.1, Math.sin(i * 1.257 - 1.57) * 3.1 - 1.5, 2.3, 2.3, c === OCHRE ? CREAM : c, { w: .75 })).join('') + dab(0, -1.5, 1.7, 1.7, '#f5c86a'),
  cap: (c, k) => S(`${k * 3},0 ${k * 11},-1.6 ${k * 17},1.4 ${k * 11},2.8 ${k * 2},2.4`, c, { w: .9 }) + S('-9.6,1.6 -8.4,-5.6 0,-9 8.4,-5.6 9.6,1.6 0,.2', c) + dab(0, -9, 1.2, 1, INK),
  straw: c => S('-16,.6 -9,-2.4 0,-3 9,-2.4 16,.6 9,3.4 0,4 -9,3.4', '#f5c86a') + S('-8.4,-1 -7,-8 0,-9.6 7,-8 8.4,-1 0,.4', '#f5c86a') + S('-8.4,-3.6 0,-2.4 8.4,-3.6 8.6,-.6 0,.8 -8.6,-.6', c, { w: .8 }),
};
function hat(q, side) { if (!q.hat) return ''; const [x, y, k, sx, sy] = SPECIES[q.sp].hat; return g(HATS[q.hat](q.hc, side ? 1 : q.side), `translate(${side ? sx : q.side * x},${y && side ? sy : y}) rotate(${side ? 5 : q.side * (Math.abs(x) > 8 ? 18 : q.hat === 'beret' ? 9 : 4)}) scale(${f2(q.small ? k * (FLAT.includes(q.sp) ? 1.45 : 1.2) : k)})`); }
const ITEMS = { // something of their own, beside them or in their arms
  mug: c => S('4.4,-7 8.4,-6.4 8,-2.4 4,-2', null, { w: .95 }) + S('-5,-9* 5,-9* 4.4,-.4 -4.4,-.4', c) + L('-4.4,-6.6 4.4,-6.4', .6),
  book: c => S('-6.6,-3.6* 6.4,-4* 6.6,-.2* -6.4,0*', c) + S('-5.4,-7* 6,-7.4* 6,-4* -5.6,-3.6*', c === CREAM ? '#d9a87c' : CREAM) + L('-3,-7 -3,-3.8', .7),
  plant: () => L('0,-6 .4,-12', 1) + S('0,-9 -4,-15 -8.6,-14.4* -5,-9', '#7fa087', { w: .8 }) + S('.4,-10 4,-17 8.6,-16.6* 6,-10.4', '#5d8a6e', { w: .8 }) + S('-5,-6.6* 5,-6.6* 3.6,0 -3.6,0', '#c99564'),
  pencils: c => limb('-1.6,-6 -3.6,-14', 2, 2, OCHRE, { w: .75 }) + limb('1.6,-6 2.6,-15.4', 2, 2, '#5d8a6e', { w: .75 }) + S('-4.4,-8.4* 4.4,-8.4* 4,-.2 -4,-.2', c),
};
const HUG = { bear: [0, -6], koala: [0, -6.6], panda: [0, -6.6], hedgehog: [0, -1.4] }, ASIDE = { cat: -16, fox: -15, squirrel: -15, seal: -29, mouse: -14, duck: 21, turtle: 22, penguin: 19, frog: 25, elephant: 21 };
const holding = (q, hug) => !q.held || !ITEMS[q.held] || !!HUG[q.sp] !== hug ? '' : hug ? g(ITEMS[q.held](q.hc), `translate(${HUG[q.sp][0]},${HUG[q.sp][1]}) scale(.86)`) : g(ITEMS[q.held](q.hc), `translate(${(ASIDE[q.sp] || 17) * q.side},.4) scale(.92)`);
const pupils = (q, m, dx, y) => eyes(q, m, dx, y, q.acc === 'glasses' ? INK : eyeCol(q));

const leaf = '-5,4 -7,-3 -1,-13* 6,-3 6,4';
const earShape = {
  cat: q => S('-7,.5 -4,-6 1,-11.5* 6,-4 7,6', q.body, { open: 1 }) + L('-1,-1 1,-6', .7, DARK.includes(q.body) ? '#8a8f9c' : INK),
  catBent: q => S('-7,.5 -5,-4 0,-7* 6,-4 7,6', q.body, { open: 1 }) + S('-3,-6 2,-7 8,0* 2,-1', q.body, { w: .85 }),
  fox: q => S('-7,0 -4,-7 3,-17* 7,-6 8,6', q.body, { open: 1 }) + F('-.5,-3 3,-14 5.5,-4', INK, { j: .6 }),
  foxBent: q => S('-7,0 -5,-5 0,-10* 7,-6 8,6', q.body, { open: 1 }) + S('-1,-9.5 5,-10 11,-2* 4,-3', INK, { w: .8 }),
  bear: q => O(0, 0, 5.8, 5.6, q.body) + F(ring(.3, .6, 2.7, 2.6), DARK.includes(q.body) ? '#a8744f' : other(q)),
  bearBent: q => O(.8, 1, 5.2, 4.4, q.body) + F(ring(1, 1.6, 2.4, 1.8), DARK.includes(q.body) ? '#a8744f' : other(q)),
  rabbit: q => S('-4,4 -6,-8 -4,-20 1,-25 5,-19 5,-7 4,4', q.body, { open: 1 }) + F('-1.5,-4 -2,-14 .8,-20 2,-13 1.5,-4', q.body === '#f2cfa9' ? PEACH : '#f2cfa9'),
  rabbitBent: q => S('-4,4 -6,-7 -3,-15 4,-17 8,-12 5,-5 4,4', q.body, { open: 1 }) + S('-3,-15 4,-18 12,-13 14,-4 11,-1 7,-6 5,-11', q.body, { w: .9 }),
  owl: q => S('-7,1.5 -4,-2 5,-8* 6,-1 5,7', q.body, { open: 1 }),
  owlBent: q => S('-7,1.5 -3,-1 7,-4* 6,1 5,7', q.body, { open: 1 }),
  deer: q => S('-1,4 6,-5 14,-6 19,-2* 14,4 5,6', q.body, { open: 1 }) + F('5,1 11,-2.5 15,-1.5 10,2', '#f2cfa9'),
  deerBent: q => S('-1,2 5,0 12,3 15,10* 9,9 3,7', q.body, { open: 1 }) + F('5,4 10,5 12,8 7,7', '#f2cfa9'),
  hedgehog: q => O(0, 0, 4.2, 4, '#d9a87c'), hedgehogBent: q => O(0, .8, 4, 3.2, '#d9a87c'),
};
const ears = (q, m, x, y) => [0, 1].map(k => earAt(q, m, k, x, y, earShape[q.sp + (q.bent === k ? 'Bent' : '')](q))).join('');
const antler = (q, x, y, k) => g(limb(q.mark ? '0,2 1,-6 5,-13' : '0,2 1,-5 3,-9', 2.8, 2.2, CREAM, { w: .85 }) + limb('1.4,-6 -2.5,-9 -2.5,-11', 2, 1.8, CREAM, { w: .8 }), `translate(${x},${y}) scale(${k},1)`);
const patchOn = (q, x, y, c = other(q)) => q.coat === 1 ? F(ring(q.patch * x, y, 6.2, 6.6), c, { j: 1.6 }) : q.coat === 2 ? F('-2.6,-11.4 2.6,-11.4 1.6,-4 .2,-1 -1.4,-4', c, { j: .8 }) : q.coat === 3 ? [-1, 1].map(k => dab(k * (x + 1), y + 5.4, .75, .7, c) + dab(k * (x + 3.6), y + 4.4, .75, .7, c) + dab(k * (x + 3), y + 7, .7, .65, c)).join('') : '';
const patchSide = (q, x, y, c = other(q)) => q.coat === 1 ? F(ring(x, y, 5.5, 5.8), c, { j: 1.5 }) : q.coat === 2 ? F('3,-10 7,-8 11,-2 8,-3 4,-7', c, { j: .6 }) : q.coat === 3 ? dab(x - 3, y + 6.6, .75, .7, c) + dab(x - .4, y + 7.4, .75, .7, c) + dab(x - 2, y + 9, .7, .65, c) : '';
const spikes = (cx, cy, rx, ry, a0, a1, n, d = 4.5) => { const o = []; for (let i = 0; i <= n; i++) { const a = a0 + (a1 - a0) * i / n, b = a + (a1 - a0) / n / 2; o.push({ x: cx + Math.cos(a) * rx, y: cy + Math.sin(a) * ry, c: 1 }); if (i < n) o.push({ x: cx + Math.cos(b) * (rx + d), y: cy + Math.sin(b) * (ry + d), c: 1 }); } return o; };

// front heads, origin at the centre. Eyes small, low and wide.
const HEAD = {
  cat: (q, m) => S('-17.5,2 -15.5,-7 -8,-12 0,-12.6 8,-12 15.5,-7 17.5,2 14,9.5 6,12.6 -6,12.6 -14,9.5', q.body)
    + patchOn(q, 8.5, 0) + ears(q, m, 10, -8) + (q.mark === 1 && !q.coat ? [-4, 0, 4].map(x => L(`${x},-12 ${x * .8},-7`, 1, eyeCol(q))).join('') : '') + tuft(q, 0, -12.5) + blush(q, 12, 6.8) + specs(q, 8.5, 2.6) + pupils(q, m, 8.5, 2.8) + nose(0, 5 - (m.up || 0), eyeCol(q), .85)
    + [-1, 1].map(k => L(`${k * 15},4.5 ${k * 21},3.5`, .55) + L(`${k * 14.6},7 ${k * 20},8`, .55)).join(''),
  fox: (q, m) => { const u = m.up || 0; return S('-20,4* -15,-6 -7,-10.5 0,-11 7,-10.5 15,-6 20,4* 11,9 4,12.8 0,13.4 -4,12.8 -11,9', q.body)
    + F('-19,4 -10,3.5 -4,6 -1,11 0,13 -5,12.4 -11,9', CREAM, { j: .4 }) + F('19,4 10,3.5 4,6 1,11 0,13 5,12.4 11,9', CREAM, { j: .4 }) + (q.coat > 1 ? patchOn(q, 8, 0) : '') + ears(q, m, 10.5, -7) + tuft(q, 0, -11) + specs(q, 8.4, 1.6) + pupils(q, m, 8.4, 1.8) + dab(0, 11 - u, 2.3, 1.7, INK); },
  bear: (q, m) => ears(q, m, 13.4, -8.6) + S('-16.6,3 -15,-7 -8,-13 0,-14 8,-13 15,-7 16.6,3 13.6,10.4 6,13.6 -6,13.6 -13.6,10.4', q.body)
    + patchOn(q, 9, 1) + F(ring(0, 6.6 - (m.up || 0), 7.8, 5.8), q.body === CREAM ? '#f2cfa9' : CREAM) + tuft(q, 0, -13) + blush(q, 13, 6.5) + specs(q, 9.2, 2) + pupils(q, m, 9.2, 2.2) + dab(0, 3.6 - (m.up || 0), 3, 2.1, INK) + L(`0,${5 - (m.up || 0)} 0,${7.6 - (m.up || 0)}`, .5),
  rabbit: (q, m) => ears(q, m, 6.5, -8) + S('-15.5,3 -13.5,-6 -7,-11 0,-11.8 7,-11 13.5,-6 15.5,3 12.5,9.8 5,12.4 -5,12.4 -12.5,9.8', q.body)
    + patchOn(q, 7.8, 1) + tuft(q, 0, -11) + blush(q, 11, 7) + specs(q, 7.8, 2.6) + pupils(q, m, 7.8, 2.8) + nose(0, 5 - (m.up || 0), INK, .8),
  owl: (q, m) => S('-18,1 -16,-8 -8,-12.5 0,-13 8,-12.5 16,-8 18,1 14,10 5,13.5 -5,13.5 -14,10', q.body) + ears(q, m, 12, -9)
    + F('0,-4 -5,-7.5 -12,-5 -14,2 -10,8.5 -4,9 0,6 4,9 10,8.5 14,2 12,-5 5,-7.5', CREAM) + tuft(q, 0, -13) + eyes(q, m, 7.2, 1.6, INK) + S(`-2.1,${2.6 - (m.up || 0)} 2.1,${2.6 - (m.up || 0)} .2,${7.4 - (m.up || 0)}*`, OCHRE, { w: .8 }),
  deer: (q, m) => antler(q, -5.5, -10, -1) + antler(q, 5.5, -10, 1) + ears(q, m, 10, -5) + S('-13,-1 -11.5,-8 -6,-11.5 0,-12 6,-11.5 11.5,-8 13,-1 10.5,7 6,12 0,13.2 -6,12 -10.5,7', q.body)
    + F(`-7,${6 - (m.up || 0)} 0,3.6 7,${6 - (m.up || 0)} 5.6,11 0,12.6 -5.6,11`, CREAM) + patchOn(q, 7.6, 0) + tuft(q, 0, -12) + blush(q, 9.4, 5.6) + pupils(q, m, 8.2, 1) + dab(0, 5.8 - (m.up || 0), 2.5, 1.8, INK),
  frog: (q, m) => { const l = lidOf(q, m), c = q.body; return [-1, 1].map(k => O(k * (11 + q.gap * .6), -8 + (k > 0 ? q.ear[1] * .06 : 0), 6.4, 6.2, c)).join('') + S('-20,1.5 -17.5,-5.5 -9,-8.4 0,-7.4 9,-8.4 17.5,-5.5 20,1.5 16,8.5 6,11 -6,11 -16,8.5', c)
    + F('-19,3 -10,5.4 0,6 10,5.4 19,3 15.5,8.6 6,10.6 -6,10.6 -15.5,8.6', CREAM, { j: .5 }) + F(ring(-11 - q.gap * .6, -7.6, 5.2, 5, 8), l > .8 ? c : CREAM, { j: .5 }) + F(ring(11 + q.gap * .6, -7.6, 5.2, 5, 8), l > .8 ? c : CREAM, { j: .5 })
    + eye(q, -11 - q.gap * .6, -7.6, INK, l) + eye(q, 11 + q.gap * .6, -7.4, INK, l) + (q.mark ? dab(-3 * q.side, -4, 1.6, 1.1, '#3f6652') + dab(5 * q.side, -3, 1.1, .9, '#3f6652') : '') + (q.blush ? dab(-14, 2, 2.4, 1.4, PEACH) + dab(14, 2, 2.4, 1.4, PEACH) : '') + dab(-1.6, 0, .55, .6, INK) + dab(1.6, 0, .55, .6, INK); },
};
// heads at work, looking right
const SIDE = {
  cat: (q, m) => g(earShape.cat(q), 'translate(8,-8) rotate(16) scale(.85)') + S('-14.5,3 -14,-5 -8,-11.6 1,-12.4 9,-8.6 13,-2 16.5,2.6 15,7.6 8,11 -3,12.6 -11.5,10', q.body) + patchSide(q, 8, 0) + earAt(q, m, 1, -3, -8.5, earShape['cat' + (q.bent >= 0 ? 'Bent' : '')](q)) + tuft(q, 5, -10.5) + spec1(q, 8.4, 2) + eye(q, 8.6 + q.gap * .4, 2.2, q.acc === 'glasses' ? INK : eyeCol(q), lidOf(q, m)) + nose(15.6, 3, eyeCol(q), .8) + L('10,6.6 4,7.6', .55, eyeCol(q)) + L('10,8.4 5,10.4', .55, eyeCol(q)),
  fox: (q, m) => g(earShape.fox(q), 'translate(7,-6) rotate(14) scale(.85)') + S('-14.5,3 -13.5,-6 -6,-11.2 2,-10.8 9,-5.5 17,.2 24.5,2.2* 22.5,6.4 14,9 4,12 -8,11.4', q.body) + F('24,3.4 12,3 4,5.5 -4,10.6 4,11.6 14,8.8 22.5,6.2', CREAM, { j: .5 }) + earAt(q, m, 1, -4, -10, q.bent >= 0 ? S('-6,3 -4.6,-5 0,-9.6* 5.6,-6 6.6,.4', q.body, { open: 1 }) + S('-1,-9 5,-9.6 10,-2* 4,-3', INK, { w: .8 }) : S('-6,3 -4,-7 2.6,-16.6* 6.4,-6 6.6,.4', q.body, { open: 1 }) + F('-.5,-4 2.6,-14 4.8,-5', INK, { j: .6 })) + tuft(q, 3, -10) + spec1(q, 8.4, 0) + eye(q, 8.6 + q.gap * .4, .2, INK, lidOf(q, m)) + dab(23.6, 2.8, 2.2, 1.8, INK),
  bear: (q, m) => S('-15,2 -13,-8 -5,-13.4 3,-12.4 8.6,-6.8 15.6,-4 21,.4 20,6.4 11,10.6 -1,13.2 -11,10.2', q.body) + F('10.6,-4.4 15.6,-3.6 20.6,.6 19.6,6 11,9.8 8,3', q.body === CREAM ? '#f2cfa9' : CREAM, { j: .5 }) + earAt(q, m, 1, -6, -9.5, earShape['bear' + (q.bent >= 0 ? 'Bent' : '')](q)) + tuft(q, 2, -12.5) + spec1(q, 7, .6) + eye(q, 7 + q.gap * .4, .8, q.acc === 'glasses' ? INK : eyeCol(q), lidOf(q, m)) + dab(20.4, -.4, 2.5, 2, INK),
  rabbit: (q, m) => g(earShape.rabbit(q), 'translate(1,-7) rotate(6) scale(.92)') + S('-13.5,3 -12,-6 -4,-11.6 4,-10.4 10,-5 14.5,1.5 13.5,7.4 6,11.6 -5,12.2 -12,9', q.body) + patchSide(q, 7.4, 1) + earAt(q, { ...m, droop: q.bent >= 0 ? -88 : -22 }, 1, -4, -8, earShape.rabbit(q)) + tuft(q, 5, -9.5) + spec1(q, 7.6, 2) + eye(q, 7.8 + q.gap * .4, 2.2, INK, lidOf(q, m)) + nose(13.6, 2.2, INK, .8) + (q.blush && LIGHT.includes(q.body) ? dab(5, 7.4, 2.5, 1.4, PEACH) : ''),
  owl: (q, m) => g(earShape.owl(q), 'translate(7,-9) scale(.8)') + S('-16,2 -14,-7 -6,-12.4 4,-12.4 12,-7 14.5,1 12,8.6 3,13 -8,12', q.body) + earAt(q, m, 0, 3, -9.5, earShape['owl' + (q.bent >= 0 ? 'Bent' : '')](q)) + F('13.4,-3 8,-6.6 1,-4 0,3 4,8.8 10,8.6 13.6,4', CREAM) + tuft(q, 1, -12.4) + eye(q, 7.6 + q.gap * .4, 1, INK, lidOf(q, m)) + S('12.8,.4 17.4,2.6 15.4,8*  12.4,5.4', OCHRE, { w: .8 }),
  deer: (q, m) => antler(q, 4, -9.5, 1) + S('-12.5,2 -11,-6.5 -4,-11.4 3,-10.6 9,-5 17,-.4 19.4,4.4 15,8.8 5,11.4 -6,11.6', q.body) + F('12,-2.4 17,.2 18.8,4.4 14.6,8.2 9,9.4 9.6,3', CREAM, { j: .5 }) + antler(q, -2, -10, -1) + g(earShape['deer' + (q.bent >= 0 ? 'Bent' : '')](q), `translate(-5,-5) rotate(${f2(-q.ear[1] - (m.flick || 0))}) scale(-1,1)`) + eye(q, 7 + q.gap * .4, 1, INK, lidOf(q, m)) + dab(18.4, 2.6, 2.1, 2, INK) + (q.blush ? dab(4, 6, 2.4, 1.4, PEACH) : ''),
  frog: (q, m) => { const l = lidOf(q, m); return O(9, -7.5, 5.2, 5.2, q.body) + S('-14.5,3.5 -12,-4 -2,-7.6 9,-6.6 17,-1 18.5,4 13,9 0,11 -11,9.4', q.body) + F('18,4 8,5 -2,6.4 -9,9.4 0,10.6 13,8.6', CREAM, { j: .5 }) + O(4, -7.4, 6.3, 6.2, q.body) + F(ring(4.6, -7, 4.8, 4.8), l > .8 ? q.body : CREAM, { j: .5 }) + eye(q, 6, -7, INK, l) + dab(15.4, 0, .6, .6, INK) + (q.mark ? dab(-6, -2, 1.6, 1.2, '#3f6652') + dab(-9, 2, 1.1, 1, '#3f6652') : '') + (q.blush ? dab(6, 2.4, 2.4, 1.4, PEACH) : ''); },
};

// ---------- bodies ----------
const toes = (x, y) => L(`${x - 1.3},${y} ${x - 1.4},${y + 1.8}`, .55) + L(`${x + 1.3},${y} ${x + 1.4},${y + 1.8}`, .55);
const satchel = (q, x0, y0, x1, y1) => q.acc !== 'satchel' ? '' : L(`${x0},${y0} ${(x0 + x1) / 2 - 1},${(y0 + y1) / 2 + 1} ${x1},${y1}`, 1) + S(`${x1 - 4.5},${y1 - .5}* ${x1 + 5},${y1}* ${x1 + 4.6},${y1 + 7}* ${x1 - 4},${y1 + 7.6}*`, q.ac) + L(`${x1 - 4},${y1 + 2.6} ${x1},${y1 + 4} ${x1 + 4.6},${y1 + 2.8}`, .7);
const foxTail = (q, t, k = 1) => g(S('-2,-3 7,-9 9,-19 17,-27 24,-20 25,-9 17,1 5,3', q.body) + F('10.4,-19.6 17,-26.6 23.8,-20 24.6,-13 20,-16.6 17,-14 14.6,-18.4', CREAM, { j: .5 }) + (q.mark ? L('19,1 16,-3', .9) : ''), `${t} scale(${k},1)`);
// sitting or standing, looking up at you: every species in its own way
const FRONT = {
  cat: (q, m) => ({ s: S('-6,-27 -9.5,-17 -13.5,-7 -11,-.6 0,.4 11,-.6 13.5,-7 9.5,-17 6,-27', q.body) + (q.mark !== 1 && q.body !== CREAM ? F('-4,-25 -5.4,-17 0,-12 5.4,-17 4,-25', other(q)) : '') + L('-10.5,-9 -7,-8 -6.4,-2.6', .7) + L('10.5,-9 7,-8 6.4,-2.6', .7) + L('0,-9 -.2,-2', .7)
      + O(-3.4, -1.2, 3.4, 2.4, q.body, { w: .9 }) + O(3.6, -1.1, 3.4, 2.4, q.body, { w: .9 }) + g(limb(`11,-4 18,-4 18,${1.5 + (m.tail || 0) * .4} 9,3 0,${2.4 - (m.tail || 0)}`, 5, 4.4, q.body), `scale(${q.side},1)`) + satchel(q, -7, -22, 9, -12), h: -35, x: 0 }),
  fox: (q, m) => ({ s: foxTail(q, `translate(${q.side * 6},-1) rotate(${f2((m.tail || 0) * q.side * 1.5)})`, q.side) + S('-5,-26 -8.5,-14 -10.5,-4 -8,0 0,.5 8,0 10.5,-4 8.5,-14 5,-26', q.body) + F('-4.6,-25 -5.6,-18 -2,-10 0,-7 2,-10 5.6,-18 4.6,-25', CREAM) + L('-.2,-8 0,-1', .7) + F('-7.4,-3.4 -1,-3 -1,0 -7,0', INK, { j: .4 }) + F('1,-3 7.4,-3.4 7,0 1,0', INK, { j: .4 }) + satchel(q, -6, -21, 8, -13), h: -35, x: 0 }),
  bear: (q) => ({ s: S('-12,-26 -17,-17 -16.4,-5 -11,.4 0,1 11,.4 16.4,-5 17,-17 12,-26', q.body) + (q.mark ? F('0,-19 -8,-14 -8.5,-6 0,-2.6 8.5,-6 8,-14', DARK.includes(q.body) ? '#a8744f' : other(q)) : '') + O(-11, -3.2, 5.6, 5.2, q.body) + O(11.4, -3, 5.6, 5.2, q.body) + dab(-11.4, -2.6, 2.6, 2.2, DARK.includes(q.body) ? '#a8744f' : other(q)) + dab(11.8, -2.4, 2.6, 2.2, DARK.includes(q.body) ? '#a8744f' : other(q))
      + limb('-12,-20 -14.5,-13 -7,-9', 6.4, 6, q.body) + limb('12,-20 14.5,-13 7,-8.6', 6.4, 6, q.body) + satchel(q, -8, -22, 8, -15), h: -33, x: 0 }),
  rabbit: (q) => ({ s: O(q.side * 10, -5, 4, 4, CREAM) + S('-6,-24 -10.5,-14 -11.5,-5 -7,0 7,0 11.5,-5 10.5,-14 6,-24', q.body) + F('-4,-22 -6.4,-12 -4,-4 4,-4 6.4,-12 4,-22', q.body === CREAM ? PAPER : CREAM) + O(-8, -1.2, 6.2, 3, q.body) + O(8, -1, 6.2, 3, q.body) + toes(-10.5, -2) + toes(10.5, -1.8)
      + satchel(q, -6, -19, 9, -12) + limb('-7.4,-18 -7.6,-13 -2.4,-13.4', 4.2, 4.4, q.body) + limb('7.4,-18 7.6,-13 2.6,-13', 4.2, 4.4, q.body), h: -32, x: 0 }),
  owl: (q, m) => ({ s: L('-5,-3 -6,1.4 -8.5,1.6', 1.3, OCHRE) + L('-5,-2 -4,1.6', 1.3, OCHRE) + L('5,-3 6,1.4 8.5,1.6', 1.3, OCHRE) + L('5,-2 4,1.6', 1.3, OCHRE) + S('-14,-30 -18,-17 -14,-4 0,-.6 14,-4 18,-17 14,-30', q.body) + F('-8,-24 -10,-13 0,-3 10,-13 8,-24', CREAM) + [[-4, -14], [2, -14.4], [-1, -10.4], [5, -11]].slice(q.mark).map(([x, y]) => L(`${x - 1.5},${y - .8} ${x},${y + .8} ${x + 1.5},${y - .8}`, .65)).join('')
      + S(`-14,-25 ${-19 - (m.tail || 0)},-16 -16,-6* -10,-10 -10,-19`, q.body) + S('14,-25 19,-16 16,-6* 10,-10 10,-19', q.body) + satchel(q, -8, -20, 9, -11), h: -32, x: 0 }),
  deer: (q) => ({ s: limb('-6.5,-9 -8,-1.6', 3.4, 3, q.body) + limb('6.5,-9 8,-1.6', 3.4, 3, q.body) + S('-5.5,-28 -8,-19 -9.5,-11 -6,-6.4 6,-6.4 9.5,-11 8,-19 5.5,-28', q.body) + F('-3.6,-26 -4.6,-16 0,-10 4.6,-16 3.6,-26', CREAM) + limb('-3.4,-9 -3.4,-1.6', 4, 3.4, q.body) + limb('3.4,-9 3.8,-1.6', 4, 3.4, q.body) + F('-5.2,-2 -1.6,-2 -1.4,.4 -5.6,.4', INK, { j: .4 }) + F('2,-2 5.6,-2 6,.4 1.8,.4', INK, { j: .4 }) + satchel(q, -5, -22, 7, -15), h: -37, x: 0 }),
  frog: (q) => ({ s: S('-10,-9 -19,-10 -22,-3 -17,.4 -9,.4', q.body) + S('10,-9 19,-10 22,-3 17,.4 9,.4', q.body) + S('-11,-20 -13,-10 -10,-1 0,.4 10,-1 13,-10 11,-20', q.body) + F('-8,-18 -8.6,-8 0,-2 8.6,-8 8,-18', CREAM) + satchel(q, -9, -16, 10, -11) + limb('-8,-15 -8,-7 -5,-1', 4, 3.4, q.body) + limb('8,-15 8,-7 5.4,-1', 4, 3.4, q.body) + L('-7.4,.6 -5,-.6 -2.6,.8', .9) + L('3,.8 5.4,-.6 7.8,.6', .9) + L('-21,.6 -17,-.4 -13,.8', .9) + L('21,.6 17,-.4 13,.8', .9), h: -24, x: 0 }),
};
// at work, on the edge of a seat. Legs hang and do not reach the floor. m.stand: up on the toes
const legs = (m, a, b, w, f, tip) => m.stand ? limb('-4,-7 -4.6,-1.4', w, w * .9, f) + limb('3.4,-7 4,-1.6 6,-1.4', w, w * .9, f) : limb(b, w, w * .85, f) + (tip || '') + limb(a, w, w * .9, f);
const WORK = {
  cat: (q, m) => ({ s: limb(m.stand ? '-8,-7 -17,-4 -19,-13 -16,-19' : `-8,-3 -16,-1 -17,8 ${-11 + (m.tail || 0)},12 -5,9`, 5, 4.2, q.body) + legs(m, '3,-3 10,-2 10.5,6 13.5,8', '4,-3 13,-3 15,3 18.5,3.4', 5.6, q.body) + S('-1,-25 -9,-17 -12.5,-7 -9,.4 3,.6 8,-5 8,-16 6,-25', q.body), h: -32, x: 5 }),
  fox: (q, m) => ({ s: foxTail(q, `translate(-8,${m.stand ? -4 : -1}) rotate(${f2(-4 - (m.tail || 0) * 2)})`, -1) + legs(m, '3,-3 11,-2 9,7 11.6,10', '3,-3 13,-2 14,5 9.6,10.6', 4.6, q.body) + S('0,-25 -7,-17 -10,-7 -7,.4 3,.6 7,-5 8,-15 6.5,-25', q.body) + F('5,-24 7.4,-15 5.6,-8 2.6,-14', CREAM), h: -32, x: 4 }),
  bear: (q, m) => ({ s: O(-15.5, -5, 3.4, 3.2, q.body) + (m.stand ? '' : limb('4,-4 14,-6 18,-7', 7.4, 7, q.body)) + S('-2,-26 -12.5,-18 -16,-7 -11,.6 4,.8 12.5,-5 12,-16 7,-26', q.body) + (m.stand ? limb('-6,-5 -6,-1.8', 7.4, 7, q.body) + limb('5,-5 5.4,-1.8', 7.4, 7, q.body) : limb('2,-3 13,-3 17,-3.4', 7.8, 7.4, q.body) + S('18,-8 22,-6 22,0 18,1.4 16.4,-3', q.body, { w: .9 })), h: -32, x: 4 }),
  rabbit: (q, m) => ({ s: O(-12, -5, 4.2, 4.2, CREAM) + S('0,-23 -8,-16 -12,-7 -9,.4 3,.6 8,-6 8,-15 6,-23', q.body) + (m.stand ? limb('-4,-4 -3,-1.6 5,-1.6', 5, 4.4, q.body) : O(-1, -6, 7, 6.4, q.body, { w: .85 }) + limb('-2,-1.4 8,-1.4 15,-3.2', 5, 4.4, q.body) + toes(15.6, -4.6)), h: -30, x: 4 }),
  owl: (q, m) => ({ s: S('-8,-10 -18,-3* -15,1* -5,-3', q.body) + L('0,-3 1,1.2 5,1.4', 1.4, OCHRE) + L('-4,-3 -3,1.2 1,1.4', 1.4, OCHRE) + S('-4,-28 -12.5,-19 -13,-8 -5,-1 5,-1.6 11,-9 11,-20 8,-28', q.body) + F('8.6,-26 10.4,-18 9.4,-9 4,-4 3,-13', CREAM), h: -31, x: 3 }),
  deer: (q, m) => ({ s: S('-9,-9 -14,-11 -13,-5 -9,-4', CREAM, { w: .85 }) + (m.stand ? limb('-4,-6 -5,-1.4', 3.4, 3, q.body) + limb('3,-6 4,-1.4', 3.4, 3, q.body) : limb('3,-3 13,-4 15,5', 3.6, 3, q.body) + limb('3,-2 10,-2 10,8', 3.8, 3.2, q.body) + F('8.4,6.6 11.8,6.6 12.4,9.8 8.2,9.8', INK, { j: .4 }) + F('13.4,3.6 16.6,3.6 17.4,6.6 13.4,6.8', INK, { j: .4 })) + S('0,-26 -7,-17 -10.5,-7 -7,.4 3,.6 7,-5 7.6,-15 6.4,-26', q.body) + [[-5, -12], [-2, -8], [-6, -6], [-3, -16]].map(([x, y]) => dab(x, y, 1.15, 1, CREAM)).join(''), h: -34, x: 4 }),
  frog: (q, m) => ({ s: S('0,-19 -9,-14 -13,-5 -8,.4 5,.6 10,-6 8,-18', q.body) + F('8,-17 10,-7 5,-.6 3,-9', CREAM) + (m.stand ? limb('-5,-4 -4,-1.4 3,-1.2', 4.6, 3, q.body) + limb('3,-5 6,-1.4 11,-1.2', 4.6, 3, q.body) : limb('-7,-3 3,-13 8,-10 6,1 11,5 15,4.6', 6.4, 3, q.body) + L('14,3 18,2.6', .9) + L('14,5 18,6.4', .9)), h: -23, x: 4 }),
};
const ARMW = { cat: 4.4, fox: 4, bear: 6.4, rabbit: 4.2, owl: 5.6, deer: 3.6, frog: 3.6, hedgehog: 3.6, penguin: 5, duck: 5, mouse: 3.2, sheep: 4, squirrel: 4, koala: 5.2, turtle: 4.8, seal: 5.4, elephant: 6.4, panda: 6.4 };
export const LOW = { frog: 5, hedgehog: 5, mouse: 5, duck: 4, turtle: 3 }; // shorter in the arm, and too short for the wall calendar
const STEP = { cal: { sheep: 4, koala: 4 }, write: { hedgehog: 8, frog: 7, mouse: 7, duck: 7, turtle: 7 } }; // books they climb on to reach
const books = (q, h) => { let s = '', y = 0, i = 0; const c = ['#4a5d8f', CREAM, '#7b5a80', OCHRE]; while (y < h - .5) { const t = Math.min(4.4, h - y), d = [0, 1.4, -1][i % 3]; s += S(`${-14 + d},${-y - t}* ${13 + d},${-y - t}* ${13.4 + d},${-y}* ${-14 + d},${-y}*`, c[(i + q.mark) % 4], { w: .85 }); y += t; i++; } return s; };
function atWork(q, pose, m) { // the arm and what it holds
  const a = q.sp === 'hedgehog' ? '#d9a87c' : face(q), w = ARMW[q.sp], low = LOW[q.sp] || 0, pen0 = m.pen || [0, 0], px = pen0[0]; let py = pen0[1];
  const pencil = (x, y, r) => g(limb('0,2 0,-8', 2, 2, OCHRE, { w: .75 }), `translate(${x},${y}) rotate(${r})`);
  if (pose === 'sit') return limb(q.sp === 'hedgehog' ? '2,-11 8,-5 12,-4' : `0,${-18 + low} 3,${-10 + low * .4} 9,${-5.6 + low * .2}`, w, w * .95, a);
  if (pose === 'read') { const y = -10 + (low ? 4 : 0), k = q.sp === 'bear' || low ? 3 : 1; return g(S(`9,${y + 4}* 12,${y - 9}* 23,${y - 7}* 20,${y + 6}*`, PAPER) + L(`13.6,${y - 4.6} 19.4,${y - 3.6}`, .6, '#6f7689') + L(`13,${y - 1.4} 17,${y - .6}`, .6, '#6f7689'), `translate(${k},0)`) + limb(`0,${-18 + low} 3,${-9 + low * .5} ${11 + k},${y + 2}`, w, w * .95, a); }
  // Short arms rest on the desk and the pencil leans away, clear of the bill or the snout.
  if (pose === 'write' && low) return pencil(22 + px, -4 + py, 52) + limb(`${q.sp === 'hedgehog' ? '2,-10' : '0,' + (low - 18)} 9,-4 ${21 + px},${-3.6 + py}`, w, w * .95, a);
  if (pose === 'write') return pencil(18 + px, -12 + py, 38) + limb(`0,-18 5,-9 ${17 + px},${-11.6 + py}`, w, w * .95, a);
  return pencil(22 + px, -18 + py, 46) + limb(`2,-18 10,-13 ${21.4 + px},${-17.4 + py}`, w, w * .95, a);
}

// ---------- hedgehog: head and body are one ball ----------
const SKIN = '#f2cfa9';
const prick = (q, a) => a.slice(q.mark).map(([x, y]) => L(`${x - 1.4},${y + 1.6} ${x},${y - 2} ${x + 1.4},${y + 1.6}`, .65, q.body === '#5a3a2a' ? '#a8744f' : INK)).join('');
const HOG = {
  front: (q, m) => S(spikes(0, -18, 18.5, 17.5, 2.75, 6.68, 13), q.body) + prick(q, [[0, -30], [-8, -28], [8, -28], [4, -33]]) + O(-5.6, -.8, 4.2, 2.4, '#d9a87c', { w: .9 }) + O(5.8, -.7, 4.2, 2.4, '#d9a87c', { w: .9 })
    + ears(q, m, 13, -25) + S('-14,-13 -12,-21 -5,-24 0,-21.6 5,-24 12,-21 14,-13 12,-5 5,-1.4 -5,-1.4 -12,-5', SKIN) + (q.blush ? dab(-10.4, -9.8, 2.4, 1.4, PEACH) + dab(10.4, -9.8, 2.4, 1.4, PEACH) : '') + g(specs(q, 7.4, 0) + eyes(q, m, 7.4, .2, INK), 'translate(0,-14)') + dab(0, -11.6 - (m.up || 0), 2.3, 1.8, INK)
    + bow(q, 0, -4.6) + limb('-9,-7 -5.4,-4.4', 3.4, 3.4, SKIN, { w: .9 }) + limb('9,-7 5.6,-4.2', 3.4, 3.4, SKIN, { w: .9 }),
  side: (q, m) => (m.stand ? limb('0,-4 1,-1.2 4,-1', 4, 3.4, '#d9a87c') : limb('4,-3 11,-1 13,4', 4.4, 4, '#d9a87c') + limb('2,-2 8,0 8.5,6', 4.4, 4, '#d9a87c')) + S(spikes(-3, -17, 14.5, 15.5, .9, 5.9, 14), q.body) + S('2,-29.5 10,-28.5 16,-22 25,-18.4 25.4,-15 18,-11 15.5,-4 7,.4 0,-3 -1.5,-12 1,-21', SKIN) + prick(q, [[-8, -20], [-10, -11], [-3, -26], [-4, -14]])
    + g(earShape.hedgehog(q), `translate(2,-26) rotate(${m.flick || 0})`) + spec1(q, 13, -19) + eye(q, 13.2 + q.gap * .3, -18.8, INK, lidOf(q, m)) + dab(25.4, -17, 2.3, 2, INK) + (q.blush ? dab(9, -14.4, 2.4, 1.4, PEACH) : '') + (q.acc === 'bow' ? g(bow(q, 0, 0), 'translate(12,-9) scale(.75)') : ''),
  rest: q => S(spikes(1, -14, 16.5, 14, 2.7, 7.3, 14), q.body) + prick(q, [[4, -21], [-3, -23], [11, -15], [6, -12]]) + S('-19,-6 -13,-14 -5,-14 2,-9 1,-2 -8,.6 -16,-1', SKIN) + g(earShape.hedgehog(q), 'translate(-4,-14) scale(.9)') + L('-12,-7 -9.8,-5.6 -7.4,-7', .95) + dab(-19, -5.8, 2.2, 1.8, INK) + (q.blush ? dab(-7, -3.4, 2.4, 1.3, PEACH) : '') + limb('5,-2 -3,-1', 3.6, 3.4, SKIN, { w: .9 }) + (q.acc === 'bow' ? bow(q, 5, -5) : ''),
};
// asleep on the sofa: curled, slumped, folded, melted
const lying = (q, m) => S('-19,-7 -13,-15 0,-17.6 13,-15 20.5,-7 17,.2 0,1 -16,.2', q.body);
const HR = (q, m, x, y, t, s = '') => g((q.acc === 'badge' ? '' : neckwear(q, 11.4, 0)) + HEAD[q.sp](q, { ...m, shut: 1 }) + hat(q, 0) + (q.acc === 'bow' ? bow(q, 0, 13) : ''), `translate(${x},${y}) rotate(${t})`);
const REST = {
  cat: (q, m) => lying(q) + L('12,-12 7,-8 9,-1', .7) + HR(q, m, -9, -12.5, -8 - q.slouch * 8) + limb('19,-4 17,1 7,2 -3,1', 5, 4.2, q.body),
  fox: (q, m) => lying(q) + HR(q, m, -8, -13, -6 - q.slouch * 9) + g(foxTail(q, 'translate(0,0)'), 'translate(20,-1) rotate(-82) scale(1,1.1)'),
  bear: (q, m) => { const b = FRONT.bear(q, m); return g(b.s, 'scale(1.04,.92)') + HR(q, m, q.slouch * 5, -27, 9 + q.slouch * 9); },
  rabbit: (q, m) => O(17, -7, 4.4, 4.2, CREAM) + g(lying(q), 'scale(.92,1)') + L('11,-11 5,-7 7,-1', .7) + limb('8,-1 15,-.4', 4.6, 4.4, q.body) + HR(q, { ...m, droop: 62 + q.slouch * 14 }, -7, -12, -5),
  owl: (q, m) => { const b = FRONT.owl(q, m); return g(b.s, 'scale(1.1,.8)') + HR(q, m, 0, -21, q.slouch * 12 - 6); },
  deer: (q, m) => g(lying(q), 'translate(3,0) scale(1.05,.95)') + [[6, -12], [11, -9], [3, -8], [14, -5]].map(([x, y]) => dab(x, y, 1.3, 1.1, CREAM)).join('') + limb('10,-3 0,-1.2 8,-.2', 3.6, 3, q.body) + HR(q, m, -9, -13.5, -9 - q.slouch * 8),
  frog: (q, m) => S('-19,-4 -13,-13 0,-16 13,-13 20,-4 16,.4 -16,.4', q.body) + limb('12,-3 21,-4 23,.2', 4.4, 3, q.body) + HR(q, m, -4, -11, q.slouch * 8 - 4) + limb('-15,-2 -20,-.4', 3.6, 3, q.body) + limb('4,-1 -2,-.2', 3.6, 3, q.body),
};

// ---------- ten more species ----------
const cloud = (cx, cy, rx, ry, n, d) => { const o = []; for (let i = 0; i < n; i++) for (const [t, k] of [[0, 0], [.2, .8], [.5, 1.1], [.8, .8]]) { const a = (i + t) / n * 6.283 - 1.2; o.push({ x: cx + Math.cos(a) * (rx + d * k), y: cy + Math.sin(a) * (ry + d * k), c: t === 0 }); } return o; };
const face = q => q.sp === 'sheep' ? (q.mark % 2 ? '#5a3a2a' : q.body === '#d9a87c' ? CREAM : '#f2cfa9') : q.body;
const shellOf = q => ['#a8744f', '#4a5d8f', '#8c5b3a', OCHRE][q.mark] === q.body ? '#a8744f' : ['#a8744f', '#4a5d8f', '#8c5b3a', OCHRE][q.mark];
const bill = q => q.body === OCHRE || q.body === '#f5c86a' ? PEACH : OCHRE;
Object.assign(earShape, {
  mouse: q => O(0, 0, 8.8, 8.6, q.body) + F(ring(.2, .8, 5.6, 5.4), q.body === '#f2cfa9' ? PEACH : '#f2cfa9'),
  mouseBent: q => O(0, 0, 8.4, 8, q.body) + S('-6,-5 1,-9 8,-3 3,1.4 -3,.4', q.body, { w: .85 }),
  sheep: q => S('-1,3 5,-2 13,-1.6 16,3 11,6.6 3,6', face(q), { open: 1 }),
  sheepBent: q => S('-1,2 5,0 11,3 13,9.6 8,10 3,6', face(q), { open: 1 }),
  squirrel: q => S('-5,3 -4,-5 0,-12.6* 4.6,-5 5.4,4', q.body, { open: 1 }) + L('0,-12 -2.4,-16', .8) + L('.4,-12 1.4,-16.8', .8),
  squirrelBent: q => S('-5,3 -4,-5 2,-9* 5.4,-3 5.4,4', q.body, { open: 1 }) + L('2,-8.6 6.4,-10', .8),
  koala: q => S(cloud(0, 0, 7.4, 7, 8, 1.8), q.body) + F(ring(-.6, 1.6, 4.6, 4.4), q.body === CREAM ? '#f2cfa9' : CREAM),
  koalaBent: q => S(cloud(0, 1, 7, 5.6, 8, 1.8), q.body) + F(ring(-.6, 2.6, 4, 3), q.body === CREAM ? '#f2cfa9' : CREAM),
  elephant: q => S('-2,-6 6,-13 16,-11.6 20,-2 15,8.6 6,9 -2,5', q.body, { open: 1 }) + F('3,-5 8,-9 14,-7.6 16,-1 12,5.4 6,5.4', '#f2cfa9'),
  elephantBent: q => S('-2,-6 5,-11 14,-8 19,2 13,10 5,8.6 -2,5', q.body, { open: 1 }) + F('3,-4 8,-6 12,-3 13.6,3 9,6 5,5', '#f2cfa9'),
  panda: q => O(0, 0, 6.6, 6.4, q.body) + sheen(q, '-3.4,-3 -.6,-4.6 2.4,-4'), pandaBent: q => O(.8, 1, 6.2, 5.4, q.body) + sheen(q, '-2.4,-1.8 .4,-3.2 3,-2.6'),
});
// Black fur swallows its own outline, on the night wall above all, so it carries a line of light.
function sheen(q, pts) { return q.body === COAT.black ? L(pts, 1.1, '#8a8f9c') : ''; }
const ROUND = '-15,2 -13,-7 -7,-12 0,-12.6 7,-12 13,-7 15,2 12,9.4 5,12.4 -5,12.4 -12,9.4';
const cheeks = (q, x, y) => q.blush ? dab(-x, y, 2.5, 1.4, PEACH) + dab(x, y, 2.5, 1.4, PEACH) : '';
const whisk = (x, y, c = INK) => [-1, 1].map(k => L(`${k * x},${y} ${k * (x + 6)},${y - 1}`, .5, c) + L(`${k * x},${y + 2.4} ${k * (x + 5.6)},${y + 3.4}`, .5, c)).join('');
const trunk = (pts, q) => limb(pts, 7.4, 4.8, q.body);
Object.assign(HEAD, {
  penguin: (q, m) => S(ROUND, q.body) + F('0,-2.6 -4,-6.4 -10,-4.6 -11.6,2 -7.4,9 0,10.8 7.4,9 11.6,2 10,-4.6 4,-6.4', CREAM) + (q.coat === 2 ? F('-1.6,-12 1.6,-12 1.2,-5 -1,-5', OCHRE) : q.coat === 3 ? L('-11,-7.4 -6,-8.6', 1.5, OCHRE) + L('11,-7.4 6,-8.6', 1.5, OCHRE) : '') + tuft(q, 0, -12) + cheeks(q, 9, 6) + specs(q, 6.8, 1.2) + eyes(q, m, 6.8, 1.4, INK) + S(`-2.6,${4 - (m.up || 0)} 0,${2.6 - (m.up || 0)} 2.6,${4 - (m.up || 0)} 0,${7.8 - (m.up || 0)}*`, OCHRE, { w: .8 }),
  duck: (q, m) => S('-14,1.6 -12.4,-7 -6.6,-11.8 0,-12.4 6.6,-11.8 12.4,-7 14,1.6 11.4,9 5,11.8 -5,11.8 -11.4,9', q.body) + patchOn(q, 7.4, -1) + L('0,-12 -2,-16 -5,-16.6', 1) + (q.tuft ? L('1,-12 2,-17', 1) : '') + cheeks(q, 10.4, 5) + specs(q, 7.8, -.6) + pupils(q, m, 7.8, -.4) + S(`-6.6,${5.4 - (m.up || 0)} -3,${3 - (m.up || 0)} 3,${3 - (m.up || 0)} 6.6,${5.4 - (m.up || 0)} 4,${8.4 - (m.up || 0)} -4,${8.4 - (m.up || 0)}`, bill(q), { w: .85 }) + dab(-1.5, 4.4 - (m.up || 0), .5, .5, INK) + dab(1.5, 4.4 - (m.up || 0), .5, .5, INK),
  mouse: (q, m) => ears(q, m, 13, -9.5) + S('-13.4,2 -11.6,-5.6 -6,-9.8 0,-10.4 6,-9.8 11.6,-5.6 13.4,2 9.6,8.2 3,11.2 -3,11.2 -9.6,8.2', q.body) + patchOn(q, 6.8, 1) + tuft(q, 0, -9.8) + whisk(10.4, 5) + cheeks(q, 9.6, 6) + specs(q, 6.8, 1.6) + pupils(q, m, 6.8, 1.8) + dab(0, 6 - (m.up || 0), 1.9, 1.5, PEACH) + L(`-1.9,${6 - (m.up || 0)} 0,${7.6 - (m.up || 0)} 1.9,${6 - (m.up || 0)}`, .5),
  sheep: (q, m) => { const c = face(q), e = c === '#5a3a2a' ? PAPER : INK; return ears(q, m, 8.6, -2.4) + S('-10.6,-1 -9,-8 0,-10 9,-8 10.6,-1 8.4,7 4.6,11.4 -4.6,11.4 -8.4,7', c) + S(cloud(0, -9.4, 9, 3.4, 7, 3.8), q.body, { j: .5 }) + (e === INK ? cheeks(q, 7.4, 5.4) : '') + (q.acc === 'glasses' ? specs(q, 6, 1.4) + eyes(q, m, 6, 1.6, INK) : eyes(q, m, 6, 1.6, e)) + L(`-1.6,${6 - (m.up || 0)} 0,${7.4 - (m.up || 0)} 1.6,${6 - (m.up || 0)}`, .7, e); },
  squirrel: (q, m) => ears(q, m, 8.4, -9) + S('-16,3.4 -12.6,-6 -7,-11 0,-11.8 7,-11 12.6,-6 16,3.4 11.6,10 4,12.4 -4,12.4 -11.6,10', q.body) + patchOn(q, 7.8, 1) + F(`-7.6,${9.4} -4,${4.6 - (m.up || 0)} 0,${5.8 - (m.up || 0)} 4,${4.6 - (m.up || 0)} 7.6,${9.4} 0,11.8`, q.body === CREAM ? PAPER : CREAM) + tuft(q, 0, -11.4) + cheeks(q, 11.4, 6.4) + specs(q, 7.8, 1.4) + pupils(q, m, 7.8, 1.6) + nose(0, 5.2 - (m.up || 0), INK, .85),
  koala: (q, m) => ears(q, m, 15.4, -7) + S('-16,2 -14,-7 -7.6,-12 0,-12.6 7.6,-12 14,-7 16,2 13,9.6 5.6,12.6 -5.6,12.6 -13,9.6', q.body) + patchOn(q, 8.6, 0) + tuft(q, 0, -12.4) + cheeks(q, 11.6, 6) + specs(q, 8.6, .4) + pupils(q, m, 8.6, .6) + F(ring(0, 3.4 - (m.up || 0), 3.3, 4.9), INK, { j: .6 }),
  turtle: (q, m) => S('-13,2 -11.6,-6 -6,-10.4 0,-11 6,-10.4 11.6,-6 13,2 10,8.4 4,10.8 -4,10.8 -10,8.4', q.body) + patchOn(q, 7, 0, '#3f6652') + F('-10.6,6 0,6.4 10.6,6 6,10 -6,10', CREAM, { j: .5 }) + cheeks(q, 9.4, 4.6) + specs(q, 7.6, -.4) + pupils(q, m, 7.6, -.2) + dab(-1.3, 2.4, .5, .6, INK) + dab(1.3, 2.4, .5, .6, INK),
  seal: (q, m) => S('-15.6,2 -13.6,-7 -7,-11.8 0,-12.4 7,-11.8 13.6,-7 15.6,2 12.6,9.4 5,12 -5,12 -12.6,9.4', q.body) + (q.mark ? [[-6, -8], [5, -9], [9, -5], [-10, -4]].slice(q.mark - 1).map(([x, y]) => dab(x, y, 1.3, 1, q.body === CREAM ? '#d9a87c' : '#6f7689')).join('') : '') + patchOn(q, 8, 0) + O(-3.4, 6 - (m.up || 0), 4.2, 3.6, q.body === CREAM ? PAPER : CREAM, { w: .75 }) + O(3.4, 6 - (m.up || 0), 4.2, 3.6, q.body === CREAM ? PAPER : CREAM, { w: .75 }) + whisk(7, 5.4) + cheeks(q, 11.4, 5.4) + specs(q, 8, .4) + pupils(q, m, 8, .6) + dab(0, 3.2 - (m.up || 0), 2.2, 1.6, INK),
  elephant: (q, m) => ears(q, m, 11, -1) + S('-13.4,-1 -11.6,-9 -6,-12.4 0,-13 6,-12.4 11.6,-9 13.4,-1 10.4,6.6 5,9.4 -5,9.4 -10.4,6.6', q.body) + patchOn(q, 7.6, -1) + tuft(q, 0, -12.6) + cheeks(q, 9, 4.6) + eyes(q, m, 7.8, -.6, eyeCol(q)) + trunk(`0,1.4 ${q.side * -.4},9 ${q.side},14.6 ${q.side * 6.4},15`, q) + L('-2.6,6.4 2.4,6.2', .6) + L('-2.4,9.4 2.6,9.4', .6),
  panda: (q, m) => ears(q, m, 14.4, -9.6) + S('-20,3.4 -16.6,-7 -8.6,-11.8 0,-12.4 8.6,-11.8 16.6,-7 20,3.4 15.4,11 6,13.4 -6,13.4 -15.4,11', CREAM) + tuft(q, 0, -13) + g(F(ring(0, 0, 5, 6.2), q.body, { j: 1.3 }), 'translate(-9.2,2.4) rotate(30)') + g(F(ring(0, 0, 5, 6.2), q.body, { j: 1.3 }), 'translate(9.2,2.6) rotate(-30)') + cheeks(q, 14.6, 8.2) + eyes(q, m, 8.6, 2, PAPER) + dab(0, 5.4 - (m.up || 0), 2.6, 1.8, INK),
});
Object.assign(SIDE, {
  penguin: (q, m) => S('-13.4,2 -12,-7 -4,-12.4 4,-11.8 11,-6.4 13.6,1 11,8.6 2,12.4 -9,10.8', q.body) + F('13,-1.6 8.6,-6 3,-3.6 1.6,2 5,8.6 10.6,7.8', CREAM) + (q.coat === 3 ? L('3,-7.6 8,-8', 1.5, OCHRE) : '') + tuft(q, 0, -12) + spec1(q, 7.4, 0) + eye(q, 7.6, .4, INK, lidOf(q, m)) + S('12.6,-.6 20,2.6* 12.4,5.2', OCHRE, { w: .85 }),
  duck: (q, m) => S('12,.4 18,2 23.6,3.4 22,6.4 16,7.4 9.6,7', bill(q), { w: .9 }) + S('-13,2 -11.6,-7 -4,-12 4,-11.4 10.6,-6 12.8,1 10.6,8 2,11.8 -8.6,10.6', q.body) + patchSide(q, 6.6, -1) + L('-1,-12 -4,-15.6 -7,-15.4', 1) + spec1(q, 6.8, -.8) + eye(q, 7, -.6, q.acc === 'glasses' ? INK : eyeCol(q), lidOf(q, m)) + (q.blush ? dab(4.6, 5, 2.4, 1.4, PEACH) : '') + dab(16.6, 3.6, .55, .5, INK),
  mouse: (q, m) => g(earShape.mouse(q), 'translate(5,-10) scale(.8)') + S('-12.4,3 -11,-6 -4,-10.4 3,-9 10,-3 18,3.6 13.6,7.8 4,10.6 -8,10', q.body) + patchSide(q, 6.4, 0) + earAt(q, m, 1, -5, -9, earShape['mouse' + (q.bent >= 0 ? 'Bent' : '')](q)) + spec1(q, 7.2, .8) + eye(q, 7.4, 1, q.acc === 'glasses' ? INK : eyeCol(q), lidOf(q, m)) + dab(18, 3.4, 1.8, 1.5, PEACH) + L('11,6 6,9', .5) + L('10,5 4,6.6', .5),
  sheep: (q, m) => { const c = face(q), e = c === '#5a3a2a' ? PAPER : INK; return S('-9,-6 2,-8.4 9,-4 16,2.6 15.4,7.4 8,10.6 -3,9.6 -9,5', c) + S(cloud(-3.6, -6, 7.6, 4.8, 7, 3.6), q.body, { j: .5 }) + earAt(q, m, 0, 1.4, -1.6, earShape['sheep' + (q.bent >= 0 ? 'Bent' : '')](q)) + (q.acc === 'glasses' ? spec1(q, 8, .4) + eye(q, 8.2, .6, INK, lidOf(q, m)) : eye(q, 8.2, .6, e, lidOf(q, m))) + L('15.6,3.4 14,4.6', .7, e); },
  squirrel: (q, m) => g(earShape.squirrel(q), 'translate(5,-8.6) scale(.85)') + S('-13.4,3 -12,-6 -4,-11.6 4,-10.4 10,-5 15.4,1.6 14.6,7.4 7,11.6 -5,12.2 -12,9', q.body) + patchSide(q, 7.2, 0) + F('15,3 10,4 6,8 8,11 13.6,8', q.body === CREAM ? PAPER : CREAM, { j: .5 }) + earAt(q, m, 1, -3, -9, earShape['squirrel' + (q.bent >= 0 ? 'Bent' : '')](q)) + spec1(q, 7.4, 1) + eye(q, 7.8, 1.2, q.acc === 'glasses' ? INK : eyeCol(q), lidOf(q, m)) + nose(14.8, 2, INK, .85) + (q.blush ? dab(4, 6.6, 2.4, 1.4, PEACH) : ''),
  koala: (q, m) => S('-14,2 -12.6,-7 -5,-12.4 4,-11.8 11,-6.4 14.6,-.4 14.4,6.6 8,11.2 -2,12.6 -11,9.6', q.body) + patchSide(q, 6.4, -1) + F(ring(14, 1.8, 2.8, 4.4), INK, { j: .6 }) + earAt(q, m, 1, -6, -7.6, earShape['koala' + (q.bent >= 0 ? 'Bent' : '')](q)) + tuft(q, 4, -11) + spec1(q, 7, -.8) + eye(q, 7.2, -.6, q.acc === 'glasses' ? INK : eyeCol(q), lidOf(q, m)),
  turtle: (q, m) => S('-12,3 -10.6,-5 -3,-9.8 5,-9 12,-4 15.4,1.6 14,6.6 6,9.6 -5,10', q.body) + patchSide(q, 6, -2, '#3f6652') + F('15,3.4 6,5 -2,8 6,9 13.6,6.4', CREAM, { j: .5 }) + spec1(q, 7.4, -1.4) + eye(q, 7.6, -1.2, q.acc === 'glasses' ? INK : eyeCol(q), lidOf(q, m)) + dab(13.6, .4, .5, .6, INK) + (q.blush ? dab(5, 3.4, 2.2, 1.3, PEACH) : ''),
  seal: (q, m) => S('-13.4,3 -12,-6 -4,-12 4,-11.2 11,-6 16,0 16.6,5.4 11,9.6 2,12 -9,10.6', q.body) + (q.mark ? dab(-6, -4, 1.4, 1.1, '#6f7689') + dab(-3, -8, 1.1, .9, '#6f7689') : '') + patchSide(q, 7, -1) + S('10,2 15,.4 18.6,3.6 15.6,8 10,7.6', q.body === CREAM ? PAPER : CREAM, { w: .8 }) + spec1(q, 7, -.8) + eye(q, 7.2, -.6, q.acc === 'glasses' ? INK : eyeCol(q), lidOf(q, m)) + dab(17, 1.4, 2, 1.6, INK) + L('12,5 6,7', .5) + L('12.4,6.6 7,9.4', .5),
  elephant: (q, m) => trunk('9,2.4 16,7.4 22,4.6 22.4,-1.6', q) + S('-12,2 -11,-7 -4,-12.6 4,-12.4 10.6,-7.4 13,-1 11,6 5,10.4 -4,11.4 -10.4,8.6', q.body) + F('9.6,2 12.6,3 12,6 9,6.6', q.body, { j: .2 }) + L('13.6,3.6 12.4,7.4', .6) + L('16.6,5 16,9', .6) + earAt(q, m, 0, -1.6, 0, g(earShape['elephant' + (q.bent >= 0 ? 'Bent' : '')](q), 'scale(.92)')) + tuft(q, 3, -12) + eye(q, 7.4, -2, eyeCol(q), lidOf(q, m)) + (q.blush ? dab(5, 3, 2.4, 1.3, PEACH) : ''),
  panda: (q, m) => S('-17,3 -15,-7.6 -6,-13 4,-12.4 11.6,-7.4 15,-2 17.4,1.6 16.4,6.6 10,11.6 -2,13.6 -12.6,11', CREAM) + g(F(ring(0, 0, 4.6, 5.8), q.body, { j: 1.3 }), 'translate(6.6,1.6) rotate(-22)') + earAt(q, m, 1, -6, -10, earShape['panda' + (q.bent >= 0 ? 'Bent' : '')](q)) + tuft(q, 2, -12.5) + eye(q, 7.6, .8, PAPER, lidOf(q, m)) + dab(16.6, .8, 2.3, 1.8, INK) + (q.blush ? dab(3, 7.6, 2.4, 1.4, PEACH) : ''),
});
const squirrelTail = (q, t, k = 1) => g(S('-3,-2 8,1 17,-4 19,-15 16,-25 20,-33 27,-34 27,-42 17,-46 7,-40 5,-29 8,-19 5,-11 -3,-8', q.body) + F('10,-4 15,-10 14.6,-20 11.6,-28 14,-37 20,-40.6 11,-41 7.4,-32 10.6,-20', other(q), { j: .6 }) + (q.mark > 1 ? L('17,-13 12,-12', .8) + L('17,-19 12,-18', .8) : ''), `${t} scale(${k},1)`);
const webbed = (x, y, c = OCHRE) => S(`${x - 1.6},${y - 2.4} ${x + 1.6},${y - 2.4} ${x + 5},${y + .4}* ${x},${y - .3} ${x - 5},${y + .4}*`, c, { w: .8 });
const bamboo = (x, y, r) => g(limb('0,8 .4,-16', 2.8, 2.6, '#7fa087', { w: .85 }) + L('-1.6,1 1.8,1', .7) + L('-1.4,-7 1.8,-7', .7) + S('.4,-13 7,-19 12,-18.6* 7,-14', '#5d8a6e', { w: .75 }) + S('.2,-10 -6,-14.6 -10.4,-13* -5,-9.6', '#5d8a6e', { w: .75 }), `translate(${x},${y}) rotate(${r})`);
const shell = (q, pts, lines) => S(pts, shellOf(q)) + lines.map(l => L(l, .8)).join('');
Object.assign(FRONT, {
  penguin: (q, m) => ({ s: S(`-11,-25 ${-19 - (m.tail || 0)},-15 -20,-8* -13,-11`, q.body) + S('11,-25 19,-16 20.6,-9* 13,-11', q.body) + O(-5.4, -.4, 4.8, 2.3, OCHRE, { w: .85 }) + O(5.6, -.3, 4.8, 2.3, OCHRE, { w: .85 }) + S('-10,-28 -14.6,-15 -12.4,-4 -5,-.8 5,-.8 12.4,-4 14.6,-15 10,-28', q.body) + F('-7,-26 -10.4,-13 -6,-2.4 6,-2.4 10.4,-13 7,-26', CREAM) + satchel(q, -8, -22, 8, -13), h: -33 }),
  duck: (q, m) => ({ s: webbed(-6, 0, bill(q)) + webbed(6.4, 0, bill(q)) + S('-7,-20 -13,-13 -15.4,-6 -9,-1.4 9,-1.4 15.4,-6 13,-13 7,-20', q.body) + F('-7,-15 -9,-7 0,-3 9,-7 7,-15', q.body === CREAM ? PAPER : CREAM) + S(`-11.6,-15 ${-17.4 - (m.tail || 0)},-9 -17.6,-3.4* -11.4,-6`, q.body) + S('11.6,-15 17.4,-9 17.8,-3.6* 11.4,-6', q.body) + satchel(q, -8, -16, 8, -10), h: -26 }),
  mouse: (q, m) => ({ s: g(limb(`6,-2.4 15,-1 20,-6 17,-12 ${21 + (m.tail || 0)},-18`, 2.2, 1.4, '#f2cfa9', { w: .8 }), `scale(${q.side},1)`) + S('-5,-18 -9,-10 -9.6,-3 -5,0 5,0 9.6,-3 9,-10 5,-18', q.body) + F('-3.6,-16 -5.6,-8 -3,-2 3,-2 5.6,-8 3.6,-16', q.body === CREAM ? PAPER : CREAM) + O(-5.4, -.8, 3.8, 2, '#f2cfa9', { w: .85 }) + O(5.6, -.7, 3.8, 2, '#f2cfa9', { w: .85 }) + satchel(q, -5, -15, 7, -9) + limb('-6.6,-13 -6.6,-9 -2,-9.4', 3.2, 3.2, q.body) + limb('6.6,-13 6.6,-9 2.2,-9', 3.2, 3.2, q.body), h: -24 }),
  sheep: (q) => ({ s: limb('-6,-5 -6.4,-1.4', 4.4, 3.8, face(q)) + limb('6,-5 6.6,-1.4', 4.4, 3.8, face(q)) + S(cloud(0, -14.6, 13, 9.6, 9, 4), q.body, { j: .5 }) + L('-7,-11 -5,-9.6 -3,-11', .7) + L('4,-8 6,-6.6 8,-8', .7) + satchel(q, -8, -21, 9, -12), h: -30 }),
  squirrel: (q, m) => ({ s: squirrelTail(q, `translate(${q.side * 5},-1) rotate(${f2((m.tail || 0) * q.side)})`, q.side) + S('-5.6,-23 -10,-13 -11,-5 -6.4,0 6.4,0 11,-5 10,-13 5.6,-23', q.body) + F('-4,-21 -6.4,-12 -4,-3 4,-3 6.4,-12 4,-21', q.body === CREAM ? PAPER : CREAM) + O(-6.6, -1, 5, 2.6, q.body) + O(6.8, -.9, 5, 2.6, q.body) + satchel(q, -6, -19, 9, -11) + limb('-7.4,-17 -7.4,-12 -2.4,-12.4', 3.8, 3.8, q.body) + limb('7.4,-17 7.4,-12 2.4,-12', 3.8, 3.8, q.body), h: -30 }),
  koala: (q) => ({ s: S('-9,-24 -14,-14 -14.6,-5 -9,.2 0,.8 9,.2 14.6,-5 14,-14 9,-24', q.body) + F('-5,-22 -7.6,-12 0,-5 7.6,-12 5,-22', q.body === CREAM ? '#f2cfa9' : CREAM) + O(-8.4, -2.4, 5, 3.6, q.body) + O(8.8, -2.2, 5, 3.6, q.body) + L('-10,-3 -10,-.6', .6) + L('-7.4,-3 -7.4,-.6', .6) + L('7.6,-3 7.6,-.4', .6) + L('10.2,-3 10.2,-.4', .6) + limb('-10.6,-19 -13.4,-12 -6,-9.4', 5.4, 5, q.body) + limb('10.6,-19 13.4,-12 6.4,-9', 5.4, 5, q.body) + satchel(q, -7, -21, 8, -14), h: -31 }),
  turtle: (q) => ({ s: O(-10, -1.6, 4.8, 3, q.body) + O(10.4, -1.5, 4.8, 3, q.body) + shell(q, '-17,-7 -17.4,-17 -10,-25 0,-27 10,-25 17.4,-17 17,-7 10,-1.2 -10,-1.2', ['-16.6,-16 -11,-14', '16.6,-16 11,-14']) + S('-9,-23 -11,-12 -8,-3 0,-1.2 8,-3 11,-12 9,-23', CREAM, { w: .85 }) + L('-9.6,-15 0,-13.6 9.6,-15', .65) + L('-9.4,-8 0,-6.6 9.4,-8', .65) + limb('-11,-17 -18,-13 -19,-9', 5, 4.4, q.body) + limb('11,-17 18,-13 19.4,-9.4', 5, 4.4, q.body), h: -28 }),
  seal: (q, m) => ({ s: g(S('10,-6 18,-6 24,-13* 26,-7 31,-5* 24,.4 12,.6', q.body), `scale(${q.side},1)`) + S('-9,-27 -13,-14 -16.4,-4 -8,.6 8,.6 16.4,-4 13,-14 9,-27', q.body) + F('-6,-24 -8.6,-12 -8,-2 8,-2 8.6,-12 6,-24', q.body === CREAM ? PAPER : CREAM) + S(`-10,-14 -20,-6 ${-25 - (m.tail || 0)},.4* -14,.4 -8,-6`, q.body) + S('10,-14 19,-6 24,.6* 14,.6 8,-6', q.body), h: -33 }),
  elephant: (q) => ({ s: S('-10,-24 -15,-14 -16,-5 -14,-.4 -4,-.4 -3,-5 3,-5 4,-.4 14,-.4 16,-5 15,-14 10,-24', q.body) + (q.mark ? F('-6,-20 -8,-11 0,-7 8,-11 6,-20', other(q)) : '') + [-12, -9, -6, 6.4, 9.4, 12.4].map(x => dab(x, -1.6, 1.1, .9, CREAM)).join('') + limb('-11,-19 -15.6,-13 -14.6,-8', 6.4, 6, q.body) + limb('11,-19 15.6,-13 14.8,-8', 6.4, 6, q.body) + satchel(q, -8, -20, 7, -12), h: -32 }),
  panda: (q) => ({ s: S('-9,-25 -16.6,-16 -19.4,-6 -13,.4 0,1.2 13,.4 19.4,-6 16.6,-16 9,-25', CREAM) + F('-9,-25 -16,-17 -13,-14.6 0,-17 13,-14.6 16,-17 9,-25', q.body) + O(-15.4, -3, 6.4, 5.4, q.body) + O(15.8, -2.8, 6.4, 5.4, q.body) + dab(-16.4, -2.6, 3, 2.5, '#f2cfa9') + dab(16.8, -2.4, 3, 2.5, '#f2cfa9') + limb('-12,-20 -14.5,-13 -7,-10', 6.4, 6, q.body) + sheen(q, '-15.4,-18 -16.2,-14 -14,-10.4') + (q.held ? '' : bamboo(5, -8, 14)) + limb('12,-20 14.5,-13 6,-8.6', 6.4, 6, q.body) + sheen(q, '15.4,-18 16.2,-14 14,-10.2') + satchel(q, -8, -22, 8, -15), h: -33 }),
});
Object.assign(WORK, {
  penguin: (q, m) => ({ s: S('-8,-8 -16,-1* -13,1.4* -5,-2', q.body) + (m.stand ? limb('0,-2 5,-.6', 3.6, 3.2, OCHRE, { w: .85 }) : limb('3,-2 12,-1.6 14,-4', 3.8, 3.4, OCHRE, { w: .85 })) + S('-3,-27 -11,-18 -12.4,-7 -6,-.2 5,-.4 11,-8 10.4,-19 7,-27', q.body) + F('8,-25 10,-17 9.6,-8 4,-2 2,-12', CREAM), h: -31, x: 3 }),
  duck: (q, m) => ({ s: (m.stand ? webbed(1, 0, bill(q)) + webbed(6, 0, bill(q)) : limb('1,-2 3,4', 2, 1.8, bill(q), { w: .85 }) + webbed(4.4, 7.4, bill(q)) + limb('6,-2 9,2', 2, 1.8, bill(q), { w: .85 }) + webbed(10.6, 5.4, bill(q))) + S('0,-20 -8,-13 -19,-16* -19,-7 -12,-1 4,-.6 11,-7 10,-16 7,-21', q.body) + (q.mark ? L('-17,-12 -14,-10.6', .7) : ''), h: -26, x: 4 }),
  mouse: (q, m) => ({ s: limb(`-8,-3 -16,-1 -20,${-7 - (m.tail || 0)} -17,-13 -21,-19`, 2.2, 1.4, '#f2cfa9', { w: .8 }) + legs(m, '2,-2 8,-1 9,5 11.4,6', '3,-2 11,-2 12.4,2.6 15,2.8', 3.6, q.body) + S('0,-18 -7,-12 -10,-5 -7,.4 3,.6 7,-5 7,-13 5,-19', q.body), h: -24, x: 4 }),
  sheep: (q, m) => ({ s: (m.stand ? limb('-4,-5 -4.4,-1.4', 4, 3.6, face(q)) + limb('4,-5 4.6,-1.4', 4, 3.6, face(q)) : limb('3,-3 12,-3 13,4', 4, 3.6, face(q)) + limb('2,-2 8.6,-1 9,7', 4.2, 3.8, face(q))) + S(cloud(-2, -12, 10, 9, 8, 4), q.body, { j: .5 }) + L('-7,-11 -5,-9.6 -3,-11', .7) + L('-4,-6 -2,-4.6 0,-6', .7), h: -29, x: 5 }),
  squirrel: (q, m) => ({ s: squirrelTail(q, `translate(-5,-1) rotate(${f2(-(m.tail || 0))})`, -1) + legs(m, '2,-3 9,-2 10,5 12.6,6.4', '4,-3 12,-3 14,2 17,2.4', 4.6, q.body) + S('0,-23 -8,-16 -11.6,-7 -8,.4 3,.6 8,-6 8,-15 6,-23', q.body) + F('6,-21 7,-13 6,-6 3,-12', q.body === CREAM ? PAPER : CREAM), h: -29, x: 4 }),
  koala: (q, m) => ({ s: (m.stand ? '' : limb('4,-3 12,-5 16,-5', 6, 5.6, q.body)) + S('-2,-25 -11,-17 -14,-7 -9,.4 4,.6 10.6,-5 10.4,-16 6,-25', q.body) + (m.stand ? limb('-5,-5 -5,-1.6', 6.4, 6, q.body) + limb('4.6,-5 5,-1.6', 6.4, 6, q.body) : limb('1,-3 10,-2.6 15,-2.4', 6.4, 6, q.body)), h: -30, x: 4 }),
  turtle: (q, m) => ({ s: S('-15,-4 -21,-1* -14,-.6', q.body, { w: .85 }) + (m.stand ? limb('-4,-3 -4,-1.4', 5, 4.6, q.body) + limb('5,-3 5.6,-1.4', 5, 4.6, q.body) : limb('4,-2 11,-2 12.4,4', 5, 4.6, q.body) + limb('1,-2 7,0 7.6,6', 5, 4.6, q.body)) + S('0,-20 -4,-10 -3,-.6 6,-.4 10,-8 9,-20', CREAM) + shell(q, '3,-21 -7,-21 -16,-14 -18.4,-5 -13,-.4 1,-.6 4.4,-9', ['-9,-20 -7,-11 -10,-1', '-17,-9 -7,-11 3,-10']), h: -26, x: 7 }),
  seal: (q, m) => ({ s: S(`0,-25 -7,-14 -17,-8 -25,-9 -29,${-17 - (m.tail || 0)}* -33,-10 -31,-4* -20,.4 2,.8 9,-5 9.4,-16 7,-25`, q.body) + F('8,-23 9,-13 7,-3 0,-1 2,-12', q.body === CREAM ? PAPER : CREAM), h: -30, x: 4 }),
  elephant: (q, m) => ({ s: limb('-13,-9 -18,-6 -18,-1', 1.6, 1.4, q.body, { w: .85 }) + (m.stand ? '' : limb('4,-4 13,-5 17,-5', 7, 6.8, q.body)) + S('-2,-26 -12,-18 -15,-7 -10,.6 4,.8 12,-5 11.6,-16 7,-26', q.body) + (m.stand ? limb('-6,-5 -6,-1.8', 7.4, 7.2, q.body) + limb('5,-5 5.4,-1.8', 7.4, 7.2, q.body) : limb('2,-3 12,-2.8 16.4,-3', 7.6, 7.4, q.body) + dab(20, -4.6, 1, 1.1, CREAM) + dab(20.2, -1.8, 1, 1.1, CREAM)), h: -31, x: 3 }),
  panda: (q, m) => ({ s: O(-18, -5, 3.2, 3, CREAM) + (m.stand ? '' : limb('4,-4 14,-6 18,-7', 7.4, 7, q.body)) + S('-2,-26 -13.6,-19 -18.6,-8 -13,.6 4,1 13.5,-5 12.4,-16 7,-26', CREAM) + F('-2,-26 -11.6,-20 -9,-14.6 4,-13 12,-15 7,-26', q.body) + (m.stand ? limb('-6,-5 -6,-1.8', 7.4, 7, q.body) + limb('5,-5 5.4,-1.8', 7.4, 7, q.body) : limb('2,-3 13,-3 17,-3.4', 7.8, 7.4, q.body) + S('18,-8 22,-6 22,0 18,1.4 16.4,-3', q.body, { w: .9 }) + sheen(q, '4,-5.4 9,-5.6 14,-5.4')), h: -31, x: 3 }),
});
Object.assign(REST, {
  penguin: (q, m) => S('19,-7 27,-9* 28,-3* 20,-1', OCHRE, { w: .85 }) + S('-12,-3 -8,-14 4,-17 16,-13 23,-5 18,.4 -8,.6', q.body) + F('-8,-3 4,-3.6 18,-2.6 16,0 -6,0', CREAM) + S('2,-13 12,-9 17,-2* 6,-4', q.body) + HR(q, m, -11, -12.4, -8 - q.slouch * 8),
  duck: (q, m) => S('-18,-7 -14,-12 0,-13.4 11,-12 21,-17* 21,-7 15,.2 0,1 -15,.2', q.body) + S('2,-11 14,-9 17,-4* 6,-2.6 0,-6', q.body) + HR(q, m, -8, -15, -5 - q.slouch * 8),
  mouse: (q, m) => limb('12,-2 20,-1 23,-6 20,-10', 2.2, 1.4, '#f2cfa9', { w: .8 }) + g(lying(q, m), 'translate(1,0) scale(.78,.86)') + HR(q, m, -7, -10.6, -7 - q.slouch * 8),
  sheep: (q, m) => S(cloud(3, -8.6, 15.6, 6, 10, 4), q.body, { j: .5 }) + L('8,-9 10,-7.6 12,-9', .7) + L('4,-5 6,-3.6 8,-5', .7) + HR(q, m, -12, -10.4, -6 - q.slouch * 8),
  squirrel: (q, m) => g(lying(q, m), 'scale(.88,.95)') + HR(q, m, -8, -12.4, -6 - q.slouch * 8) + g(squirrelTail(q, 'translate(0,0)'), 'translate(21,0) rotate(-56) scale(.74,.66)'),
  koala: (q, m) => lying(q, m) + limb('13,-4 17,2 16.4,6', 5.4, 5, q.body) + HR(q, m, -7, -13, -6 - q.slouch * 9) + limb('2,-3 6,1 5.4,6.4', 5.2, 4.8, q.body),
  turtle: (q, m) => O(13, -1.4, 5, 2.8, q.body) + HR(q, m, -15, -8.4, -6 - q.slouch * 5) + shell(q, '-11,-2 -10,-12 -1,-19 9,-19 18,-12 20,-2 12,-.4 -6,-.4', ['0,-18 1,-9 -3,-1', '10,-18.6 11,-9 14,-1', '-10,-9 1,-9 11,-9 19,-8']),
  seal: (q, m) => S('-13,-3 -8,-14 5,-15.4 17,-8.6 24,-9 28,-16* 31.4,-9 34,-5* 24,-.4 8,.8 -10,.6', q.body) + F('-9,-3 4,-3.6 18,-3 10,0 -7,0', q.body === CREAM ? PAPER : CREAM) + S('0,-8 7,-4 9,1* 1,0', q.body) + HR(q, m, -13, -11.6, -6 - q.slouch * 8),
  elephant: (q, m) => limb('19,-8 24,-5 23,0', 1.6, 1.4, q.body, { w: .85 }) + g(lying(q, m), 'scale(1,1.04)') + limb('8,-1.6 14,-1', 5.6, 5.4, q.body) + g(HEAD.elephant(q, { ...m, shut: 1 }) + hat(q, 0), `translate(-9,-14.4) rotate(${f2(-4 - q.slouch * 6)}) scale(.94)`),
  panda: (q, m) => { const b = FRONT.panda({ ...q, held: 'none' }, m); return g(b.s, 'scale(1.04,.92)') + HR(q, m, -q.slouch * 5, -27, -9 - q.slouch * 9); },
});

// pose: front | sit | read | write | cal | rest ; mark: dot | ring
// m, all optional: breath 0..1, blink 0..1, nod, flick and tail in degrees or so, pen [x, y], bob, w the weight of the line.
// A resident comes in parts, so that only the part that moves is drawn again. Each part has
// at(m), its place, key(m), which changes when its lines do, and lines(m).
const CHIN = { fox: 15, deer: 14, rabbit: 12.4 };
export function figure(q, pose, mark) {
  const parts = [], hog = q.sp === 'hedgehog', side = pose !== 'front' && pose !== 'rest', up = (STEP[pose] || {})[q.sp] || 0, flip = pose === 'sit' ? q.side : 1;
  const add = (at, key, lines) => { const n = parts.length; parts.push({ at, key, lines: m => { pen(q.seed, m.w || 1.3); from(n * 200); return lines(m); } }); };
  const sq = m => `scale(${f2(q.fat * (1 - (m.breath || 0) * .008))},${f2((1 + (m.breath || 0) * .022) * q.size)})`, still = () => '';
  const lift = s => (flip < 0 ? 'scale(-1,1) ' : '') + (up ? `translate(0,${-up}) ` : '') + s, face = m => [m.blink || 0, m.flick || 0].join(), tail = m => String(m.tail || 0);
  if (pose === 'rest') add(m => `scale(${q.side},1) ${sq(m)}`, still, m => hog ? HOG.rest(q) + (q.hat ? g(HATS[q.hat](q.hc, 1), 'translate(6,-29) rotate(14) scale(.85)') : '') : REST[q.sp](q, m));
  else if (pose === 'front') {
    const look = m => ({ up: 1.1, ...m });
    if (hog) add(m => `rotate(${f2(q.tilt * .5)}) ${sq(m)}`, face, m => HOG.front(q, look(m)) + hat(q, 0) + holding(q, true));
    else {
      const h = FRONT[q.sp](q, {}).h;
      if (q.held && !HUG[q.sp]) add(still, still, () => holding(q, false));
      add(sq, tail, m => FRONT[q.sp](q, look(m)).s + holding(q, true));
      add(m => `translate(0,${f2(h * q.size - (m.breath || 0) * .8)}) rotate(${f2(q.tilt + (m.nod || 0))})`, face, m => neckwear(q, CHIN[q.sp] || 13, 0) + HEAD[q.sp](q, look(m)) + hat(q, 0) + bow(q, 0, q.sp === 'fox' ? 15.6 : 14));
    }
  } else {
    const stand = pose === 'cal', lean = stand ? -2 : pose === 'sit' ? q.slouch * 3 : LOW[q.sp] ? q.slouch * 2 : 5 + q.slouch * 4, arm = m => (m.pen || []).join();
    if (up) add(still, still, () => books(q, up));
    if (pose === 'sit' && q.held) add(() => lift('translate(25,.4) scale(.92)'), still, () => ITEMS[q.held](q.hc));
    if (hog) {
      const at = m => lift(sq(m) + ` rotate(${f2(lean * .5)})`);
      add(at, face, m => HOG.side(q, { ...m, stand }) + hat(q, 1)); add(at, arm, m => atWork(q, pose, m));
    } else {
      const B = WORK[q.sp](q, { stand });
      add(m => lift(sq(m)), tail, m => WORK[q.sp](q, { ...m, stand }).s + satchel(q, 4, -21, -4, -11));
      add(m => lift(`translate(${B.x},${f2(B.h * q.size - (m.breath || 0) * .8)}) rotate(${f2((stand ? -9 : lean) + (m.nod || 0))})`), face,
        m => neckwear(q, 11, 1) + SIDE[q.sp](q, m) + hat(q, 1) + (q.acc === 'bow' || q.acc === 'tie' ? g(bow(q, 0, 0), 'translate(5,13) scale(.8)') : ''));
      add(() => lift(''), arm, m => atWork(q, pose, m));
    }
  }
  if (mark) {
    const y = -(SPECIES[q.sp].up + hatTop(q)) * q.size - 8;
    add(m => m.bob ? `translate(0,${-m.bob})` : '', still, () => mark === 'dot' ? dab(0, y, 4.5, 4.5, RED) : S(ring(0, y, 3.8, 3.8), null, { col: RED, w: 1.45, j: .7 }));
  }
  return parts;
}
const hatTop = q => { const S0 = SPECIES[q.sp]; return q.hat && Math.abs(S0.hat[0]) < 8 && !FLAT.includes(q.sp) ? HATH[q.hat] * S0.hat[2] : 0; };
export const draw = (q, pose, mark, m = {}) => figure(q, pose, mark).map(p => g(p.lines(m), p.at(m))).join('');

// Head and shoulders. Made for 24 to 26 px, so the line, the hat and the glasses are heavier than in the room.
const WIDE = { rabbit: 50, deer: 52, elephant: 52, koala: 47, mouse: 45, hedgehog: 44, frog: 44, duck: 37, turtle: 38, penguin: 38, seal: 39 };
export function avatar(q, px = 26, ground = '#d3c0a1') {
  const tall = hatTop(q) * 1.2, w = (WIDE[q.sp] || 42) + tall * .7, h = SPECIES[q.sp].up + tall - 1;
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${px}" height="${px}" viewBox="${-w / 2} ${f2(-h)} ${w} ${w}">${ground ? `<rect x="-30" y="-100" width="60" height="110" fill="${ground}"/>` : ''}${draw({ ...q, tilt: 0, size: 1, fat: 1, small: 1 }, 'front', null, { w: 1.9 })}</svg>`;
}
