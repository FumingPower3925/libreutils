// Test harness: runs the generated service worker against stand-ins for the
// browser's cache, network and clients, one scenario at a time, and reports
// what the worker did. The scenarios are described by site_test.go.
import { readFileSync } from 'node:fs';
import vm from 'node:vm';

const { script, scenarios } = JSON.parse(readFileSync(0, 'utf8'));
const ORIGIN = 'https://site.test';
const absolute = (key) => new URL(typeof key === 'string' ? key : key.url, ORIGIN).href;

class FakeResponse {
  constructor(body, init = {}) {
    this.body = body;
    this.status = init.status ?? 200;
    this.ok = this.status >= 200 && this.status < 300;
    this.type = init.type ?? 'basic';
    this.redirected = init.redirected ?? false;
    this.headers = init.headers ?? {};
    this.fromNetwork = false;
  }

  clone() {
    return Object.assign(new FakeResponse(this.body), this);
  }

  async blob() {
    return this.body;
  }

  static error() {
    return new FakeResponse(null, { status: 0, type: 'error' });
  }
}

class FakeRequest {
  constructor(url, init = {}) {
    this.url = absolute(url);
    this.method = init.method ?? 'GET';
    this.mode = init.mode ?? 'cors';
    this.cache = init.cache ?? 'default';
  }
}

async function run(scenario) {
  const stores = new Map(Object.entries(scenario.caches ?? {}).map(([name, entries]) => [
    name, new Map(Object.entries(entries).map(([key, body]) => [absolute(key), new FakeResponse(body)])),
  ]));
  const listeners = {};
  const log = [];
  const fetched = [];
  // A tab that is sent on asks this worker for its new page, and a worker
  // answers nothing before it is active: the navigation, and with it the
  // promise of navigate, ends only after the activate event has.
  let activate;
  const activated = new Promise((resolve) => { activate = resolve; });
  const windows = (scenario.windows ?? []).map((url) => ({
    url,
    navigate: (to) => {
      log.push(`navigate ${to}`);
      // Some tabs cannot be sent on: the browser may lack the method, or
      // the tab may be on its way out.
      const failure = (scenario.unreachable ?? {})[url];
      if (failure === 'throws') throw new TypeError('navigate is not a function');
      if (failure === 'rejects') return Promise.reject(new TypeError('the tab is gone'));
      return activated;
    },
  }));

  const context = {
    URL,
    URLSearchParams,
    Response: FakeResponse,
    Request: FakeRequest,
    Promise,
    self: {
      location: { origin: ORIGIN },
      addEventListener: (type, listener) => { listeners[type] = listener; },
      skipWaiting: async () => { log.push('skipWaiting'); },
      clients: {
        claim: async () => { log.push('claim'); },
        matchAll: async () => windows,
      },
    },
    caches: {
      keys: async () => Array.from(stores.keys()),
      delete: async (name) => stores.delete(name),
      open: async (name) => {
        if (!stores.has(name)) stores.set(name, new Map());
        const store = stores.get(name);
        return {
          match: async (key) => store.get(absolute(key)),
          put: async (key, response) => { store.set(absolute(key), response); },
        };
      },
    },
    fetch: async (request) => {
      const url = absolute(request);
      const path = new URL(url).pathname;
      fetched.push(`${path}${typeof request === 'object' && request.cache !== 'default' ? ` (${request.cache})` : ''}`);
      if (scenario.offline) throw new TypeError('offline');
      const answer = (scenario.network ?? {})[path] ?? {};
      const response = new FakeResponse(answer.body ?? `network ${path}`, answer);
      response.fromNetwork = true;
      return response;
    },
  };
  vm.runInNewContext(script, context);

  // dispatch delivers an event and waits for everything the worker promised.
  const dispatch = async (type, properties = {}) => {
    const event = { ...properties, waited: 0, waitUntil(promise) { this.waited++; this.pending.push(promise); }, respondWith(promise) { this.response = promise; }, pending: [] };
    const outcome = { handled: false, waitedDuringDispatch: 0 };
    listeners[type](event);
    outcome.waitedDuringDispatch = event.waited; // before anything asynchronous ran
    let timer;
    const stuck = new Promise((resolve, reject) => {
      timer = setTimeout(() => reject(new Error(`the ${type} event never ended`)), 2000);
    });
    try {
      if (event.response) {
        outcome.handled = true;
        const response = await event.response;
        Object.assign(outcome, { status: response.status, body: response.body, type: response.type, redirected: response.redirected });
      }
      await Promise.race([Promise.all(event.pending), stuck]);
    } catch (err) {
      outcome.error = String(err.message ?? err);
    } finally {
      clearTimeout(timer);
    }
    if (type === 'activate') activate();
    return outcome;
  };

  const results = [];
  for (const step of scenario.steps) {
    if (step.event === 'fetch') {
      const request = new FakeRequest(step.url, { method: step.method, mode: step.mode });
      results.push(await dispatch('fetch', { request }));
    } else if (step.event === 'message') {
      results.push(await dispatch('message', { data: step.data }));
    } else {
      results.push(await dispatch(step.event));
    }
  }

  const caches = {};
  for (const [name, store] of stores) {
    caches[name] = {};
    for (const [key, response] of store) {
      caches[name][new URL(key).pathname] = { body: response.body, redirected: response.redirected, status: response.status };
    }
  }
  return { results, log, fetched, caches };
}

const out = [];
for (const scenario of scenarios) out.push(await run(scenario));
process.stdout.write(JSON.stringify(out));
