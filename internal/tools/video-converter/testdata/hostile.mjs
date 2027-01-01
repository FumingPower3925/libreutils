// Test harness: reads hostile containers with ../tool.js and says what came out
// and how long it took. Started under Node.js by TestHostileContainers.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const input = JSON.parse(readFileSync(0, 'utf8'));

const out = {};
for (const [name, c] of Object.entries(input.cases)) {
  const data = new Uint8Array(Buffer.from(c.b64, 'base64'));
  const before = process.memoryUsage().heapUsed;
  const start = performance.now();
  let error = '';
  let samples = [];
  try {
    const parsed = c.kind === 'mp4' ? tool.parseMP4(data) : tool.parseEBML(data);
    samples = parsed.tracks.map((t) => t.samples.length);
  } catch (err) {
    error = String(err.message);
  }
  out[name] = { ms: performance.now() - start, error, samples, heapMB: (process.memoryUsage().heapUsed - before) / (1024 * 1024) };
}
// An animated GIF holds at most 450 frames, however short each of them is.
const gif = (n) => {
  const frames = Array.from({ length: n }, () => ({ rgba: new Uint8Array(4), delayCs: 2 }));
  try {
    return { bytes: tool.encodeGIF(1, 1, frames).length, error: '' };
  } catch (err) {
    return { bytes: 0, error: String(err.message) };
  }
};
out.gif450 = gif(450);
out.gif451 = gif(451);

process.stdout.write(JSON.stringify(out));
