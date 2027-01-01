// Test harness: answers questions from tool_test.go about ../tool.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const hex = (bytes) => Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('');
const attempt = async (fn) => {
  try {
    return { value: await fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const out = {};
out.algorithms = tool.ALGORITHMS;
out.secrets = await Promise.all(request.secrets.map((s) => attempt(() => {
  const { bytes, canonical } = tool.decodeSecret(s);
  return { hex: hex(bytes), canonical };
})));
out.hotp = await Promise.all(request.hotp.map((c) => attempt(() => {
  const { bytes } = tool.decodeSecret(c.secret);
  return tool.hotp(bytes, c.counter, c.digits, c.alg);
})));
out.totp = await Promise.all(request.totp.map((c) => attempt(() => {
  const { bytes } = tool.decodeSecret(c.secret);
  return tool.totpWindow(bytes, c.unix, c.period, c.digits, c.alg);
})));
out.uris = await Promise.all(request.uris.map((u) => attempt(() => tool.parseURI(u))));
out.builds = await Promise.all(request.builds.map((b) => attempt(() => tool.buildURI(b))));

process.stdout.write(JSON.stringify(out));
