// The bridge to the desktop app. In a browser there is no such app: `shell.on`
// is false and every caller keeps its browser way of doing things.
import { t } from './i18n.js';

const native = globalThis.webkit?.messageHandlers?.external || globalThis.chrome?.webview;
const raw = text => native.postMessage(text);
const waiting = new Map(); // answers still to come, by request number
let n = 0, onpack = null, onroom = null, onvisit = null;

function send(op, fields = {}) { raw(JSON.stringify({ op, n: ++n, ...fields })); return n; }
function ask(op, fields) { return new Promise(done => waiting.set(send(op, fields), done)); }

export const shell = {
  on: !!native && typeof native.postMessage === 'function',
  // The page is ready to be told things. pack gets {preview} or {error}, room whether to be the higher one.
  ready(pack, room, visit) { onpack = pack; onroom = room; onvisit = visit; raw('wails:runtime:ready'); send('ready'); },
  height: h => { send('height', { height: Math.round(h) }); },
  hide: () => { send('hide'); },
  // These resolve to '' when the user changes their mind.
  // kind is 'archive', or nothing for a resident or a skill.
  pickFile: (title, kind) => ask('file', { title: title || '', kind: kind || '' }),
  // What decisions need; '' if the service was started elsewhere.
  token: () => ask('token'),
  // Into the owner's own programs; these resolve to '' or to what went wrong.
  openFile: path => ask('file-open', { path }),
  showFile: path => ask('file-show', { path }),
  // Opens a terminal in which the CLI of this name asks for the login.
  signIn: name => ask('sign-in', { name }),
  pickFolder: (from, title) => ask('folder', { path: from || '', title: title || '' }),
};

if (shell.on) {
  globalThis.livingroomShell = {
    pack: m => onpack?.(m),
    room: tall => onroom?.(tall),
    visit: id => onvisit?.(id), // a notification was clicked
    focus: () => dispatchEvent(new Event('focus')), // back in front; a WebView does not always say so
    answer(id, value) { waiting.get(id)?.(value); waiting.delete(id); },
  };
  document.documentElement.classList.add('shell');

  // Links leave for the real browser, downloads get a save dialog: a WebView has neither.
  addEventListener('click', ev => {
    const a = ev.target.closest?.('a[href]');
    if (!a) return;
    ev.preventDefault();
    if (a.hasAttribute('download')) send('save', { path: a.getAttribute('href'), name: a.getAttribute('download') });
    else send('open', { path: a.href });
  });
  // "Reload" and "Back" make no sense here. Copy and paste do.
  addEventListener('contextmenu', ev => {
    if (!ev.target.closest('input, textarea') && !String(getSelection())) ev.preventDefault();
  });

  // The walls of the room move the window; what can be clicked or pushed along there still can.
  const room = document.getElementById('room');
  let from = null;
  room.addEventListener('mousedown', ev => {
    from = ev.button === 0 && !room.classList.contains('panning') && !ev.target.closest('button') ? [ev.screenX, ev.screenY] : null;
  });
  addEventListener('mousemove', ev => {
    if (!from || !(ev.buttons & 1)) { from = null; return; }
    if (Math.hypot(ev.screenX - from[0], ev.screenY - from[1]) < 3) return;
    from = null; raw('wails:drag');
  });

  const x = document.createElement('button');
  x.id = 'hide';
  const words = () => x.setAttribute('aria-label', t`收起房间`);
  words(); addEventListener('language', words);
  x.addEventListener('click', shell.hide);
  room.append(x);
}
