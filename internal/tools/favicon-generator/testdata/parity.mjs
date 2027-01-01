import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const req = JSON.parse(readFileSync(0, 'utf8'));

const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const fromB64 = (s) => new Uint8Array(Buffer.from(s, 'base64'));
const toB64 = (u8) => Buffer.from(u8).toString('base64');

const out = {
  ico: attempt(() => toB64(tool.buildICO(req.icoFrames.map((f) => ({ width: f.width, height: f.height, png: fromB64(f.png) }))))),
  zip: attempt(() => toB64(tool.buildZip(req.zipEntries.map((e) => ({ name: e.name, data: fromB64(e.data) }))))),
  manifests: req.manifests.map((m) => attempt(() => tool.buildManifest(m))),
  tags: req.tags.map((t) => tool.htmlTags(t.prefix, t.theme)),
  monograms: req.monograms.map((m) => attempt(() => { tool.validateMonogram(m); return true; })),
};

process.stdout.write(JSON.stringify(out));
