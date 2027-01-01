import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const req = JSON.parse(readFileSync(0, 'utf8'));

const fromB64 = (s) => new Uint8Array(Buffer.from(s, 'base64'));
const toB64 = (u8) => Buffer.from(u8).toString('base64');
const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const rgba = fromB64(req.rgbaB64);
const matte = tool.parseHexColor(req.matteHex);
const bmp24 = tool.encodeBMP(req.bmpW, req.bmpH, rgba, 24, matte);
const bmp32 = tool.encodeBMP(req.bmpW, req.bmpH, rgba, 32, matte);
const dec24 = tool.decodeBMP(bmp24);
const dec32 = tool.decodeBMP(bmp32);

const ico = tool.buildICO(req.icoFrames.map((f) => ({ width: f.width, height: f.height, png: fromB64(f.png) })));
const zip = tool.buildZip(req.zipEntries.map((e) => ({ name: e.name, data: fromB64(e.data) })));

const out = {
  sniffs: req.sniffs.map((s) => tool.sniffFormat(fromB64(s))),
  colors: req.colors.map((c) => attempt(() => tool.parseHexColor(c))),
  resizes: req.resizes.map((r) => attempt(() => tool.calculateResize(r.srcW, r.srcH, r.opts))),
  filenames: req.filenames.map((f) => tool.outputFilename(f.name, f.target)),
  bmp24B64: toB64(bmp24),
  bmp32B64: toB64(bmp32),
  dec24B64: toB64(dec24.rgba),
  dec32B64: toB64(dec32.rgba),
  icoB64: toB64(ico),
  zipB64: toB64(zip),
};

process.stdout.write(JSON.stringify(out));
