import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const input = JSON.parse(readFileSync(0, 'utf8'));
const fromB64 = (s) => new Uint8Array(Buffer.from(s, 'base64'));
const toB64 = (u8) => Buffer.from(u8).toString('base64');

const avcC = fromB64(input.avcC);
const mp4 = tool.muxMP4({
  width: 854,
  height: 480,
  videoConfig: avcC,
  videoSamples: [
    { timestampUs: 0, durationUs: 41_667, isKeyframe: true, data: new Uint8Array([0, 0, 0, 4, 0x65, 1, 2, 3]) },
    { timestampUs: 41_667, durationUs: 41_667, isKeyframe: false, data: new Uint8Array([0, 0, 0, 3, 0x41, 4, 5]) },
    { timestampUs: 83_334, durationUs: 41_667, isKeyframe: true, data: new Uint8Array([0, 0, 0, 4, 0x65, 6, 7, 8]) },
  ],
  hasAudio: true,
  audioCodec: 'opus',
  audioRate: 48000,
  audioChannels: 2,
  audioConfig: tool.buildOpusHead(2, 48000),
  audioSamples: [
    { timestampUs: 0, durationUs: 20_000, isKeyframe: true, data: new Uint8Array([0xfc, 0x10, 0x20, 0x30]) },
    { timestampUs: 20_000, durationUs: 20_000, isKeyframe: true, data: new Uint8Array([0xfc, 0x40, 0x50, 0x60]) },
  ],
});

const webm = tool.muxWebM({
  width: 640,
  height: 360,
  videoCodecId: 'V_VP9',
  videoSamples: [
    { timestampUs: 0, durationUs: 40_000, isKeyframe: true, data: new Uint8Array([0x82, 0x49, 0x83, 0x42, 1, 2]) },
    { timestampUs: 40_000, durationUs: 40_000, isKeyframe: false, data: new Uint8Array([0x86, 3, 4, 5]) },
    { timestampUs: 1_040_000, durationUs: 40_000, isKeyframe: true, data: new Uint8Array([0x82, 0x49, 0x83, 0x42, 6, 7]) },
  ],
  hasAudio: true,
  audioRate: 48000,
  audioChannels: 2,
  audioSamples: [
    { timestampUs: 0, durationUs: 20_000, isKeyframe: true, data: new Uint8Array([0xfc, 0xaa, 0xbb]) },
    { timestampUs: 20_000, durationUs: 20_000, isKeyframe: true, data: new Uint8Array([0xfc, 0xcc, 0xdd]) },
  ],
});

const wav = tool.encodeWAV(new Int16Array(input.pcm), 48000, 2);
const ogg = tool.muxOggOpus([
  { data: new Uint8Array([0xf8, 0xff, 0xfe, 1]), samples48k: 960 },
  { data: new Uint8Array([0xf8, 0xff, 0xfe, 2]), samples48k: 960 },
], 2, 48000);
tool.verifyOggOpus(ogg);

const gifFrames = input.gifFrames.map((f) => ({ rgba: fromB64(f.rgba), delayCs: f.delayCs }));
const gif = tool.encodeGIF(input.gifWidth, input.gifHeight, gifFrames);

const mp4Info = tool.inspectVideo(fromB64(input.mp4));
const webmInfo = tool.inspectVideo(fromB64(input.webm));
const gifInfo = tool.inspectVideo(gif);
const aviSniff = tool.sniffContainer(fromB64(input.aviHeaderB64));
const targets = input.targetCases.map((tc) => tool.computeTarget(tc));

let corruptError = '';
try {
  tool.inspectVideo(new TextEncoder().encode('not a video file'));
} catch (err) {
  corruptError = err.message;
}

process.stdout.write(JSON.stringify({
  mp4B64: toB64(mp4),
  webmB64: toB64(webm),
  wavB64: toB64(wav),
  oggB64: toB64(ogg),
  gifB64: toB64(gif),
  mp4Info,
  webmInfo,
  gifInfo,
  aviSniff,
  targets,
  corruptError,
}));
