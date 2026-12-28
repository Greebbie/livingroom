// The roster: everybody by name, in a strip of paper at the top left of the room. It shares
// the room's scroll position, so the strip and the shelf always show the same people.
import { INK, RED, PAPER, PEACH, OCHRE, S, dab, pen, ring } from './pen.js';
import { avatar } from './animals.js';
import { edge } from './room.js';
import { t } from './i18n.js';

const MOST = 480, TAB = 27, ARROW = 15, HIGH = 37, SHUT = 23; // MOST stops short of the window
const chevron = d => `<svg width="7" height="11" viewBox="0 0 7 11" aria-hidden="true"><path d="${d < 0 ? 'M5.4 1.2 L1.8 5.6 L5.2 9.8' : 'M1.6 1.2 L5.2 5.6 L1.8 9.8'}" fill="none" stroke="${INK}" stroke-width="1.3" stroke-linecap="round" stroke-linejoin="round"/></svg>`;
const mark = kind => { pen(7); return `<svg class="mk" width="9" height="9" viewBox="-5 -5 10 10" aria-hidden="true">${kind === 'dot' ? dab(0, 0, 4, 4, RED) : S(ring(0, 0, 3.1, 3.1), PAPER, { col: RED, j: .5 })}</svg>`; };
// Somebody is writing: a pencil that moves with the one in the room.
const PENCIL = (pen(4), `<svg class="pc" width="12" height="12" viewBox="0 0 12 12" aria-hidden="true"><g>${S('1.4,10.6* 2.4,7.4* 8.6,1.2 10.8,3.4 4.6,9.6*', OCHRE, { w: .72, j: .4 })}${S('7.6,2.2* 9,1 11,3 9.8,4.4*', PEACH, { w: .6, j: .3 })}${dab(1.9, 10.1, .8, .8, INK)}</g></svg>`);

