// Test harness: answers the questions of tool_test.go about ../tool.js.
// Started under Node.js; the answers are compared with the Go engine.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const bytes = (b64) => new Uint8Array(Buffer.from(b64, 'base64'));
const b64 = (u8) => Buffer.from(u8.buffer, u8.byteOffset, u8.byteLength).toString('base64');

// Planar float32 audio travels as the channels one after another.
const audio = (b64text, channels) => {
  const all = new Float32Array(bytes(b64text).buffer.slice(0));
  const n = all.length / channels;
  return Array.from({ length: channels }, (_, c) => all.subarray(c * n, (c + 1) * n));
};
const pack = (ch) => {
  const out = new Float32Array(ch.length * ch[0].length);
  ch.forEach((c, i) => out.set(c, i * c.length));
  return b64(new Uint8Array(out.buffer));
};

const attempt = async (fn) => {
  try {
    return { value: await fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const stream = (s) => ({ ...s, packets: s.packets.map(bytes) });
const aac = (s) => ({ ...s, config: bytes(s.config), frames: s.frames.map(bytes) });

const out = {};
out.detects = request.detects.map((text) => tool.detect(bytes(text)));
out.resamples = await Promise.all(request.resamples.map((q) => attempt(() => pack(tool.resample(audio(q.pcm, q.channels), q.from, q.to, q.mode)))));
out.mixes = await Promise.all(request.mixes.map((q) => attempt(() => pack(tool.setChannels(audio(q.pcm, q.channels), q.want)))));
out.trims = await Promise.all(request.trims.map((q) => attempt(() => pack(tool.trim(audio(q.pcm, q.channels), q.rate, q.start, q.hasEnd ? q.end : null)))));
out.normalizes = await Promise.all(request.normalizes.map((q) => attempt(() => {
  const r = tool.normalize(audio(q.pcm, q.channels));
  return { pcm: pack(r.audio), gain: r.gain, silent: r.silent };
})));
out.quantizes = request.quantizes.map((q) => tool.quantize(q.v, q.bits));
out.wavs = await Promise.all(request.wavs.map((q) => attempt(() => b64(tool.encodeWAV(audio(q.pcm, q.channels), q.rate, q.bits)))));
out.flacs = await Promise.all(request.flacs.map((q) => attempt(() => b64(tool.encodeFLAC(audio(q.pcm, q.channels), q.rate, q.bits)))));
out.mp3s = await Promise.all(request.mp3s.map((q) => attempt(async () => b64(await tool.encodeMP3(audio(q.pcm, q.channels), q.rate, q.kbps)))));
out.packetSamples = request.packetSamples.map((p) => tool.opusPacketSamples(bytes(p)));
out.oggs = await Promise.all(request.oggs.map((q) => attempt(() => b64(tool.muxOgg(stream(q))))));
out.webms = await Promise.all(request.webms.map((q) => attempt(() => b64(tool.muxWebM(stream(q))))));
out.m4as = await Promise.all(request.m4as.map((q) => attempt(() => b64(tool.muxM4A(aac(q))))));
out.huffman = Array.from({ length: 34 }, (_, t) => tool.mp3Table(t));
out.window = tool.mp3WindowHalf();
out.tables = { mp3Bitrates: tool.MP3_BITRATES, mp3SampleRates: tool.MP3_SAMPLE_RATES, flacBlockSize: tool.FLAC_BLOCK_SIZE };

process.stdout.write(JSON.stringify(out));
