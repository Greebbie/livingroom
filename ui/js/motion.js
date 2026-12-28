// How everybody moves. The drawings change at most twelve times a second and are held in
// between; the easing is in the spacing of these tables. Each resident keeps an own time,
// from the seed, so no two pencils move in step.
// Only whoever works keeps moving. The others hold still and blink now and then: a room
// that lives on a desktop all day may not cost anything while nothing happens in it.
export const SHUT = [.5, 1, 1, .5]; // a blink, drawing by drawing
const LINE = [[0, 0], [1, -1], [2, 0], [3, -1], [3, 0], [4, -1], [5, 0], [5, 0], [3, -2], [1, -2]]; // a written line, then the hand goes back
const hold = (n, v) => Array(n).fill(v);
const LOOKUP = [-2, -5, -7, ...hold(16, -8), -6, -3, -1], SCAN = [1, 1, 2, 2, 3, 3, 3, 2, 1];
const cue = (f, at, seq) => f >= at && f < at + seq.length ? seq[f - at] : 0;
export const works = pose => pose === 'read' || pose === 'write' || pose === 'cal';

// f is the number of the drawing, or -1 when nothing may move.
export function motion(q, pose, f) {
  if (!works(pose)) return {};
  if (f < 0) return { work: 0 };
  const t = f + q.seed % 4099, every = (n, spread) => t % (n + q.seed % spread), b = every(112, 31);
  const m = { blink: Math.max(cue(b, 6, SHUT), cue(b, 61, SHUT), cue(b, 69, SHUT)) }; // once, and later twice
  if (pose === 'read') {
    const w = t % 96; // three lines of the page, then a thought
    m.nod = w < 54 ? SCAN[Math.floor(w % 18 / 2)] : 0; m.work = w < 54 ? w >> 3 & 1 : 0;
  } else {
    const w = t % 132;
    m.pen = w < 60 || (w >= 84 && w < 114) ? LINE[w % 10] : LINE[0];
    m.nod = cue(w, 60, LOOKUP); m.work = m.pen[0] >> 1 & 1;
  }
  return m;
}
