// Test harness: the edges of ../tool.js that need a browser that is not there.
// Started under Node.js by TestEncoderEdges.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));

const out = {};

// Samples that are not numbers become silence.
out.quantizes = [
  tool.quantize(NaN, 16),
  tool.quantize(Infinity, 16),
  tool.quantize(-Infinity, 24),
  tool.quantize(0.5, 16),
];
const wav = tool.encodeWAV([Float32Array.of(NaN, Infinity, -Infinity, 0.5)], 8000, 16);
out.wavSamples = Array.from(new Int16Array(wav.buffer, wav.byteOffset + 44, 4));

// An encoder that throws must not leave the AudioData it was given open.
let created = 0;
let closed = 0;
globalThis.AudioData = class {
  constructor() { created++; }
  close() { closed++; }
};
globalThis.AudioEncoder = class {
  constructor() { this.state = 'unconfigured'; this.encodeQueueSize = 0; }
  configure() { this.state = 'configured'; }
  encode() { throw new Error('the encoder is broken'); }
  async flush() {}
  close() { this.state = 'closed'; }
};
out.encode = { error: '' };
try {
  await tool.encodeWith({ codec: 'opus', sampleRate: 48000, numberOfChannels: 1 }, [new Float32Array(4800)], 0);
} catch (err) {
  out.encode.error = String(err.message);
}
out.encode.created = created;
out.encode.closed = closed;

process.stdout.write(JSON.stringify(out));
