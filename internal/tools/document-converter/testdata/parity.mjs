// Test harness: answers the questions of tool_test.go about ../tool.js.
// Started under Node.js; the answers are compared with the Go engine.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const b64 = (bytes) => Buffer.from(bytes).toString('base64');
const fromB64 = (text) => new Uint8Array(Buffer.from(text, 'base64'));

const attempt = async (fn) => {
  try {
    return { value: await fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

// strip is the canonical form the two sides are compared in: what Go leaves
// out as empty is left out here, and picture bytes are Base64.
const strip = (x) => {
  if (x instanceof Uint8Array) return b64(x);
  if (Array.isArray(x)) return x.map(strip);
  if (x && typeof x === 'object') {
    const out = {};
    for (const [k, v] of Object.entries(x)) {
      if (v === false || v === 0 || v === '' || v === null || v === undefined || (Array.isArray(v) && v.length === 0)) continue;
      out[k] = strip(v);
    }
    return out;
  }
  return x;
};
const canon = (doc) => {
  const { notes, ...rest } = doc;
  return strip(rest);
};

const inline = (i) => ({ text: i.text || '', bold: !!i.bold, italic: !!i.italic, underline: !!i.underline, code: !!i.code, link: i.link || '' });
const revive = (b) => ({
  kind: b.kind,
  level: b.level || 0,
  inlines: (b.inlines || []).map(inline),
  text: b.text || '',
  lang: b.lang || '',
  blocks: (b.blocks || []).map(revive),
  items: (b.items || []).map((item) => (item || []).map(revive)),
  start: b.start || 0,
  rows: (b.rows || []).map((row) => (row || []).map((cell) => (cell || []).map(inline))),
  header: !!b.header,
  image: b.image ? { data: fromB64(b.image.data), mime: b.image.mime, width: b.image.width, height: b.image.height, alt: b.image.alt || '' } : null,
});
const unDoc = (d) => ({ title: d.title || '', author: d.author || '', blocks: (d.blocks || []).map(revive), notes: [], noText: !!d.noText });

const out = {};
out.reads = await Promise.all(request.reads.map(({ name, data }) => attempt(() => {
  const doc = tool.readDocument(fromB64(data), name);
  return { doc: canon(doc), notes: doc.notes };
})));
out.writes = await Promise.all(request.writes.map(({ doc, format, pageSize }) => attempt(async () => {
  const result = await tool.convertDocument(unDoc(doc), format, { pageSize, store: true });
  return { data: b64(result.data), notes: result.notes };
})));
// What the browser writes without store is deflated: the Go reader takes it back.
out.deflated = await Promise.all(request.deflate.map(({ doc, format, pageSize }) => attempt(async () => {
  const result = await tool.convertDocument(unDoc(doc), format, { pageSize, store: false });
  return { data: b64(result.data) };
})));
out.stats = request.stats.map((doc) => tool.docStats(unDoc(doc)));
out.samples = Object.fromEntries(Object.entries(tool.SAMPLES).map(([key, text]) => [key, { text, ...attemptSync(() => canon(tool.readDocument(new TextEncoder().encode(text), '')))}]));

function attemptSync(fn) {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
}

process.stdout.write(JSON.stringify(out));
