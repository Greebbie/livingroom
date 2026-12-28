// The words of the page in two languages. The Chinese in the source is the key,
// with {} where a value goes; en.js has the English. A Go test (internal/lang/page_test.go)
// makes sure that none is missing.
import en from './en.js';

let english = !/^zh/i.test(navigator.language);
export const isEn = () => english;
export function speak(name) {
  const was = english;
  if (name) english = name === 'en';
  document.documentElement.lang = english ? 'en' : 'zh-CN';
  if (was !== english) dispatchEvent(new Event('language')); // for what is not painted anew
}

// t`跟${name}说`, or t(CONSTANT). An entry may be a function where English counts differently.
export function t(s, ...v) {
  const key = typeof s === 'string' ? s : s.join('{}'), e = english && Object.hasOwn(en, key) ? en[key] : key;
  if (typeof e === 'function') return e(...v);
  return v.length ? e.split('{}').reduce((out, part, i) => out + v[i - 1] + part) : e;
}
export const comma = list => list.join(english ? ', ' : '、');
speak();
