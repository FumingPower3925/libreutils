// Test harness: runs the two blocking head scripts of the site against
// stand-ins for the browser, and reports what they did.
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const request = JSON.parse(readFileSync(0, 'utf8'));
const read = (name) => readFileSync(new URL(`../assets/${name}`, import.meta.url), 'utf8');

const redirects = request.redirects.map(({ hash, tools }) => {
  let target = null;
  vm.runInNewContext(read('legacy-redirect.js'), {
    location: { hash, replace: (to) => { target = to; } },
    document: { currentScript: { dataset: { tools } } },
    URLSearchParams,
  });
  return target;
});

const themes = request.themes.map(({ storage, broken }) => {
  const store = new Map(Object.entries(storage));
  const denied = () => { throw new Error('storage is switched off'); };
  const localStorage = broken
    ? { getItem: denied, setItem: denied, removeItem: denied }
    : {
      getItem: (key) => (store.has(key) ? store.get(key) : null),
      setItem: (key, value) => { store.set(key, String(value)); },
      removeItem: (key) => { store.delete(key); },
    };
  const dataset = {};
  let error = null;
  try {
    vm.runInNewContext(read('theme-init.js'), { localStorage, document: { documentElement: { dataset } } });
  } catch (err) {
    error = String(err);
  }
  return { theme: dataset.theme ?? null, storage: Object.fromEntries(store), error };
});

process.stdout.write(JSON.stringify({ redirects, themes }));
