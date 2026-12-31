// Test harness: answers questions from tool_test.go about ../tool.js.
// Started under Node.js, which provides the same Web Crypto API as a browser.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const attempt = async (fn) => {
  try {
    return { value: Buffer.from(await fn()).toString('base64') };
  } catch (err) {
    return { error: String(err.message) };
  }
};
// Buffers handed out by Node.js often sit in the middle of a larger shared
// allocation, which is exactly the case a careless DataView would get wrong.
const bytes = (base64) => Buffer.from(base64, 'base64');

const sealed = [];
for (const c of request.seal) {
  sealed.push(await attempt(() => tool.encryptWithWebCrypto(bytes(c.plaintext), c.password, c.iterations ?? undefined)));
}
const opened = [];
for (const c of request.open) {
  opened.push(await attempt(() => tool.decryptWithWebCrypto(bytes(c.envelope), c.password)));
}

process.stdout.write(JSON.stringify({
  constants: {
    magic: tool.MAGIC,
    version: tool.VERSION,
    kdf: tool.KDF_PBKDF2_SHA256,
    iterations: tool.ITERATIONS,
    minIterations: tool.MIN_ITERATIONS,
    maxIterations: tool.MAX_ITERATIONS,
    headerSize: tool.HEADER_SIZE,
    overhead: tool.HEADER_SIZE + tool.TAG_SIZE,
    maxFileBytes: tool.MAX_FILE_BYTES,
  },
  sealed,
  opened,
  sniffed: request.sniff.map((base64) => tool.sniffText(bytes(base64))),
  base64: request.base64.map((base64) => tool.toBase64(tool.fromBase64(base64)) === base64),
}));