// What to put under the name: the title, or the first few words of what they are for,
// without when ("每天下班前") and for whom ("替你").
function roleOf(r) {
  const s = r.purpose.split(/[，,。；;：:（(]|\. |\.$/)[0].trim();
  return r.role || s.replace(/^每[天周月晚日早个][一二三四五六日天早晚上下中午班前]*/, '').replace(/^[替帮给][你我]/, '') || s;
}

export class Roster {
  // memory: { get(key), set(key, value) }; on: { open(id) }; label(r) says what somebody is doing.
  constructor(room, memory, on) {
    Object.assign(this, { room, memory, on, open: memory.get('roster') === 'open', entries: new Map(), max: 0 });
    const root = this.root = document.createElement('div');
    root.className = 'roster'; root.setAttribute('role', 'region'); 
    root.innerHTML = `<button class="tab" type="button"><b></b><i>${chevron(-1)}</i>${mark('dot')}</button><button class="ar" type="button">${chevron(-1)}</button><div class="win"><div class="row"></div></div><button class="ar" type="button">${chevron(1)}</button>`;
    [this.tab, this.left, this.right] = root.querySelectorAll('button');
    const words = () => { root.setAttribute('aria-label', t`居民名册`); this.left.setAttribute('aria-label', t`向左`); this.right.setAttribute('aria-label', t`向右`); this.tab.title = this.open ? t`收起名册` : t`展开名册`; };
    words(); addEventListener('language', words);
    this.win = root.querySelector('.win'); this.row = root.querySelector('.row');
    room.root.append(root);
    this.tab.onclick = () => { this.open = !this.open; memory.set('roster', this.open ? 'open' : 'shut'); this.fit(); };
    this.left.onclick = () => this.page(-1); this.right.onclick = () => this.page(1);
    this.win.addEventListener('scroll', () => { this.win.scrollLeft = 0; });
    this.row.addEventListener('keydown', ev => {
      const d = { ArrowLeft: -1, ArrowRight: 1 }[ev.key], all = [...this.row.children], i = all.indexOf(document.activeElement);
      if (!d || i < 0) return;
      ev.preventDefault(); all[Math.max(0, Math.min(all.length - 1, i + d))].focus({ preventScroll: true });
    });
    room.pan(root, () => this.open ? this.max : 0);
    room.onmove = () => this.place();
    room.entry = (i, range) => { const e = this.row.children[i]; return this.open && e ? range(e.offsetLeft, e.offsetLeft + e.offsetWidth, this.win.clientWidth, this.max, 2) : [0, 1]; };
  }

  set(list, label, selected) { // list is room.list, so that the marks are the same ones
    this.root.hidden = !list.length;
    const gone = new Map(this.entries);
    let changed = false;
    list.forEach((a, i) => {
      const r = a.r, role = roleOf(r), key = JSON.stringify([r.appearance, r.name, role, a.pose, a.mark]), says = label(r);
      let e = this.entries.get(r.id);
      gone.delete(r.id);
      if (!e) {
        this.entries.set(r.id, e = document.createElement('button'));
        e.type = 'button'; e.dataset.who = r.id; e.onclick = () => this.on.open(r.id);
        e.onmouseenter = () => this.room.say(e, this.root.offsetLeft + this.win.offsetLeft + e.offsetLeft + this.shift(), this.root.offsetTop + HIGH + 4);
        e.onmouseleave = e.onblur = () => this.room.hush();
        e.onfocus = () => { if (e.matches(':focus-visible')) { this.room.reveal([...this.row.children].indexOf(e)); e.onmouseenter(); } };
      }
      if (e.dataset.look !== key) {
        changed = true;
        const working = !a.mark && (a.pose === 'read' || a.pose === 'write' || a.pose === 'cal');
        e.dataset.look = key; e.className = 'en' + (a.pose === 'rest' ? ' dim' : '');
        e.innerHTML = `<span class="hd">${avatar(a.q, 26, null)}${a.mark ? mark(a.mark) : ''}</span><span class="tx"><b><span></span>${working ? PENCIL : ''}</b><em></em></span>`;
        e.querySelector('b span').textContent = r.name; e.querySelector('em').textContent = role;
        e.pencil = e.querySelector('.pc g');
      }
      e.classList.toggle('on', r.id === selected);
      if (e.dataset.tip !== says) { e.dataset.tip = says; e.setAttribute('aria-label', [r.name, role, says].filter(Boolean).join(t`，`)); }
      if (this.row.children[i] !== e) { changed = true; this.row.insertBefore(e, this.row.children[i] || null); }
    });
    for (const [id, e] of gone) { changed = true; e.remove(); this.entries.delete(id); }
    const n = list.length, waiting = list.some(a => a.mark);
    if (this.tab.firstElementChild.textContent !== String(n)) this.tab.firstElementChild.textContent = n;
    this.root.classList.toggle('waits', waiting);
    this.tab.setAttribute('aria-label', waiting ? t`名册：${n} 位居民，有待处理事项` : t`名册：${n} 位居民`);
    // Once, when the shelf first gets longer than the room, it shows that it is there.
    if (this.room.max > 0 && !this.memory.get('roster-shown')) { this.memory.set('roster-shown', '1'); if (!this.open) { this.open = changed = true; } }
    if (changed) this.fit();
  }

  fit() { // as wide as it needs to be, with arrows only when not everybody fits
    const { root, row, win } = this;
    root.classList.toggle('shut', !this.open); // first, or a closed row measures nothing
    root.classList.remove('tight');
    root.classList.toggle('tight', TAB + row.scrollWidth + 4 > MOST); // five fit without arrows
    const need = row.scrollWidth, over = TAB + need + 4 > MOST, w = this.open ? Math.min(MOST, TAB + need + 4) : TAB, h = this.open ? HIGH : SHUT;
    const inner = over ? MOST - TAB - ARROW * 2 - 3 : need;
    root.classList.toggle('over', over);
    root.style.width = w + 'px'; root.style.height = h + 'px'; win.style.width = inner + 'px';
    this.max = this.open ? Math.max(0, need - inner) : 0;
    root.querySelector('.edge')?.remove(); root.insertAdjacentHTML('afterbegin', edge(w, h, 9));
    this.tab.setAttribute('aria-expanded', this.open); this.tab.title = this.open ? t`收起名册` : t`展开名册`;
    this.place();
  }
  shift() { return -Math.round(this.room.p * this.max); }
  place() {
    this.row.style.transform = `translateX(${this.shift()}px)`;
    this.left.disabled = this.room.p <= .001; this.right.disabled = this.room.p >= .999;
  }
  page(d) { this.room.go(this.room.p + d * this.win.clientWidth * .8 / this.max, true); }
  frame(id, k) { // k is where the pencil in the room is, 0 or 1
    const g = this.open && this.entries.get(id)?.pencil;
    if (g && g.k !== k) { g.k = k; g.setAttribute('transform', k ? 'translate(1.2,-.6) rotate(9 2 10)' : ''); }
  }
}
