// Test harness: answers questions from tool_test.go about ../tool.js.
// Started under Node.js, which provides the same Web Crypto as a browser.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const hex = (bytes) => Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
const attempt = async (fn) => {
  try {
    return { value: await fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const parse = (text) => {
  const token = tool.parseToken(text);
  return {
    header: token.header,
    payload: token.payload,
    signature: token.signature,
    headerJSON: token.headerJSON,
    payloadJSON: token.payloadJSON,
    headerPretty: tool.prettyJSON(token.headerJSON),
    payloadPretty: tool.prettyJSON(token.payloadJSON),
    headerCompact: tool.compactJSON(token.headerJSON),
    signatureHex: hex(token.signatureBytes),
    algorithm: token.algorithm,
    critical: token.critical,
    signingInput: token.signingInput,
  };
};

const out = {};
out.algorithms = Object.keys(tool.ALGORITHMS).sort();
out.registered = tool.REGISTERED.map(([name, meaning]) => ({ name, meaning }));
out.clean = request.clean.map((text) => tool.cleanToken(text));
out.tokens = await Promise.all(request.tokens.map((text) => attempt(() => parse(text))));
out.json = request.json.map((text) => ({ pretty: tool.prettyJSON(text), compact: tool.compactJSON(text) }));
out.numbers = request.numbers.map((seconds) => ({
  span: tool.formatSpan(seconds),
  relative: tool.formatRelative(seconds),
  utc: seconds >= -62135596800 && seconds <= 253402300799 ? tool.formatUTC(seconds) : '',
}));
out.analyses = request.analyses.map(({ payload, nowMs }) => tool.analyze(payload, nowMs));
out.secrets = await Promise.all(request.secrets.map(({ text, base64url }) => attempt(() => hex(tool.parseSecret(text, base64url)))));
out.signs = await Promise.all(request.signs.map(({ alg, header, payload, key }) => attempt(() => tool.signToken(alg, header, payload, key))));
out.verifies = await Promise.all(request.verifies.map(async ({ token, secret, base64url, key }) => {
  const parsed = tool.parseToken(token);
  return tool.verifyToken(parsed, { secret, base64url, key });
}));

// Key pairs made by the script, and tokens it signs with them, for the
// engine to verify.
out.generated = [];
for (const alg of request.generate) {
  const header = JSON.stringify({ alg, typ: 'JWT' });
  const payload = request.payload;
  const result = await attempt(async () => {
    const pair = await tool.generateKeyPair(alg);
    const token = await tool.signToken(alg, header, payload, pair.privatePem);
    const own = await tool.verifyToken(tool.parseToken(token), { key: pair.publicPem });
    return { ...pair, token, own: own.state };
  });
  out.generated.push({ alg, ...result });
}
out.secretLengths = request.randomSecrets.map((alg) => tool.randomSecret(alg).length);
out.pem = tool.toPem('TEST', Uint8Array.from({ length: 100 }, (_, i) => i));

process.stdout.write(JSON.stringify(out));
