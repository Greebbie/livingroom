// Runs before anything else in every page and frame: time passes only when advance() says so.
(() => {
  let now = 0, n = 0, seed = 7;
  const due = new Map(), frame = requestAnimationFrame.bind(window), moved = new WeakMap();
  const later = every => (f, ms = 0, ...a) => { due.set(++n, { at: now + Math.max(1, +ms || 0), f: () => f(...a), every: every && Math.max(1, +ms || 0) }); return n; };
  window.setTimeout = later(false); window.setInterval = later(true);
  window.clearTimeout = window.clearInterval = id => { due.delete(id); };
  performance.now = () => now;
  Math.random = () => (seed = seed * 16807 % 2147483647) / 2147483647;
  // Two frames of the browser's own, for layout and for what is in view.
  window.painted = () => new Promise(done => frame(() => frame(done)));
  window.advance = async ms => {
    const to = now + ms;
    for (;;) {
      const next = [...due].filter(([, x]) => x.at <= to).sort((a, b) => a[1].at - b[1].at || a[0] - b[0])[0];
      if (!next) break;
      const [id, x] = next;
      now = x.at;
      if (x.every) x.at += x.every; else due.delete(id);
      x.f();
      await null;
    }
    now = to;
    for (const a of document.getAnimations()) { // CSS transitions go by the same clock
      a.pause();
      const at = (moved.get(a) || 0) + ms;
      moved.set(a, at);
      if (at >= a.effect.getComputedTiming().endTime) a.finish(); else a.currentTime = at;
    }
    for (const f of document.querySelectorAll('iframe')) await f.contentWindow.advance(ms);
  };
})();
