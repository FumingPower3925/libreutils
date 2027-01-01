import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const cases = JSON.parse(readFileSync(0, 'utf8'));
const results = cases.map((c) => {
  const code = tool.encodeQR(c.text, c.level);
  const dec = tool.decodeMatrix(code.modules, code.size);
  return {
    version: code.version,
    size: code.size,
    level: code.level,
    mask: code.mask,
    modules: code.modules,
    decoded: dec.text,
    svgPath: tool.qrToSVGPath(code, 4),
  };
});

// Also verify RGBA image rendering + decodeRGBA round-trip in Node.
const sample = tool.encodeQR('https://libreutils.org', 'M');
const scale = 6;
const margin = 4;
const total = (sample.size + 2 * margin) * scale;
const rgba = new Uint8Array(total * total * 4);
for (let y = 0; y < total; y++) {
  const my = Math.floor(y / scale) - margin;
  for (let x = 0; x < total; x++) {
    const mx = Math.floor(x / scale) - margin;
    const dark = mx >= 0 && my >= 0 && mx < sample.size && my < sample.size && sample.modules[my * sample.size + mx];
    const p = (y * total + x) * 4;
    const v = dark ? 20 : 255;
    rgba[p] = v;
    rgba[p + 1] = v;
    rgba[p + 2] = v;
    rgba[p + 3] = 255;
  }
}
const rgbaRes = tool.decodeRGBA(rgba, total, total);

process.stdout.write(JSON.stringify({
  results,
  wifi: tool.formatWiFi('Home;5G', 'p:a\\s,s', 'WPA', true),
  vcard: tool.formatVCard({ name: 'Ada', org: 'Lab', phone: '+1', email: 'a@b.c', url: 'https://b.c' }),
  email: tool.formatEmail('a@b.c', 'Hi there!', 'Line 1\nLine 2'),
  rgbaDecoded: rgbaRes.text,
}));
