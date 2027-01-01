// Test harness: runs the conversion steps of ../tool.js that the browser
// normally does with WebCodecs, against a stand-in for the encoders that
// makes one packet for every frame of audio it is given.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));
const b64 = (u8) => Buffer.from(u8.buffer, u8.byteOffset, u8.byteLength).toString('base64');

const fed = { opus: 0, aac: 0 };
globalThis.AudioData = class {
  constructor(init) { this.numberOfFrames = init.numberOfFrames; this.data = init.data; }
  close() {}
};
globalThis.AudioEncoder = class {
  static async isConfigSupported(config) { return { supported: config.codec === 'opus' || config.codec === 'mp4a.40.2', config }; }
  constructor(init) { this.init = init; this.buffered = 0; this.encodeQueueSize = 0; this.state = 'unconfigured'; this.count = 0; }
  configure(config) {
    this.config = config;
    this.state = 'configured';
    this.frame = config.codec === 'opus' ? 960 : 1024;
    this.kind = config.codec === 'opus' ? 'opus' : 'aac';
  }
  emit() {
    this.count++;
    const body = this.kind === 'opus' ? Uint8Array.of(0xf8, this.count & 255, 1, 2, 3) : Uint8Array.of(0x21, this.count & 255, 7, 7);
    const meta = this.count === 1 ? { decoderConfig: { description: this.kind === 'opus'
      ? Uint8Array.of(...Buffer.from('OpusHead'), 1, this.config.numberOfChannels, 0x38, 0x01, 0x80, 0xbb, 0, 0, 0, 0, 0).buffer
      : Uint8Array.of(0x12, 0x10).buffer } } : undefined;
    this.init.output({ byteLength: body.length, copyTo: (to) => to.set(body) }, meta);
  }
  encode(data) {
    fed[this.kind] += data.numberOfFrames;
    this.buffered += data.numberOfFrames;
    while (this.buffered >= this.frame) { this.buffered -= this.frame; this.emit(); }
  }
  async flush() { if (this.buffered > 0) { this.buffered = 0; this.emit(); } }
  close() { this.state = 'closed'; }
};

const audio = (b64text, channels) => {
  const all = new Float32Array(new Uint8Array(Buffer.from(b64text, 'base64')).buffer);
  const n = all.length / channels;
  return Array.from({ length: channels }, (_, c) => all.subarray(c * n, (c + 1) * n));
};

const out = {};
out.support = await tool.canEncode();
out.converts = [];
for (const q of request.converts) {
  try {
    const r = await tool.convert({ channels: audio(q.pcm, q.channels), rate: q.rate }, q.options, null);
    out.converts.push({ value: { bytes: b64(r.bytes), rate: r.rate, channels: r.channels, seconds: r.seconds, details: r.details, notes: r.notes } });
  } catch (err) {
    out.converts.push({ error: String(err.message) });
  }
}
out.helpers = {
  stems: request.names.map((n) => tool.stem(n)),
  outputs: request.names.map((n) => tool.outputName(n, 'flac')),
  rates: request.rates.map(([target, wanted, source]) => tool.outputRate(target, wanted, source)),
  changes: request.sizes.map(([a, b]) => tool.changeText(a, b)),
  clocks: request.seconds.map((s) => tool.clock(s)),
  kHz: [8000, 11025, 44100, 48000, 22050].map((r) => tool.rateText(r)),
  sample: b64(tool.sampleTone()),
  zip: b64(tool.buildStoreZip(request.zip.map((e) => ({ name: e.name, data: Buffer.from(e.data, 'base64') })))),
  peaks: (() => { const p = tool.peaks(audio(request.peaks.pcm, 1), request.peaks.columns); return { low: Array.from(p.low), high: Array.from(p.high) }; })(),
};
process.stdout.write(JSON.stringify(out));
