// Test harness: runs ../tool.js under Node.js for Go/JS parity verification.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const toU8 = (b64) => new Uint8Array(Buffer.from(b64, 'base64'));
const fromU8 = (u8) => Buffer.from(u8).toString('base64');

const inspects = request.inspects.map(({ data, override }) => {
  try {
    return { report: tool.inspect(toU8(data), override) };
  } catch (err) {
    return { error: String(err.message) };
  }
});

const converts = request.converts.map(({ data, sourceOverride, target, lineEnding }) => {
  try {
    const res = tool.convert(toU8(data), sourceOverride, target, lineEnding);
    return {
      result: {
        bytes: fromU8(res.bytes),
        sourceEncoding: res.sourceEncoding,
        targetEncoding: res.targetEncoding,
        lineEnding: res.lineEnding,
        lossyCount: res.lossyCount,
        lossyChars: res.lossyChars,
        decodedText: res.decodedText,
      },
    };
  } catch (err) {
    return { error: String(err.message) };
  }
});

const hexes = request.hexes.map((s) => {
  try {
    return { bytes: fromU8(tool.parseHex(s)) };
  } catch (err) {
    return { error: String(err.message) };
  }
});

const b64s = request.b64s.map((s) => {
  try {
    return { bytes: fromU8(tool.parseBase64(s)) };
  } catch (err) {
    return { error: String(err.message) };
  }
});

// Verify 100% byte-for-byte parity of Windows-1252 and ISO-8859-15 tables against Node's TextDecoder!
const allBytes = new Uint8Array(256);
for (let i = 0; i < 256; i++) allBytes[i] = i;
const tdWin1252 = new TextDecoder('windows-1252').decode(allBytes);
const tdISO15 = new TextDecoder('iso-8859-15').decode(allBytes);

process.stdout.write(JSON.stringify({ inspects, converts, hexes, b64s, tdWin1252, tdISO15 }));
