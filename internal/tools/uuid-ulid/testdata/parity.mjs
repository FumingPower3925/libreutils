// Test harness: runs Go-driven parity checks against ../tool.js under Node.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));
const req = JSON.parse(readFileSync(0, 'utf8'));

const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const gen = tool.createGenerator();
const monotonicV7 = req.monotonicV7Times.map((ms) => tool.formatUUID(gen.v7(ms)));
const monotonicULID = req.monotonicULIDTimes.map((ms) => tool.formatULID(gen.ulid(ms)));
const v4Samples = Array.from({ length: req.v4Count }, () => tool.formatUUID(tool.generateV4()));

const inspected = req.inspectInputs.map((input) => attempt(() => tool.inspect(input)));
const formatted = req.formatCases.map(({ uuid, style, uppercase }) =>
  attempt(() => tool.formatUUID(tool.parseUUID(uuid).bytes, { style, uppercase })),
);
const v5s = req.v5Cases.map(({ namespace, name }) =>
  attempt(() => tool.formatUUID(tool.generateV5(namespace, name))),
);
const uuidToUlid = req.uuidToUlid.map((input) => attempt(() => tool.uuidToULID(input)));
const ulidToUuid = req.ulidToUuid.map((input) => attempt(() => tool.ulidToUUID(input)));
const batches = req.batchCases.map(({ items, format }) => attempt(() => tool.formatBatch(items, format)));

process.stdout.write(JSON.stringify({
  alphabet: tool.CROCKFORD_ALPHABET,
  maxTimestampMs: tool.MAX_TIMESTAMP_MS,
  limits: tool.LIMITS,
  namespaces: tool.NAMESPACES,
  kinds: tool.KINDS,
  styles: tool.STYLES,
  exportFormats: tool.EXPORT_FORMATS,
  monotonicV7,
  monotonicULID,
  v4Samples,
  inspected,
  formatted,
  v5s,
  uuidToUlid,
  ulidToUuid,
  batches,
}));
