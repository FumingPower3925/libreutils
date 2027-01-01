// Video Converter and Compressor: zero-dependency pure-JS twin of
// pkg/tools/videoconv combined with a browser-local WebCodecs pipeline.

const MAX_FILE_BYTES = 512 * 1024 * 1024;
const MAX_CONTAINER_DEPTH = 32;
const MAX_SAMPLES_PER_TRACK = 1_000_000;
const MAX_TRACKS = 32;
const MAX_TOTAL_SAMPLES = 1_000_000; // all tracks of one MP4 together
const MAX_GIF_DURATION_SEC = 30.0;
const MAX_GIF_DIMENSION = 480;
const MAX_GIF_FPS = 15;
const MAX_GIF_FRAMES = 450; // MAX_GIF_DURATION_SEC x MAX_GIF_FPS
const TINY_PAYLOAD_BYTES = 7_200_000;

const latin1Decoder = new TextDecoder('latin1');
const asciiEncoder = new TextEncoder();

function toU8(view) {
  if (view instanceof Uint8Array) return view;
  if (ArrayBuffer.isView(view)) return new Uint8Array(view.buffer, view.byteOffset, view.byteLength);
  if (view instanceof ArrayBuffer) return new Uint8Array(view);
  return new Uint8Array(0);
}

function readAscii(bytes, start, end) {
  return latin1Decoder.decode(bytes.subarray(start, end));
}

function u16BE(b, o) {
  return (b[o] << 8) | b[o + 1];
}

function u32BE(b, o) {
  return (((b[o] << 24) >>> 0) | (b[o + 1] << 16) | (b[o + 2] << 8) | b[o + 3]) >>> 0;
}

function u64BE(b, o) {
  return u32BE(b, o) * 0x100000000 + u32BE(b, o + 4);
}

function u16LE(b, o) {
  return b[o] | (b[o + 1] << 8);
}

function u32LE(b, o) {
  return (b[o] | (b[o + 1] << 8) | (b[o + 2] << 16) | ((b[o + 3] << 24) >>> 0)) >>> 0;
}

function putU16BE(b, o, v) {
  b[o] = (v >>> 8) & 0xff;
  b[o + 1] = v & 0xff;
}

function putU32BE(b, o, v) {
  b[o] = (v >>> 24) & 0xff;
  b[o + 1] = (v >>> 16) & 0xff;
  b[o + 2] = (v >>> 8) & 0xff;
  b[o + 3] = v & 0xff;
}

function putU16LE(b, o, v) {
  b[o] = v & 0xff;
  b[o + 1] = (v >>> 8) & 0xff;
}

function putU32LE(b, o, v) {
  b[o] = v & 0xff;
  b[o + 1] = (v >>> 8) & 0xff;
  b[o + 2] = (v >>> 16) & 0xff;
  b[o + 3] = (v >>> 24) & 0xff;
}

function concatBytes(parts) {
  let total = 0;
  for (let i = 0; i < parts.length; i++) total += parts[i].length;
  const out = new Uint8Array(total);
  let off = 0;
  for (let i = 0; i < parts.length; i++) {
    out.set(parts[i], off);
    off += parts[i].length;
  }
  return out;
}

function roundFPS(v) {
  if (!Number.isFinite(v) || v <= 0) return 0;
  return Math.round(v * 100) / 100;
}

function evenDim(v) {
  if (v < 2) return 2;
  return v % 2 === 0 ? v : v + 1;
}

function clampInt(v, lo, hi) {
  if (v < lo) return lo;
  if (v > hi) return hi;
  return v;
}

function isHEVCCodec(codec) {
  return codec === 'hvc1' || codec === 'hev1' || codec === 'V_MPEGH/ISO/HEVC' || codec === 'hevc';
}

function hex2(v) {
  return v.toString(16).padStart(2, '0');
}

// --- Container Sniffing & Target Calculator ----------------------------------

export function sniffContainer(bytes) {
  const data = toU8(bytes);
  if (data.length < 4) {
    return {
      container: 'unknown',
      label: 'Unknown',
      supported: false,
      reason: 'File is too short to be a valid video container.',
    };
  }
  if (data.length >= 6) {
    const sig = readAscii(data, 0, 6);
    if (sig === 'GIF87a' || sig === 'GIF89a') {
      return { container: 'gif', label: 'GIF', supported: true, reason: '' };
    }
  }
  if (data.length >= 12 && readAscii(data, 0, 4) === 'RIFF' && readAscii(data, 8, 12) === 'AVI ') {
    return {
      container: 'avi',
      label: 'AVI',
      supported: false,
      reason: 'AVI containers are not supported by browser WebCodecs. Convert the file to MP4 or WebM first.',
    };
  }
  if (data[0] === 0x1a && data[1] === 0x45 && data[2] === 0xdf && data[3] === 0xa3) {
    const docType = sniffEBMLDocType(data);
    if (docType === 'webm') return { container: 'webm', label: 'WebM', supported: true, reason: '' };
    return { container: 'mkv', label: 'MKV', supported: true, reason: '' };
  }
  if (data.length >= 12 && readAscii(data, 4, 8) === 'ftyp') {
    const brand = readAscii(data, 8, 12);
    if (brand === 'qt  ') return { container: 'mov', label: 'MOV', supported: true, reason: '' };
    return { container: 'mp4', label: 'MP4', supported: true, reason: '' };
  }
  if (data.length >= 8) {
    const boxType = readAscii(data, 4, 8);
    if (boxType === 'moov' || boxType === 'mdat' || boxType === 'wide' || boxType === 'free' || boxType === 'skip' || boxType === 'pnot') {
      return { container: 'mov', label: 'MOV', supported: true, reason: '' };
    }
  }
  return {
    container: 'unknown',
    label: 'Unknown',
    supported: false,
    reason: 'Unrecognized video format. Supported containers are MP4, WebM, MOV, MKV and GIF.',
  };
}

export function inspectVideo(bytes) {
  const data = toU8(bytes);
  if (data.length > MAX_FILE_BYTES) {
    throw new Error(`File exceeds the ${Math.round(MAX_FILE_BYTES / (1024 * 1024))} MiB limit.`);
  }
  const sniffed = sniffContainer(data);
  const info = {
    container: sniffed.container,
    label: sniffed.label,
    supported: sniffed.supported,
    unsupportedReason: sniffed.reason || '',
    width: 0,
    height: 0,
    durationSec: 0,
    fps: 0,
    hasVideo: false,
    hasAudio: false,
    videoCodec: '',
    audioCodec: '',
    audioSampleRate: 0,
    audioChannels: 0,
    videoSampleCount: 0,
    audioSampleCount: 0,
    byteSize: data.length,
  };
  if (!sniffed.supported) {
    throw new Error(sniffed.reason);
  }

  if (sniffed.container === 'mp4' || sniffed.container === 'mov') {
    const parsed = parseMP4(data);
    info.durationSec = parsed.durationSec;
    for (const tr of parsed.tracks) {
      if (tr.kind === 'video' && !info.hasVideo) {
        info.hasVideo = true;
        info.width = tr.width;
        info.height = tr.height;
        info.videoCodec = tr.codec;
        info.videoSampleCount = tr.samples.length;
        if (tr.durationSec > info.durationSec) info.durationSec = tr.durationSec;
        if (tr.durationSec > 0 && tr.samples.length > 0) {
          info.fps = roundFPS(tr.samples.length / tr.durationSec);
        }
        if (isHEVCCodec(tr.codec)) {
          info.supported = false;
          info.unsupportedReason = 'HEVC / H.265 video is not supported by browser WebCodecs decoders.';
        }
      } else if (tr.kind === 'audio' && !info.hasAudio) {
        info.hasAudio = true;
        info.audioCodec = tr.codec;
        info.audioSampleRate = tr.sampleRate;
        info.audioChannels = tr.channels;
        info.audioSampleCount = tr.samples.length;
        if (tr.durationSec > info.durationSec) info.durationSec = tr.durationSec;
      }
    }
    if (!info.hasVideo && !info.hasAudio) {
      throw new Error('No video or audio tracks found in container.');
    }
    return info;
  }

  if (sniffed.container === 'webm' || sniffed.container === 'mkv') {
    const parsed = parseEBML(data);
    info.durationSec = parsed.durationSec;
    for (const tr of parsed.tracks) {
      if (tr.kind === 'video' && !info.hasVideo) {
        info.hasVideo = true;
        info.width = tr.width;
        info.height = tr.height;
        info.videoCodec = tr.codec;
        info.videoSampleCount = tr.samples.length;
        if (tr.durationSec > info.durationSec) info.durationSec = tr.durationSec;
        if (info.durationSec > 0 && tr.samples.length > 0) {
          info.fps = roundFPS(tr.samples.length / info.durationSec);
        }
        if (isHEVCCodec(tr.codec)) {
          info.supported = false;
          info.unsupportedReason = 'HEVC / H.265 video is not supported by browser WebCodecs decoders.';
        }
      } else if (tr.kind === 'audio' && !info.hasAudio) {
        info.hasAudio = true;
        info.audioCodec = tr.codec;
        info.audioSampleRate = tr.sampleRate;
        info.audioChannels = tr.channels;
        info.audioSampleCount = tr.samples.length;
        if (tr.durationSec > info.durationSec) info.durationSec = tr.durationSec;
      }
    }
    if (!info.hasVideo && !info.hasAudio) {
      throw new Error('No video or audio tracks found in container.');
    }
    return info;
  }

  if (sniffed.container === 'gif') {
    const gifInfo = inspectGIF(data);
    info.hasVideo = true;
    info.width = gifInfo.width;
    info.height = gifInfo.height;
    info.durationSec = gifInfo.durationSec;
    info.videoCodec = 'gif';
    info.videoSampleCount = gifInfo.frameCount;
    if (gifInfo.durationSec > 0 && gifInfo.frameCount > 0) {
      info.fps = roundFPS(gifInfo.frameCount / gifInfo.durationSec);
    }
    return info;
  }

  throw new Error(`Unsupported container: ${sniffed.container}`);
}

export function computeTarget(input) {
  const mode = input.mode || 'mp4';
  const preset = input.preset || 'balanced';
  const resolution = input.resolution || 'original';
  const fpsCap = Number(input.fpsCap) || 0;
  const durationSec = Number(input.durationSec) || 0;

  if (mode === 'wav' || mode === 'ogg') {
    const abr = (preset === 'compact' || preset === 'tiny') ? 96_000 : 128_000;
    return {
      width: 0,
      height: 0,
      fps: 0,
      videoBitrate: 0,
      audioBitrate: abr,
      keepAudio: true,
      gifExceeded: false,
      warning: '',
    };
  }

  const srcW = Math.floor(Number(input.srcWidth) || 0);
  const srcH = Math.floor(Number(input.srcHeight) || 0);
  if (srcW <= 0 || srcH <= 0) {
    throw new Error('Source video dimensions must be positive.');
  }

  let srcFPS = Number(input.srcFps);
  if (!Number.isFinite(srcFPS) || srcFPS <= 0) srcFPS = 30;

  let maxShort = 0;
  let maxLong = 0;
  switch (resolution) {
    case '1080p': maxShort = 1080; maxLong = 1920; break;
    case '720p': maxShort = 720; maxLong = 1280; break;
    case '480p': maxShort = 480; maxLong = 854; break;
    case '360p': maxShort = 360; maxLong = 640; break;
    case 'original': break;
    default: throw new Error(`Unknown resolution cap "${resolution}".`);
  }

  let scale = 1.0;
  if (maxShort > 0) {
    const shortSide = Math.min(srcW, srcH);
    const longSide = Math.max(srcW, srcH);
    if (shortSide > maxShort) scale = Math.min(scale, maxShort / shortSide);
    if (longSide > maxLong) scale = Math.min(scale, maxLong / longSide);
  }
  if (mode === 'gif') {
    const longSide = Math.max(srcW, srcH);
    if (longSide > MAX_GIF_DIMENSION) scale = Math.min(scale, MAX_GIF_DIMENSION / longSide);
  }

  const outW = evenDim(Math.round(srcW * scale));
  const outH = evenDim(Math.round(srcH * scale));

  let outFPS = srcFPS;
  if (fpsCap > 0 && fpsCap < outFPS) outFPS = fpsCap;
  if (mode === 'gif' && outFPS > MAX_GIF_FPS) outFPS = MAX_GIF_FPS;
  outFPS = roundFPS(outFPS);

  if (mode === 'gif') {
    const exceeded = durationSec > MAX_GIF_DURATION_SEC;
    return {
      width: outW,
      height: outH,
      fps: outFPS,
      videoBitrate: 0,
      audioBitrate: 0,
      keepAudio: false,
      gifExceeded: exceeded,
      warning: exceeded
        ? `Animated GIF export is capped at 30 seconds (this video is ${durationSec.toFixed(1)} seconds). Choose MP4 or WebM for longer videos.`
        : '',
    };
  }

  const keepAudio = Boolean(input.hasAudio) && !Boolean(input.stripAudio);
  let bppf = 0.08;
  let audioBps = 96_000;
  switch (preset) {
    case 'high': bppf = 0.14; audioBps = 128_000; break;
    case 'balanced': bppf = 0.08; audioBps = 96_000; break;
    case 'compact': bppf = 0.04; audioBps = 64_000; break;
    case 'tiny': bppf = 0.04; audioBps = 64_000; break;
    default: throw new Error(`Unknown preset "${preset}".`);
  }
  if (!keepAudio) audioBps = 0;

  const codecFactor = mode === 'webm' ? 0.85 : 1.0;
  let videoBps = clampInt(Math.round(outW * outH * outFPS * bppf * codecFactor), 150_000, 12_000_000);

  if (preset === 'tiny') {
    const dur = Math.max(durationSec, 1.0);
    const totalBudgetBps = Math.floor((TINY_PAYLOAD_BYTES * 8.0) / dur);
    const tinyVideoBps = Math.max(120_000, totalBudgetBps - audioBps);
    if (tinyVideoBps < videoBps) videoBps = tinyVideoBps;
  }

  return {
    width: outW,
    height: outH,
    fps: outFPS,
    videoBitrate: videoBps,
    audioBitrate: audioBps,
    keepAudio,
    gifExceeded: false,
    warning: '',
  };
}

// --- ISO-BMFF MP4/MOV Parser & 2-Pass MP4 Muxer ------------------------------

function readBoxHeader(data, pos, end) {
  if (pos + 8 > end) throw new Error('Corrupt MP4: truncated box header.');
  const size32 = u32BE(data, pos);
  const type = readAscii(data, pos + 4, pos + 8);
  let bodyStart = pos + 8;
  let size;
  if (size32 === 0) {
    size = end - pos;
  } else if (size32 === 1) {
    if (pos + 16 > end) throw new Error('Corrupt MP4: truncated 64-bit box header.');
    size = u64BE(data, pos + 8);
    bodyStart = pos + 16;
    if (size < 16) throw new Error('Corrupt MP4: invalid 64-bit box size.');
  } else {
    if (size32 < 8) throw new Error('Corrupt MP4: invalid box size.');
    size = size32;
  }
  if (size > end - pos) throw new Error(`Corrupt MP4: box "${type}" extends beyond container.`);
  return { type, bodyStart, boxEnd: pos + size };
}

function walkESDS(b, p, end, depth) {
  if (depth > 8) return null;
  while (p + 2 <= end) {
    const tag = b[p++];
    let size = 0;
    for (let i = 0; i < 4; i++) {
      if (p >= end) return null;
      const v = b[p++];
      size = (size << 7) | (v & 0x7f);
      if ((v & 0x80) === 0) break;
    }
    if (p + size > end) return null;
    const payload = b.subarray(p, p + size);
    if (tag === 0x03) {
      if (payload.length < 3) return null;
      const flags = payload[2];
      let off = 3;
      if (flags & 0x80) off += 2;
      if ((flags & 0x40) && off < payload.length) off += 1 + payload[off];
      if (flags & 0x20) off += 2;
      if (off < payload.length) {
        const found = walkESDS(payload, off, payload.length, depth + 1);
        if (found) return found;
      }
    } else if (tag === 0x04) {
      if (payload.length > 13) {
        const found = walkESDS(payload, 13, payload.length, depth + 1);
        if (found) return found;
      }
    } else if (tag === 0x05) {
      return payload.slice();
    }
    p += size;
  }
  return null;
}

export function parseMP4(bytes) {
  const data = toU8(bytes);
  if (data.length < 8) throw new Error('Corrupt MP4: file shorter than 8 bytes.');
  if (data.length > MAX_FILE_BYTES) throw new Error('MP4 exceeds size limit.');

  const out = { brand: '', timescale: 0, durationSec: 0, tracks: [] };
  const budget = { samples: MAX_TOTAL_SAMPLES };
  let sawMoov = false;
  let pos = 0;
  while (pos < data.length) {
    const { type, bodyStart, boxEnd } = readBoxHeader(data, pos, data.length);
    if (type === 'ftyp' && boxEnd - bodyStart >= 4) {
      out.brand = readAscii(data, bodyStart, bodyStart + 4);
    } else if (type === 'moov') {
      sawMoov = true;
      parseMoov(data, bodyStart, boxEnd, out, 1, budget);
    }
    pos = boxEnd;
  }
  if (!sawMoov) throw new Error('Corrupt MP4: missing moov box.');
  return out;
}

function parseMoov(data, start, end, out, depth, budget) {
  if (depth > MAX_CONTAINER_DEPTH) throw new Error('Corrupt MP4: box nesting too deep.');
  let pos = start;
  while (pos < end) {
    const { type, bodyStart, boxEnd } = readBoxHeader(data, pos, end);
    if (type === 'mvhd') {
      const body = data.subarray(bodyStart, boxEnd);
      if (body.length >= 20) {
        if (body[0] === 0) {
          out.timescale = u32BE(body, 12);
          const dur = u32BE(body, 16);
          if (out.timescale > 0) out.durationSec = dur / out.timescale;
        } else if (body[0] === 1 && body.length >= 32) {
          out.timescale = u32BE(body, 20);
          const dur = u64BE(body, 24);
          if (out.timescale > 0) out.durationSec = dur / out.timescale;
        }
      }
    } else if (type === 'trak') {
      if (out.tracks.length >= MAX_TRACKS) throw new Error('Corrupt MP4: too many tracks.');
      const tr = parseTrak(data, bodyStart, boxEnd, depth + 1, budget);
      if (tr.kind === 'video' || tr.kind === 'audio') out.tracks.push(tr);
    }
    pos = boxEnd;
  }
}

function parseTrak(data, start, end, depth, budget) {
  if (depth > MAX_CONTAINER_DEPTH) throw new Error('Corrupt MP4: trak nesting too deep.');
  const tr = {
    id: 0, kind: '', codec: '', codecString: '', timescale: 0, durationSec: 0,
    width: 0, height: 0, sampleRate: 0, channels: 0, config: null, samples: [],
  };
  let tkhdW = 0;
  let tkhdH = 0;
  const stbl = {
    codec: '', codecString: '', width: 0, height: 0, sampleRate: 0, channels: 0,
    config: null, stts: [], stsc: [], sampleSize: 0, sampleCount: 0, stsz: [],
    offsets: [], stss: new Set(), hasStss: false,
  };

  let pos = start;
  while (pos < end) {
    const { type, bodyStart, boxEnd } = readBoxHeader(data, pos, end);
    if (type === 'tkhd') {
      const body = data.subarray(bodyStart, boxEnd);
      if (body.length >= 84 && body[0] === 0) {
        tr.id = u32BE(body, 12);
        tkhdW = u32BE(body, 76) >>> 16;
        tkhdH = u32BE(body, 80) >>> 16;
      } else if (body.length >= 96 && body[0] === 1) {
        tr.id = u32BE(body, 20);
        tkhdW = u32BE(body, 88) >>> 16;
        tkhdH = u32BE(body, 92) >>> 16;
      }
    } else if (type === 'mdia') {
      parseMdia(data, bodyStart, boxEnd, tr, stbl, depth + 1);
    }
    pos = boxEnd;
  }

  if (!tr.kind) return tr;
  tr.codec = stbl.codec;
  tr.codecString = stbl.codecString;
  tr.config = stbl.config;
  if (tr.kind === 'video') {
    tr.width = stbl.width > 0 ? stbl.width : tkhdW;
    tr.height = stbl.height > 0 ? stbl.height : tkhdH;
  } else if (tr.kind === 'audio') {
    tr.sampleRate = stbl.sampleRate || tr.timescale;
    tr.channels = stbl.channels;
  }

  const { samples, totalDurUs } = buildMP4Samples(data, tr.kind, tr.timescale, stbl, budget);
  tr.samples = samples;
  if (tr.durationSec === 0 && totalDurUs > 0) tr.durationSec = totalDurUs / 1_000_000;
  return tr;
}

function parseMdia(data, start, end, tr, stbl, depth) {
  if (depth > MAX_CONTAINER_DEPTH) throw new Error('Corrupt MP4: mdia nesting too deep.');
  let pos = start;
  while (pos < end) {
    const { type, bodyStart, boxEnd } = readBoxHeader(data, pos, end);
    const body = data.subarray(bodyStart, boxEnd);
    if (type === 'mdhd' && body.length >= 20) {
      if (body[0] === 0) {
        tr.timescale = u32BE(body, 12);
        const dur = u32BE(body, 16);
        if (tr.timescale > 0) tr.durationSec = dur / tr.timescale;
      } else if (body[0] === 1 && body.length >= 32) {
        tr.timescale = u32BE(body, 20);
        const dur = u64BE(body, 24);
        if (tr.timescale > 0) tr.durationSec = dur / tr.timescale;
      }
    } else if (type === 'hdlr' && body.length >= 12) {
      const htype = readAscii(body, 8, 12);
      if (htype === 'vide') tr.kind = 'video';
      else if (htype === 'soun') tr.kind = 'audio';
    } else if (type === 'minf') {
      parseMinf(data, bodyStart, boxEnd, tr.kind, stbl, depth + 1);
    }
    pos = boxEnd;
  }
}

function parseMinf(data, start, end, kind, stbl, depth) {
  if (depth > MAX_CONTAINER_DEPTH) throw new Error('Corrupt MP4: minf nesting too deep.');
  let pos = start;
  while (pos < end) {
    const { type, bodyStart, boxEnd } = readBoxHeader(data, pos, end);
    if (type === 'stbl') parseStbl(data, bodyStart, boxEnd, kind, stbl, depth + 1);
    pos = boxEnd;
  }
}

function parseStbl(data, start, end, kind, stbl, depth) {
  if (depth > MAX_CONTAINER_DEPTH) throw new Error('Corrupt MP4: stbl nesting too deep.');
  let pos = start;
  while (pos < end) {
    const { type, bodyStart, boxEnd } = readBoxHeader(data, pos, end);
    const body = data.subarray(bodyStart, boxEnd);
    if (type === 'stsd') parseStsd(body, kind, stbl);
    else if (type === 'stts') {
      if (body.length < 8) throw new Error('Corrupt MP4: truncated stts.');
      const n = u32BE(body, 4);
      if (n > MAX_SAMPLES_PER_TRACK || 8 + n * 8 > body.length) throw new Error('Corrupt MP4: invalid stts.');
      for (let i = 0; i < n; i++) {
        stbl.stts.push({ count: u32BE(body, 8 + i * 8), delta: u32BE(body, 12 + i * 8) });
      }
    } else if (type === 'stsc') {
      if (body.length < 8) throw new Error('Corrupt MP4: truncated stsc.');
      const n = u32BE(body, 4);
      if (n > MAX_SAMPLES_PER_TRACK || 8 + n * 12 > body.length) throw new Error('Corrupt MP4: invalid stsc.');
      for (let i = 0; i < n; i++) {
        stbl.stsc.push({
          firstChunk: u32BE(body, 8 + i * 12),
          samplesPerChunk: u32BE(body, 12 + i * 12),
          descIndex: u32BE(body, 16 + i * 12),
        });
      }
    } else if (type === 'stsz') {
      if (body.length < 12) throw new Error('Corrupt MP4: truncated stsz.');
      stbl.sampleSize = u32BE(body, 4);
      stbl.sampleCount = u32BE(body, 8);
      if (stbl.sampleCount > MAX_SAMPLES_PER_TRACK) throw new Error('Corrupt MP4: too many samples.');
      if (stbl.sampleSize === 0) {
        if (12 + stbl.sampleCount * 4 > body.length) throw new Error('Corrupt MP4: truncated stsz table.');
        stbl.stsz = new Uint32Array(stbl.sampleCount);
        for (let i = 0; i < stbl.sampleCount; i++) stbl.stsz[i] = u32BE(body, 12 + i * 4);
      }
    } else if (type === 'stco') {
      if (body.length < 8) throw new Error('Corrupt MP4: truncated stco.');
      const n = u32BE(body, 4);
      if (n > MAX_SAMPLES_PER_TRACK || 8 + n * 4 > body.length) throw new Error('Corrupt MP4: invalid stco.');
      stbl.offsets = new Array(n);
      for (let i = 0; i < n; i++) stbl.offsets[i] = u32BE(body, 8 + i * 4);
    } else if (type === 'co64') {
      if (body.length < 8) throw new Error('Corrupt MP4: truncated co64.');
      const n = u32BE(body, 4);
      if (n > MAX_SAMPLES_PER_TRACK || 8 + n * 8 > body.length) throw new Error('Corrupt MP4: invalid co64.');
      stbl.offsets = new Array(n);
      for (let i = 0; i < n; i++) stbl.offsets[i] = u64BE(body, 8 + i * 8);
    } else if (type === 'stss') {
      if (body.length < 8) throw new Error('Corrupt MP4: truncated stss.');
      const n = u32BE(body, 4);
      if (n > MAX_SAMPLES_PER_TRACK || 8 + n * 4 > body.length) throw new Error('Corrupt MP4: invalid stss.');
      stbl.hasStss = true;
      for (let i = 0; i < n; i++) stbl.stss.add(u32BE(body, 8 + i * 4));
    }
    pos = boxEnd;
  }
}

function parseStsd(body, kind, stbl) {
  if (body.length < 16 || u32BE(body, 4) === 0) return;
  let hdr;
  try {
    hdr = readBoxHeader(body, 8, body.length);
  } catch {
    return;
  }
  const entry = body.subarray(8, hdr.boxEnd);
  stbl.codec = hdr.type;

  if (kind === 'video') {
    if (entry.length >= 36) {
      stbl.width = u16BE(entry, 32);
      stbl.height = u16BE(entry, 34);
    }
    let cp = 86;
    while (cp + 8 <= entry.length) {
      let ch;
      try {
        ch = readBoxHeader(entry, cp, entry.length);
      } catch {
        break;
      }
      if (ch.type === 'avcC') {
        stbl.config = entry.slice(ch.bodyStart, ch.boxEnd);
        if (stbl.config.length >= 4) {
          stbl.codecString = `${hdr.type}.${hex2(stbl.config[1])}${hex2(stbl.config[2])}${hex2(stbl.config[3])}`;
        }
      } else if (ch.type === 'vpcC' || ch.type === 'av1C' || ch.type === 'hvcC') {
        stbl.config = entry.slice(ch.bodyStart, ch.boxEnd);
      }
      cp = ch.boxEnd;
    }
    if (!stbl.codecString) {
      if (hdr.type === 'avc1' || hdr.type === 'avc3') stbl.codecString = 'avc1.42001f';
      else if (hdr.type === 'vp09') stbl.codecString = 'vp09.00.10.08';
      else if (hdr.type === 'av01') stbl.codecString = 'av01.0.04M.08';
      else stbl.codecString = hdr.type;
    }
  } else if (kind === 'audio') {
    let childOff = 36;
    if (entry.length >= 36) {
      const qtVer = u16BE(entry, 16);
      stbl.channels = u16BE(entry, 24);
      stbl.sampleRate = u16BE(entry, 32);
      if (qtVer === 1 && entry.length >= 52) childOff = 52;
      else if (qtVer === 2 && entry.length >= 72) childOff = 72;
    }
    let cp = childOff;
    while (cp + 8 <= entry.length) {
      let ch;
      try {
        ch = readBoxHeader(entry, cp, entry.length);
      } catch {
        break;
      }
      if (ch.type === 'dOps') {
        stbl.config = entry.slice(ch.bodyStart, ch.boxEnd);
        if (stbl.config.length >= 8) {
          stbl.channels = stbl.config[1];
          const sr = u32BE(stbl.config, 4);
          if (sr > 0) stbl.sampleRate = sr;
        }
      } else if (ch.type === 'esds') {
        const asc = walkESDS(entry.subarray(ch.bodyStart, ch.boxEnd), 4, ch.boxEnd - ch.bodyStart, 0);
        if (asc && asc.length > 0) stbl.config = asc;
      }
      cp = ch.boxEnd;
    }
    if (hdr.type === 'Opus') {
      stbl.codecString = 'opus';
      if (stbl.sampleRate === 0) stbl.sampleRate = 48000;
    } else if (hdr.type === 'mp4a') {
      stbl.codecString = 'mp4a.40.2';
    } else {
      stbl.codecString = hdr.type;
    }
  }
}

function buildMP4Samples(data, kind, timescale, stbl, budget) {
  const count = stbl.sampleCount;
  if (count === 0) return { samples: [], totalDurUs: 0 };
  // A sample table without chunk tables describes nothing that can be read,
  // and must not make the parser allocate one object per claimed sample.
  if (stbl.offsets.length === 0 || stbl.stsc.length === 0) {
    throw new Error('Corrupt MP4: sample table without chunk tables.');
  }
  if (count > budget.samples) throw new Error('Corrupt MP4: too many samples in all tracks together.');
  // The samples cannot hold more bytes than the file does.
  let declared = 0;
  if (stbl.sampleSize > 0) {
    declared = count * stbl.sampleSize;
  } else {
    if (stbl.stsz.length < count) throw new Error('Corrupt MP4: truncated stsz table.');
    for (let i = 0; i < count; i++) declared += stbl.stsz[i];
  }
  if (declared > data.length) throw new Error('Corrupt MP4: samples declare more bytes than the file holds.');
  const chunkCount = stbl.offsets.length;
  let prevFirst = 0;
  for (const e of stbl.stsc) {
    if (e.firstChunk === 0 || e.firstChunk <= prevFirst || e.firstChunk > chunkCount) {
      throw new Error('Corrupt MP4: invalid stsc chunk numbers.');
    }
    prevFirst = e.firstChunk;
  }
  budget.samples -= count;
  const ts = timescale || 1000;
  const samples = new Array(count);
  for (let i = 0; i < count; i++) {
    samples[i] = { offset: 0, size: 0, timestampUs: 0, durationUs: 0, isKeyframe: false };
  }

  let sIdx = 0;
  let ticks = 0;
  for (const e of stbl.stts) {
    for (let k = 0; k < e.count && sIdx < count; k++) {
      samples[sIdx].timestampUs = Math.trunc((ticks * 1_000_000) / ts);
      samples[sIdx].durationUs = Math.trunc((e.delta * 1_000_000) / ts);
      ticks += e.delta;
      sIdx++;
    }
  }
  const totalDurUs = Math.trunc((ticks * 1_000_000) / ts);

  for (let i = 0; i < count; i++) {
    samples[i].size = stbl.sampleSize > 0 ? stbl.sampleSize : stbl.stsz[i];
    samples[i].isKeyframe = kind === 'audio' || !stbl.hasStss || stbl.stss.has(i + 1);
  }

  // Expand stsc + stco/co64 offsets with one forward cursor over stsc, which
  // is validated above to be strictly increasing.
  sIdx = 0;
  let next = 0;
  let spc = 1;
  for (let ci = 0; ci < chunkCount; ci++) {
    const chunkNum = ci + 1;
    while (next < stbl.stsc.length && stbl.stsc[next].firstChunk <= chunkNum) {
      spc = stbl.stsc[next].samplesPerChunk;
      next++;
    }
    let chunkOff = stbl.offsets[ci];
    for (let k = 0; k < spc && sIdx < count; k++) {
      const sz = samples[sIdx].size;
      if (chunkOff > data.length || sz > data.length - chunkOff) {
        throw new Error(`Corrupt MP4: sample ${sIdx} out of bounds.`);
      }
      samples[sIdx].offset = chunkOff;
      chunkOff += sz;
      sIdx++;
    }
  }
  if (sIdx !== count) throw new Error(`Corrupt MP4: chunk tables cover ${sIdx} of ${count} samples.`);
  return { samples, totalDurUs };
}

function makeBox(type, payload) {
  const out = new Uint8Array(8 + payload.length);
  putU32BE(out, 0, out.length);
  out.set(asciiEncoder.encode(type), 4);
  out.set(payload, 8);
  return out;
}

function makeFullBox(type, version, flags, payload) {
  const p = payload || new Uint8Array(0);
  const out = new Uint8Array(12 + p.length);
  putU32BE(out, 0, out.length);
  out.set(asciiEncoder.encode(type), 4);
  out[8] = version & 0xff;
  out[9] = (flags >>> 16) & 0xff;
  out[10] = (flags >>> 8) & 0xff;
  out[11] = flags & 0xff;
  out.set(p, 12);
  return out;
}

function identityMatrixBytes() {
  const b = new Uint8Array(36);
  const m = [0x00010000, 0, 0, 0, 0x00010000, 0, 0, 0, 0x40000000];
  for (let i = 0; i < 9; i++) putU32BE(b, i * 4, m[i]);
  return b;
}

function calcTrackDuration(samples, trackTimescale, movieTimescale) {
  let totalUs = 0;
  for (let i = 0; i < samples.length; i++) {
    let dur = samples[i].durationUs || 0;
    if (dur <= 0) {
      if (i + 1 < samples.length && samples[i + 1].timestampUs > samples[i].timestampUs) {
        dur = samples[i + 1].timestampUs - samples[i].timestampUs;
      } else {
        dur = 33_333;
      }
    }
    totalUs += dur;
  }
  return {
    trackTicks: Math.trunc((totalUs * trackTimescale + 500_000) / 1_000_000) >>> 0,
    movieTicks: Math.trunc((totalUs * movieTimescale + 500_000) / 1_000_000) >>> 0,
  };
}

function buildDOpsPayload(raw, channels, sampleRate) {
  const r = raw ? toU8(raw) : new Uint8Array(0);
  if (r.length >= 19 && readAscii(r, 0, 8) === 'OpusHead') {
    const out = new Uint8Array(11);
    out[0] = 0;
    out[1] = r[9];
    putU16BE(out, 2, u16LE(r, 10));
    putU32BE(out, 4, u32LE(r, 12));
    putU16BE(out, 8, u16LE(r, 16));
    out[10] = r[18];
    return out;
  }
  if (r.length >= 11 && r[0] === 0) return r.slice();
  const out = new Uint8Array(11);
  out[0] = 0;
  out[1] = channels & 0xff;
  putU16BE(out, 2, 312);
  putU32BE(out, 4, sampleRate >>> 0);
  putU16BE(out, 8, 0);
  out[10] = 0;
  return out;
}

function defaultAACConfig(sampleRate, channels) {
  const rates = [96000, 88200, 64000, 48000, 44100, 32000, 24000, 22050, 16000, 12000, 11025, 8000, 7350];
  let idx = rates.indexOf(sampleRate);
  if (idx < 0) idx = 3;
  const val = (2 << 11) | (idx << 7) | ((channels & 0x0f) << 3);
  return new Uint8Array([(val >>> 8) & 0xff, val & 0xff]);
}

function makeESDSBox(asc) {
  const dsi = concatBytes([new Uint8Array([0x05, asc.length]), asc]);
  const dcdHead = new Uint8Array(13);
  dcdHead[0] = 0x40;
  dcdHead[1] = 0x15;
  putU32BE(dcdHead, 5, 128000);
  putU32BE(dcdHead, 9, 128000);
  const dcdPayload = concatBytes([dcdHead, dsi]);
  const dcd = concatBytes([new Uint8Array([0x04, dcdPayload.length]), dcdPayload]);
  const sl = new Uint8Array([0x06, 0x01, 0x02]);
  const esPayload = concatBytes([new Uint8Array([0x00, 0x01, 0x00]), dcd, sl]);
  const es = concatBytes([new Uint8Array([0x03, esPayload.length]), esPayload]);
  return makeFullBox('esds', 0, 0, es);
}

function makeSampleTables(samples, timescale, offsets, includeStss) {
  const parts = [];
  const runs = [];
  for (let i = 0; i < samples.length; i++) {
    let durUs = samples[i].durationUs || 0;
    if (durUs <= 0) {
      if (i + 1 < samples.length && samples[i + 1].timestampUs > samples[i].timestampUs) {
        durUs = samples[i + 1].timestampUs - samples[i].timestampUs;
      } else {
        durUs = 33_333;
      }
    }
    let delta = Math.trunc((durUs * timescale + 500_000) / 1_000_000) >>> 0;
    if (delta === 0) delta = 1;
    if (runs.length > 0 && runs[runs.length - 1].delta === delta) {
      runs[runs.length - 1].count++;
    } else {
      runs.push({ count: 1, delta });
    }
  }
  const sttsBody = new Uint8Array(4 + runs.length * 8);
  putU32BE(sttsBody, 0, runs.length);
  for (let i = 0; i < runs.length; i++) {
    putU32BE(sttsBody, 4 + i * 8, runs[i].count);
    putU32BE(sttsBody, 8 + i * 8, runs[i].delta);
  }
  parts.push(makeFullBox('stts', 0, 0, sttsBody));

  if (includeStss) {
    const keys = [];
    for (let i = 0; i < samples.length; i++) {
      if (samples[i].isKeyframe) keys.push(i + 1);
    }
    if (keys.length === 0) keys.push(1);
    const stssBody = new Uint8Array(4 + keys.length * 4);
    putU32BE(stssBody, 0, keys.length);
    for (let i = 0; i < keys.length; i++) putU32BE(stssBody, 4 + i * 4, keys[i]);
    parts.push(makeFullBox('stss', 0, 0, stssBody));
  }

  const stscBody = new Uint8Array(16);
  putU32BE(stscBody, 0, 1);
  putU32BE(stscBody, 4, 1);
  putU32BE(stscBody, 8, 1);
  putU32BE(stscBody, 12, 1);
  parts.push(makeFullBox('stsc', 0, 0, stscBody));

  const stszBody = new Uint8Array(8 + samples.length * 4);
  putU32BE(stszBody, 0, 0);
  putU32BE(stszBody, 4, samples.length);
  for (let i = 0; i < samples.length; i++) putU32BE(stszBody, 8 + i * 4, samples[i].data.length);
  parts.push(makeFullBox('stsz', 0, 0, stszBody));

  const stcoBody = new Uint8Array(4 + offsets.length * 4);
  putU32BE(stcoBody, 0, offsets.length);
  for (let i = 0; i < offsets.length; i++) putU32BE(stcoBody, 4 + i * 4, offsets[i]);
  parts.push(makeFullBox('stco', 0, 0, stcoBody));

  return concatBytes(parts);
}

function makeMvhd(timescale, duration, nextTrackID) {
  const b = new Uint8Array(96);
  putU32BE(b, 8, timescale);
  putU32BE(b, 12, duration);
  putU32BE(b, 16, 0x00010000);
  putU16BE(b, 20, 0x0100);
  b.set(identityMatrixBytes(), 32);
  putU32BE(b, 92, nextTrackID);
  return makeFullBox('mvhd', 0, 0, b);
}

function makeTkhd(trackID, duration, width, height, isAudio) {
  const b = new Uint8Array(80);
  putU32BE(b, 8, trackID);
  putU32BE(b, 16, duration);
  putU16BE(b, 32, isAudio ? 0x0100 : 0);
  b.set(identityMatrixBytes(), 36);
  putU32BE(b, 72, (width << 16) >>> 0);
  putU32BE(b, 76, (height << 16) >>> 0);
  return makeFullBox('tkhd', 0, 0x000003, b);
}

function makeMdhd(timescale, duration) {
  const b = new Uint8Array(20);
  putU32BE(b, 8, timescale);
  putU32BE(b, 12, duration);
  putU16BE(b, 16, 0x55c4);
  return makeFullBox('mdhd', 0, 0, b);
}

function makeHdlr(handlerType, name) {
  const nameBytes = asciiEncoder.encode(name);
  const b = new Uint8Array(20 + nameBytes.length + 1);
  b.set(asciiEncoder.encode(handlerType), 4);
  b.set(nameBytes, 20);
  return makeFullBox('hdlr', 0, 0, b);
}

function makeDinf() {
  const urlBox = makeFullBox('url ', 0, 0x000001, null);
  const drefBody = new Uint8Array(4 + urlBox.length);
  putU32BE(drefBody, 0, 1);
  drefBody.set(urlBox, 4);
  return makeBox('dinf', makeFullBox('dref', 0, 0, drefBody));
}

export function muxMP4(cfg) {
  const videoSamples = cfg.videoSamples || [];
  const audioSamples = cfg.audioSamples || [];
  if (videoSamples.length === 0) throw new Error('At least one video sample is required.');
  if (!cfg.width || !cfg.height) throw new Error('Video dimensions must be positive.');

  const movieTimescale = 1000;
  const videoTimescale = 90000;
  const audioRate = cfg.audioRate || 48000;
  const audioTimescale = audioRate;
  const includeAudio = Boolean(cfg.hasAudio) && audioSamples.length > 0;

  const items = [];
  for (let i = 0; i < videoSamples.length; i++) {
    items.push({ isVideo: true, index: i, tsUs: videoSamples[i].timestampUs, data: toU8(videoSamples[i].data) });
  }
  if (includeAudio) {
    for (let i = 0; i < audioSamples.length; i++) {
      items.push({ isVideo: false, index: i, tsUs: audioSamples[i].timestampUs, data: toU8(audioSamples[i].data) });
    }
  }
  items.sort((a, b) => {
    if (a.tsUs !== b.tsUs) return a.tsUs < b.tsUs ? -1 : 1;
    if (a.isVideo !== b.isVideo) return a.isVideo ? -1 : 1;
    return a.index - b.index;
  });

  const videoRelOff = new Uint32Array(videoSamples.length);
  const audioRelOff = new Uint32Array(audioSamples.length);
  let mdatPayloadSize = 0;
  for (const it of items) {
    if (it.isVideo) videoRelOff[it.index] = mdatPayloadSize;
    else audioRelOff[it.index] = mdatPayloadSize;
    mdatPayloadSize += it.data.length;
  }

  const ftypBody = new Uint8Array(24);
  ftypBody.set(asciiEncoder.encode('isom'), 0);
  putU32BE(ftypBody, 4, 512);
  ftypBody.set(asciiEncoder.encode('isomiso2avc1mp41'), 8);
  const ftypBox = makeBox('ftyp', ftypBody);

  const vDur = calcTrackDuration(videoSamples, videoTimescale, movieTimescale);
  const aDur = includeAudio ? calcTrackDuration(audioSamples, audioTimescale, movieTimescale) : { trackTicks: 0, movieTicks: 0 };
  const movieDurMs = Math.max(vDur.movieTicks, aDur.movieTicks);

  const makeVideoTrak = (offsets) => {
    const entryHead = new Uint8Array(78);
    putU16BE(entryHead, 6, 1);
    putU16BE(entryHead, 24, cfg.width);
    putU16BE(entryHead, 26, cfg.height);
    putU32BE(entryHead, 28, 0x00480000);
    putU32BE(entryHead, 32, 0x00480000);
    putU16BE(entryHead, 40, 1);
    putU16BE(entryHead, 74, 0x0018);
    putU16BE(entryHead, 76, 0xffff);
    const vCfg = cfg.videoConfig ? toU8(cfg.videoConfig) : new Uint8Array(0);
    const entryBody = vCfg.length > 0 ? concatBytes([entryHead, makeBox('avcC', vCfg)]) : entryHead;
    const sampleEntry = makeBox(cfg.videoCodec || 'avc1', entryBody);
    const stsdBody = new Uint8Array(4 + sampleEntry.length);
    putU32BE(stsdBody, 0, 1);
    stsdBody.set(sampleEntry, 4);

    const stbl = makeBox('stbl', concatBytes([
      makeFullBox('stsd', 0, 0, stsdBody),
      makeSampleTables(videoSamples, videoTimescale, offsets, true),
    ]));
    const minf = makeBox('minf', concatBytes([
      makeFullBox('vmhd', 0, 1, new Uint8Array(8)),
      makeDinf(),
      stbl,
    ]));
    const mdia = makeBox('mdia', concatBytes([
      makeMdhd(videoTimescale, vDur.trackTicks),
      makeHdlr('vide', 'VideoHandler'),
      minf,
    ]));
    return makeBox('trak', concatBytes([
      makeTkhd(1, movieDurMs, cfg.width, cfg.height, false),
      mdia,
    ]));
  };

  const makeAudioTrak = (offsets) => {
    const ch = cfg.audioChannels || 2;
    const sr = audioRate;
    const entryHead = new Uint8Array(28);
    putU16BE(entryHead, 6, 1);
    putU16BE(entryHead, 16, ch);
    putU16BE(entryHead, 18, 16);
    putU32BE(entryHead, 24, (sr << 16) >>> 0);
    let entryType = 'Opus';
    let childBox;
    if (cfg.audioCodec === 'aac' || cfg.audioCodec === 'mp4a') {
      entryType = 'mp4a';
      const asc = (cfg.audioConfig && cfg.audioConfig.length > 0) ? toU8(cfg.audioConfig) : defaultAACConfig(sr, ch);
      childBox = makeESDSBox(asc);
    } else {
      childBox = makeBox('dOps', buildDOpsPayload(cfg.audioConfig, ch, sr));
    }
    const sampleEntry = makeBox(entryType, concatBytes([entryHead, childBox]));
    const stsdBody = new Uint8Array(4 + sampleEntry.length);
    putU32BE(stsdBody, 0, 1);
    stsdBody.set(sampleEntry, 4);

    const stbl = makeBox('stbl', concatBytes([
      makeFullBox('stsd', 0, 0, stsdBody),
      makeSampleTables(audioSamples, audioTimescale, offsets, false),
    ]));
    const minf = makeBox('minf', concatBytes([
      makeFullBox('smhd', 0, 0, new Uint8Array(4)),
      makeDinf(),
      stbl,
    ]));
    const mdia = makeBox('mdia', concatBytes([
      makeMdhd(audioTimescale, aDur.trackTicks),
      makeHdlr('soun', 'SoundHandler'),
      minf,
    ]));
    return makeBox('trak', concatBytes([
      makeTkhd(2, movieDurMs, 0, 0, true),
      mdia,
    ]));
  };

  const buildMoov = (mdatDataOffset) => {
    const parts = [makeMvhd(movieTimescale, movieDurMs, includeAudio ? 3 : 2)];
    const vOffs = new Uint32Array(videoRelOff.length);
    for (let i = 0; i < videoRelOff.length; i++) vOffs[i] = (mdatDataOffset + videoRelOff[i]) >>> 0;
    parts.push(makeVideoTrak(vOffs));
    if (includeAudio) {
      const aOffs = new Uint32Array(audioRelOff.length);
      for (let i = 0; i < audioRelOff.length; i++) aOffs[i] = (mdatDataOffset + audioRelOff[i]) >>> 0;
      parts.push(makeAudioTrak(aOffs));
    }
    return makeBox('moov', concatBytes(parts));
  };

  // Pass 1: measure moov length.
  const moov1 = buildMoov(0);
  const mdatDataOffset = (ftypBox.length + moov1.length + 8) >>> 0;
  // Pass 2: exact chunk offsets.
  const moov2 = buildMoov(mdatDataOffset);

  const mdatHeader = new Uint8Array(8);
  putU32BE(mdatHeader, 0, (8 + mdatPayloadSize) >>> 0);
  mdatHeader.set(asciiEncoder.encode('mdat'), 4);

  const allParts = [ftypBox, moov2, mdatHeader];
  for (const it of items) allParts.push(it.data);
  return concatBytes(allParts);
}

// --- EBML WebM/MKV Demuxer & WebM Muxer --------------------------------------

const EBML_ID_HEADER = 0x1a45dfa3;
const EBML_ID_VERSION = 0x4286;
const EBML_ID_READ_VERSION = 0x42f7;
const EBML_ID_MAX_ID_LENGTH = 0x42f2;
const EBML_ID_MAX_SIZE_LENGTH = 0x42f3;
const EBML_ID_DOC_TYPE = 0x4282;
const EBML_ID_DOC_TYPE_VERSION = 0x4287;
const EBML_ID_DOC_TYPE_READ_VERSION = 0x4285;
const EBML_ID_SEGMENT = 0x18538067;
const EBML_ID_INFO = 0x1549a966;
const EBML_ID_TIMESTAMP_SCALE = 0x2ad7b1;
const EBML_ID_DURATION = 0x4489;
const EBML_ID_MUXING_APP = 0x4d80;
const EBML_ID_WRITING_APP = 0x5741;
const EBML_ID_TRACKS = 0x1654ae6b;
const EBML_ID_TRACK_ENTRY = 0xae;
const EBML_ID_TRACK_NUMBER = 0xd7;
const EBML_ID_TRACK_UID = 0x73c5;
const EBML_ID_TRACK_TYPE = 0x83;
const EBML_ID_FLAG_LACING = 0x9c;
const EBML_ID_CODEC_ID = 0x86;
const EBML_ID_CODEC_PRIVATE = 0x63a2;
const EBML_ID_CODEC_DELAY = 0x56aa;
const EBML_ID_SEEK_PRE_ROLL = 0x56bb;
const EBML_ID_VIDEO = 0xe0;
const EBML_ID_PIXEL_WIDTH = 0xb0;
const EBML_ID_PIXEL_HEIGHT = 0xba;
const EBML_ID_AUDIO = 0xe1;
const EBML_ID_SAMPLING_FREQ = 0xb5;
const EBML_ID_CHANNELS = 0x9f;
const EBML_ID_SEEK_HEAD = 0x114d9b74;
const EBML_ID_CHAPTERS = 0x1043a770;
const EBML_ID_TAGS = 0x1254c367;
const EBML_ID_ATTACHMENTS = 0x1941a469;
const EBML_ID_CLUSTER = 0x1f43b675;
const EBML_ID_TIMESTAMP = 0xe7;
const EBML_ID_SIMPLE_BLOCK = 0xa3;
const EBML_ID_BLOCK_GROUP = 0xa0;
const EBML_ID_BLOCK = 0xa1;
const EBML_ID_BLOCK_DURATION = 0x9b;
const EBML_ID_CUES = 0x1c53bb6b;
const EBML_ID_CUE_POINT = 0xbb;
const EBML_ID_CUE_TIME = 0xb3;
const EBML_ID_CUE_TRACK_POSITIONS = 0xb7;
const EBML_ID_CUE_TRACK = 0xf7;
const EBML_ID_CUE_CLUSTER_POS = 0xf1;

function readEBMLID(data, pos, end) {
  if (pos >= end) throw new Error('Corrupt EBML: unexpected EOF reading ID.');
  const first = data[pos];
  if (first === 0) throw new Error('Corrupt EBML: invalid ID byte.');
  let length = 1;
  let mask = 0x80;
  while ((first & mask) === 0) {
    mask >>= 1;
    length++;
    if (length > 4) throw new Error('Corrupt EBML: ID longer than 4 bytes.');
  }
  if (pos + length > end) throw new Error('Corrupt EBML: truncated ID.');
  let val = 0;
  for (let i = 0; i < length; i++) val = (val * 256) + data[pos + i];
  return { id: val, next: pos + length };
}

function readEBMLSize(data, pos, end) {
  if (pos >= end) throw new Error('Corrupt EBML: unexpected EOF reading size.');
  const first = data[pos];
  if (first === 0) throw new Error('Corrupt EBML: invalid size byte.');
  let length = 1;
  let mask = 0x80;
  while ((first & mask) === 0) {
    mask >>= 1;
    length++;
    if (length > 8) throw new Error('Corrupt EBML: size longer than 8 bytes.');
  }
  if (pos + length > end) throw new Error('Corrupt EBML: truncated size.');
  let val = first & (mask - 1);
  let allOnes = mask - 1;
  for (let i = 1; i < length; i++) {
    val = (val * 256) + data[pos + i];
    allOnes = (allOnes * 256) + 0xff;
  }
  return { size: val, unknown: val === allOnes, next: pos + length };
}

function readEBMLUint(b) {
  let v = 0;
  for (let i = 0; i < b.length; i++) v = (v * 256) + b[i];
  return v;
}

function readEBMLFloat(b) {
  const dv = new DataView(b.buffer, b.byteOffset, b.byteLength);
  if (b.length === 4) return dv.getFloat32(0, false);
  if (b.length === 8) return dv.getFloat64(0, false);
  return 0;
}

function readEBMLString(b) {
  let end = b.length;
  while (end > 0 && b[end - 1] === 0) end--;
  return readAscii(b, 0, end);
}

function sniffEBMLDocType(data) {
  try {
    const h = readEBMLID(data, 0, data.length);
    if (h.id !== EBML_ID_HEADER) return '';
    const hs = readEBMLSize(data, h.next, data.length);
    if (hs.unknown || hs.next + hs.size > data.length) return '';
    let p = hs.next;
    const end = p + hs.size;
    while (p < end) {
      const c = readEBMLID(data, p, end);
      const cs = readEBMLSize(data, c.next, end);
      if (cs.unknown || cs.next + cs.size > end) break;
      if (c.id === EBML_ID_DOC_TYPE) return readEBMLString(data.subarray(cs.next, cs.next + cs.size));
      p = cs.next + cs.size;
    }
  } catch {
    return '';
  }
  return '';
}

function ebmlCodecToWebCodecs(codecID, config) {
  switch (codecID) {
    case 'V_VP9': return 'vp09.00.10.08';
    case 'V_VP8': return 'vp8';
    case 'V_AV1': return 'av01.0.04M.08';
    case 'V_MPEG4/ISO/AVC':
      if (config && config.length >= 4) return `avc1.${hex2(config[1])}${hex2(config[2])}${hex2(config[3])}`;
      return 'avc1.42001f';
    case 'A_OPUS': return 'opus';
    case 'A_AAC': return 'mp4a.40.2';
    case 'A_VORBIS': return 'vorbis';
    default: return codecID;
  }
}

export function parseEBML(bytes) {
  const data = toU8(bytes);
  if (data.length < 12) throw new Error('Corrupt EBML: file shorter than 12 bytes.');
  if (data.length > MAX_FILE_BYTES) throw new Error('EBML exceeds size limit.');

  const out = { docType: '', timestampScale: 1_000_000, durationSec: 0, tracks: [], hasCues: false };
  const h = readEBMLID(data, 0, data.length);
  if (h.id !== EBML_ID_HEADER) throw new Error('Corrupt EBML: missing header.');
  const hs = readEBMLSize(data, h.next, data.length);
  if (hs.unknown || hs.next + hs.size > data.length) throw new Error('Corrupt EBML: invalid header size.');

  let p = hs.next;
  const headerEnd = p + hs.size;
  while (p < headerEnd) {
    const c = readEBMLID(data, p, headerEnd);
    const cs = readEBMLSize(data, c.next, headerEnd);
    if (cs.unknown || cs.next + cs.size > headerEnd) throw new Error('Corrupt EBML: truncated header child.');
    if (c.id === EBML_ID_DOC_TYPE) out.docType = readEBMLString(data.subarray(cs.next, cs.next + cs.size));
    p = cs.next + cs.size;
  }

  let sawSegment = false;
  let durationTicks = 0;
  const trackIndex = new Map();

  while (p < data.length) {
    let s;
    try {
      s = readEBMLID(data, p, data.length);
    } catch {
      break;
    }
    const ss = readEBMLSize(data, s.next, data.length);
    const segEnd = ss.unknown ? data.length : ss.next + ss.size;
    if (segEnd > data.length) throw new Error('Corrupt EBML: segment extends beyond EOF.');
    if (s.id !== EBML_ID_SEGMENT) {
      p = segEnd;
      continue;
    }
    sawSegment = true;
    let cp = ss.next;
    while (cp < segEnd) {
      let e;
      try {
        e = readEBMLID(data, cp, segEnd);
      } catch {
        break;
      }
      const es = readEBMLSize(data, e.next, segEnd);
      const elemEnd = es.unknown ? segEnd : es.next + es.size;
      if (elemEnd > segEnd) throw new Error('Corrupt EBML: segment child exceeds segment.');
      if (e.id === EBML_ID_INFO) {
        let ip = es.next;
        while (ip < elemEnd) {
          const ic = readEBMLID(data, ip, elemEnd);
          const is = readEBMLSize(data, ic.next, elemEnd);
          if (is.unknown || is.next + is.size > elemEnd) break;
          const body = data.subarray(is.next, is.next + is.size);
          if (ic.id === EBML_ID_TIMESTAMP_SCALE) out.timestampScale = readEBMLUint(body) || 1_000_000;
          else if (ic.id === EBML_ID_DURATION) durationTicks = readEBMLFloat(body);
          ip = is.next + is.size;
        }
      } else if (e.id === EBML_ID_TRACKS) {
        parseEBMLTracks(data, es.next, elemEnd, out, trackIndex);
      } else if (e.id === EBML_ID_CLUSTER) {
        const next = parseEBMLCluster(data, es.next, elemEnd, out, trackIndex, es.unknown);
        if (es.unknown) {
          // A Cluster of unknown size ends where the next Segment-level
          // element begins, and the Segment goes on from there.
          cp = next;
          continue;
        }
      } else if (e.id === EBML_ID_CUES) {
        out.hasCues = true;
      }
      if (es.unknown) break;
      cp = elemEnd;
    }
    p = segEnd;
  }

  if (!sawSegment) throw new Error('Corrupt EBML: missing Segment.');
  if (durationTicks > 0) out.durationSec = (durationTicks * out.timestampScale) / 1e9;

  for (const tr of out.tracks) {
    for (let i = 0; i < tr.samples.length; i++) {
      if (tr.samples[i].durationUs <= 0) {
        if (i + 1 < tr.samples.length && tr.samples[i + 1].timestampUs > tr.samples[i].timestampUs) {
          tr.samples[i].durationUs = tr.samples[i + 1].timestampUs - tr.samples[i].timestampUs;
        } else if (i > 0) {
          tr.samples[i].durationUs = tr.samples[i - 1].durationUs;
        } else {
          tr.samples[i].durationUs = tr.kind === 'audio' ? 20_000 : 33_333;
        }
      }
    }
    if (tr.samples.length > 0) {
      const last = tr.samples[tr.samples.length - 1];
      tr.durationSec = (last.timestampUs + last.durationUs) / 1_000_000;
      if (tr.durationSec > out.durationSec) out.durationSec = tr.durationSec;
    }
  }
  return out;
}

function parseEBMLTracks(data, start, end, out, trackIndex) {
  let p = start;
  while (p < end) {
    const c = readEBMLID(data, p, end);
    const cs = readEBMLSize(data, c.next, end);
    if (cs.unknown || cs.next + cs.size > end) throw new Error('Corrupt EBML: truncated TrackEntry.');
    if (c.id === EBML_ID_TRACK_ENTRY) {
      if (out.tracks.length >= MAX_TRACKS) throw new Error('Corrupt EBML: too many tracks.');
      const tr = parseEBMLTrackEntry(data, cs.next, cs.next + cs.size);
      if (tr.number > 0 && (tr.kind === 'video' || tr.kind === 'audio')) {
        trackIndex.set(tr.number, out.tracks.length);
        out.tracks.push(tr);
      }
    }
    p = cs.next + cs.size;
  }
}

function parseEBMLTrackEntry(data, start, end) {
  const tr = {
    number: 0, kind: '', codec: '', codecString: '',
    width: 0, height: 0, sampleRate: 0, channels: 0,
    config: null, durationSec: 0, samples: [],
  };
  let p = start;
  while (p < end) {
    const c = readEBMLID(data, p, end);
    const cs = readEBMLSize(data, c.next, end);
    if (cs.unknown || cs.next + cs.size > end) break;
    const body = data.subarray(cs.next, cs.next + cs.size);
    if (c.id === EBML_ID_TRACK_NUMBER) tr.number = readEBMLUint(body);
    else if (c.id === EBML_ID_TRACK_TYPE) {
      const tt = readEBMLUint(body);
      if (tt === 1) tr.kind = 'video';
      else if (tt === 2) tr.kind = 'audio';
    } else if (c.id === EBML_ID_CODEC_ID) tr.codec = readEBMLString(body);
    else if (c.id === EBML_ID_CODEC_PRIVATE) tr.config = body.slice();
    else if (c.id === EBML_ID_VIDEO) {
      let vp = cs.next;
      const vend = cs.next + cs.size;
      while (vp < vend) {
        const vc = readEBMLID(data, vp, vend);
        const vs = readEBMLSize(data, vc.next, vend);
        if (vs.unknown || vs.next + vs.size > vend) break;
        const vb = data.subarray(vs.next, vs.next + vs.size);
        if (vc.id === EBML_ID_PIXEL_WIDTH) tr.width = readEBMLUint(vb);
        else if (vc.id === EBML_ID_PIXEL_HEIGHT) tr.height = readEBMLUint(vb);
        vp = vs.next + vs.size;
      }
    } else if (c.id === EBML_ID_AUDIO) {
      let ap = cs.next;
      const aend = cs.next + cs.size;
      while (ap < aend) {
        const ac = readEBMLID(data, ap, aend);
        const as = readEBMLSize(data, ac.next, aend);
        if (as.unknown || as.next + as.size > aend) break;
        const ab = data.subarray(as.next, as.next + as.size);
        if (ac.id === EBML_ID_SAMPLING_FREQ) tr.sampleRate = Math.round(readEBMLFloat(ab));
        else if (ac.id === EBML_ID_CHANNELS) tr.channels = readEBMLUint(ab);
        ap = as.next + as.size;
      }
    }
    p = cs.next + cs.size;
  }
  tr.codecString = ebmlCodecToWebCodecs(tr.codec, tr.config);
  return tr;
}

// isSegmentLevelID reports whether id is an element that lives directly inside
// a Segment, so that it cannot be a child of a Cluster.
function isSegmentLevelID(id) {
  return id === EBML_ID_CLUSTER || id === EBML_ID_CUES || id === EBML_ID_TRACKS || id === EBML_ID_INFO
    || id === EBML_ID_SEEK_HEAD || id === EBML_ID_CHAPTERS || id === EBML_ID_TAGS
    || id === EBML_ID_ATTACHMENTS || id === EBML_ID_SEGMENT;
}

// parseEBMLCluster reads the samples of a Cluster and returns the offset where
// it ends. A Cluster of unknown size (RFC 8794) ends right before the next
// Segment-level element; any other Cluster ends at end.
function parseEBMLCluster(data, start, end, out, trackIndex, unknownSize) {
  let clusterTs = 0;
  let p = start;
  while (p < end) {
    let c;
    try {
      c = readEBMLID(data, p, end);
    } catch {
      return end;
    }
    if (unknownSize && isSegmentLevelID(c.id)) return p;
    const cs = readEBMLSize(data, c.next, end);
    if (cs.unknown || cs.next + cs.size > end) return end;
    const bEnd = cs.next + cs.size;
    if (c.id === EBML_ID_TIMESTAMP) {
      clusterTs = readEBMLUint(data.subarray(cs.next, bEnd));
    } else if (c.id === EBML_ID_SIMPLE_BLOCK) {
      parseEBMLBlock(data, cs.next, bEnd, clusterTs, 0, true, out, trackIndex);
    } else if (c.id === EBML_ID_BLOCK_GROUP) {
      let blkStart = 0;
      let blkEnd = 0;
      let blkDur = 0;
      let gp = cs.next;
      while (gp < bEnd) {
        const gc = readEBMLID(data, gp, bEnd);
        const gs = readEBMLSize(data, gc.next, bEnd);
        if (gs.unknown || gs.next + gs.size > bEnd) break;
        if (gc.id === EBML_ID_BLOCK) {
          blkStart = gs.next;
          blkEnd = gs.next + gs.size;
        } else if (gc.id === EBML_ID_BLOCK_DURATION) {
          blkDur = readEBMLUint(data.subarray(gs.next, gs.next + gs.size));
        }
        gp = gs.next + gs.size;
      }
      if (blkStart > 0 && blkEnd > blkStart) {
        parseEBMLBlock(data, blkStart, blkEnd, clusterTs, blkDur, false, out, trackIndex);
      }
    }
    p = bEnd;
  }
  return end;
}

function parseEBMLBlock(data, start, end, clusterTs, blockDur, isSimple, out, trackIndex) {
  let ts;
  try {
    ts = readEBMLSize(data, start, end);
  } catch {
    return;
  }
  const p = ts.next;
  if (p + 3 > end) return;
  let relTs = u16BE(data, p);
  if (relTs >= 0x8000) relTs -= 0x10000;
  const flags = data[p + 2];
  const payloadStart = p + 3;

  const ti = trackIndex.get(ts.size);
  if (ti === undefined) return;
  const tr = out.tracks[ti];
  if (tr.samples.length >= MAX_SAMPLES_PER_TRACK) throw new Error('Corrupt EBML: too many samples.');

  const absTicks = Math.max(0, clusterTs + relTs);
  const tsUs = Math.trunc((absTicks * out.timestampScale) / 1000);
  const durUs = blockDur > 0 ? Math.trunc((blockDur * out.timestampScale) / 1000) : 0;
  const isKey = tr.kind === 'audio' || !isSimple || (flags & 0x80) !== 0;
  const lacing = (flags >>> 1) & 0x03;
  if (lacing === 0) {
    tr.samples.push({
      offset: payloadStart,
      size: end - payloadStart,
      timestampUs: tsUs,
      durationUs: durUs,
      isKeyframe: isKey,
    });
  }
}

function ebmlIDBytes(id) {
  if (id <= 0xff) return new Uint8Array([id]);
  if (id <= 0xffff) return new Uint8Array([(id >>> 8) & 0xff, id & 0xff]);
  if (id <= 0xffffff) return new Uint8Array([(id >>> 16) & 0xff, (id >>> 8) & 0xff, id & 0xff]);
  return new Uint8Array([(id >>> 24) & 0xff, (id >>> 16) & 0xff, (id >>> 8) & 0xff, id & 0xff]);
}

function ebmlVintSizeBytes(v) {
  let length = 1;
  while (length < 8) {
    const maxVal = (2 ** (7 * length)) - 2;
    if (v <= maxVal) break;
    length++;
  }
  const out = new Uint8Array(length);
  const marker = 0x80 >>> (length - 1);
  let rem = v;
  for (let i = length - 1; i >= 0; i--) {
    out[i] = rem % 256;
    rem = Math.floor(rem / 256);
  }
  out[0] |= marker;
  return out;
}

function ebmlUintBytes(v) {
  if (v === 0) return new Uint8Array([0]);
  const bytes = [];
  let rem = v;
  while (rem > 0) {
    bytes.push(rem % 256);
    rem = Math.floor(rem / 256);
  }
  bytes.reverse();
  return new Uint8Array(bytes);
}

function ebmlFloat64Bytes(v) {
  const buf = new Uint8Array(8);
  new DataView(buf.buffer).setFloat64(0, v, false);
  return buf;
}

function ebmlElem(id, payload) {
  return concatBytes([ebmlIDBytes(id), ebmlVintSizeBytes(payload.length), payload]);
}

export function muxWebM(cfg) {
  const videoSamples = cfg.videoSamples || [];
  const audioSamples = cfg.audioSamples || [];
  if (videoSamples.length === 0) throw new Error('At least one video sample is required.');
  if (!cfg.width || !cfg.height) throw new Error('Video dimensions must be positive.');

  const vCodec = cfg.videoCodecId || 'V_VP9';
  const includeAudio = Boolean(cfg.hasAudio) && audioSamples.length > 0;
  const audioRate = cfg.audioRate || 48000;
  const audioChannels = cfg.audioChannels || 2;

  let maxEndUs = 0;
  for (const s of videoSamples) {
    const endUs = s.timestampUs + Math.max(s.durationUs || 0, 16_667);
    if (endUs > maxEndUs) maxEndUs = endUs;
  }
  if (includeAudio) {
    for (const s of audioSamples) {
      const endUs = s.timestampUs + Math.max(s.durationUs || 0, 20_000);
      if (endUs > maxEndUs) maxEndUs = endUs;
    }
  }
  const durMs = maxEndUs / 1000.0;

  const ebmlHeader = ebmlElem(EBML_ID_HEADER, concatBytes([
    ebmlElem(EBML_ID_VERSION, ebmlUintBytes(1)),
    ebmlElem(EBML_ID_READ_VERSION, ebmlUintBytes(1)),
    ebmlElem(EBML_ID_MAX_ID_LENGTH, ebmlUintBytes(4)),
    ebmlElem(EBML_ID_MAX_SIZE_LENGTH, ebmlUintBytes(8)),
    ebmlElem(EBML_ID_DOC_TYPE, asciiEncoder.encode('webm')),
    ebmlElem(EBML_ID_DOC_TYPE_VERSION, ebmlUintBytes(4)),
    ebmlElem(EBML_ID_DOC_TYPE_READ_VERSION, ebmlUintBytes(2)),
  ]));

  const infoElem = ebmlElem(EBML_ID_INFO, concatBytes([
    ebmlElem(EBML_ID_TIMESTAMP_SCALE, ebmlUintBytes(1_000_000)),
    ebmlElem(EBML_ID_DURATION, ebmlFloat64Bytes(durMs)),
    ebmlElem(EBML_ID_MUXING_APP, asciiEncoder.encode('LibreUtils')),
    ebmlElem(EBML_ID_WRITING_APP, asciiEncoder.encode('LibreUtils')),
  ]));

  const trackEntries = [
    ebmlElem(EBML_ID_TRACK_ENTRY, concatBytes([
      ebmlElem(EBML_ID_TRACK_NUMBER, ebmlUintBytes(1)),
      ebmlElem(EBML_ID_TRACK_UID, ebmlUintBytes(1)),
      ebmlElem(EBML_ID_TRACK_TYPE, ebmlUintBytes(1)),
      ebmlElem(EBML_ID_FLAG_LACING, ebmlUintBytes(0)),
      ebmlElem(EBML_ID_CODEC_ID, asciiEncoder.encode(vCodec)),
      ebmlElem(EBML_ID_VIDEO, concatBytes([
        ebmlElem(EBML_ID_PIXEL_WIDTH, ebmlUintBytes(cfg.width)),
        ebmlElem(EBML_ID_PIXEL_HEIGHT, ebmlUintBytes(cfg.height)),
      ])),
    ])),
  ];

  if (includeAudio) {
    let opusHead = buildOpusHead(audioChannels, audioRate);
    if (cfg.audioConfig && cfg.audioConfig.length >= 19 && readAscii(toU8(cfg.audioConfig), 0, 8) === 'OpusHead') {
      opusHead = toU8(cfg.audioConfig);
    }
    trackEntries.push(ebmlElem(EBML_ID_TRACK_ENTRY, concatBytes([
      ebmlElem(EBML_ID_TRACK_NUMBER, ebmlUintBytes(2)),
      ebmlElem(EBML_ID_TRACK_UID, ebmlUintBytes(2)),
      ebmlElem(EBML_ID_TRACK_TYPE, ebmlUintBytes(2)),
      ebmlElem(EBML_ID_FLAG_LACING, ebmlUintBytes(0)),
      ebmlElem(EBML_ID_CODEC_ID, asciiEncoder.encode('A_OPUS')),
      ebmlElem(EBML_ID_CODEC_PRIVATE, opusHead),
      ebmlElem(EBML_ID_CODEC_DELAY, ebmlUintBytes(6_500_000)),
      ebmlElem(EBML_ID_SEEK_PRE_ROLL, ebmlUintBytes(80_000_000)),
      ebmlElem(EBML_ID_AUDIO, concatBytes([
        ebmlElem(EBML_ID_SAMPLING_FREQ, ebmlFloat64Bytes(audioRate)),
        ebmlElem(EBML_ID_CHANNELS, ebmlUintBytes(audioChannels)),
      ])),
    ])));
  }
  const tracksElem = ebmlElem(EBML_ID_TRACKS, concatBytes(trackEntries));

  const packets = [];
  for (let i = 0; i < videoSamples.length; i++) {
    const s = videoSamples[i];
    packets.push({ trackNum: 1, tsMs: Math.trunc(s.timestampUs / 1000), isKey: Boolean(s.isKeyframe), data: toU8(s.data), seq: i });
  }
  if (includeAudio) {
    for (let i = 0; i < audioSamples.length; i++) {
      const s = audioSamples[i];
      packets.push({ trackNum: 2, tsMs: Math.trunc(s.timestampUs / 1000), isKey: true, data: toU8(s.data), seq: i });
    }
  }
  packets.sort((a, b) => {
    if (a.tsMs !== b.tsMs) return a.tsMs - b.tsMs;
    if (a.trackNum !== b.trackNum) return a.trackNum - b.trackNum;
    return a.seq - b.seq;
  });

  const cues = [];
  const clusterElems = [];
  let clustersBytes = 0;
  const baseSegOffset = infoElem.length + tracksElem.length;
  let curParts = [];
  let clusterStartMs = 0;
  let clusterOpen = false;

  const flushCluster = () => {
    if (!clusterOpen) return;
    cues.push({ timeMs: Math.max(clusterStartMs, 0), clusterPos: baseSegOffset + clustersBytes });
    const elem = ebmlElem(EBML_ID_CLUSTER, concatBytes(curParts));
    clusterElems.push(elem);
    clustersBytes += elem.length;
    curParts = [];
    clusterOpen = false;
  };

  for (const pkt of packets) {
    const needNew = !clusterOpen
      || (pkt.trackNum === 1 && pkt.isKey && pkt.tsMs - clusterStartMs >= 1000)
      || (pkt.tsMs - clusterStartMs >= 30000)
      || (pkt.tsMs < clusterStartMs);
    if (needNew) {
      flushCluster();
      clusterStartMs = Math.max(pkt.tsMs, 0);
      curParts.push(ebmlElem(EBML_ID_TIMESTAMP, ebmlUintBytes(clusterStartMs)));
      clusterOpen = true;
    }
    const rel = clampInt(pkt.tsMs - clusterStartMs, -32768, 32767);
    const trackVint = ebmlVintSizeBytes(pkt.trackNum);
    const blk = new Uint8Array(trackVint.length + 3 + pkt.data.length);
    blk.set(trackVint, 0);
    putU16BE(blk, trackVint.length, rel & 0xffff);
    blk[trackVint.length + 2] = pkt.isKey ? 0x80 : 0x00;
    blk.set(pkt.data, trackVint.length + 3);
    curParts.push(ebmlElem(EBML_ID_SIMPLE_BLOCK, blk));
  }
  flushCluster();

  const cuePoints = cues.map((c) => ebmlElem(EBML_ID_CUE_POINT, concatBytes([
    ebmlElem(EBML_ID_CUE_TIME, ebmlUintBytes(c.timeMs)),
    ebmlElem(EBML_ID_CUE_TRACK_POSITIONS, concatBytes([
      ebmlElem(EBML_ID_CUE_TRACK, ebmlUintBytes(1)),
      ebmlElem(EBML_ID_CUE_CLUSTER_POS, ebmlUintBytes(c.clusterPos)),
    ])),
  ])));
  const cuesElem = ebmlElem(EBML_ID_CUES, concatBytes(cuePoints));

  const segPayloadLen = infoElem.length + tracksElem.length + clustersBytes + cuesElem.length;
  return concatBytes([
    ebmlHeader,
    ebmlIDBytes(EBML_ID_SEGMENT),
    ebmlVintSizeBytes(segPayloadLen),
    infoElem,
    tracksElem,
    ...clusterElems,
    cuesElem,
  ]);
}

// --- WAV PCM16 & Ogg/Opus Audio Encoders -------------------------------------

export function encodeWAV(samplesInt16, sampleRate, channels) {
  if (!sampleRate || sampleRate <= 0 || !channels || channels <= 0 || channels > 8) {
    throw new Error('Invalid WAV audio parameters.');
  }
  const dataBytes = samplesInt16.length * 2;
  const out = new Uint8Array(44 + dataBytes);
  out.set(asciiEncoder.encode('RIFF'), 0);
  putU32LE(out, 4, (36 + dataBytes) >>> 0);
  out.set(asciiEncoder.encode('WAVEfmt '), 8);
  putU32LE(out, 16, 16);
  putU16LE(out, 20, 1);
  putU16LE(out, 22, channels);
  putU32LE(out, 24, sampleRate);
  const blockAlign = channels * 2;
  putU32LE(out, 28, sampleRate * blockAlign);
  putU16LE(out, 32, blockAlign);
  putU16LE(out, 34, 16);
  out.set(asciiEncoder.encode('data'), 36);
  putU32LE(out, 40, dataBytes >>> 0);
  for (let i = 0; i < samplesInt16.length; i++) {
    putU16LE(out, 44 + i * 2, samplesInt16[i] & 0xffff);
  }
  return out;
}

export function buildOpusHead(channels, inputSampleRate) {
  const ch = channels > 0 ? channels : 2;
  const sr = inputSampleRate > 0 ? inputSampleRate : 48000;
  const out = new Uint8Array(19);
  out.set(asciiEncoder.encode('OpusHead'), 0);
  out[8] = 1;
  out[9] = ch & 0xff;
  putU16LE(out, 10, 312);
  putU32LE(out, 12, sr >>> 0);
  putU16LE(out, 16, 0);
  out[18] = 0;
  return out;
}

const OGG_CRC_TABLE = (() => {
  const t = new Uint32Array(256);
  for (let i = 0; i < 256; i++) {
    let r = (i << 24) >>> 0;
    for (let j = 0; j < 8; j++) {
      r = (r & 0x80000000) ? (((r << 1) ^ 0x04c11db7) >>> 0) : ((r << 1) >>> 0);
    }
    t[i] = r;
  }
  return t;
})();

export function oggCRC32(bytes) {
  const data = toU8(bytes);
  let crc = 0;
  for (let i = 0; i < data.length; i++) {
    crc = (((crc << 8) >>> 0) ^ OGG_CRC_TABLE[((crc >>> 24) ^ data[i]) & 0xff]) >>> 0;
  }
  return crc >>> 0;
}

function makeOggPage(headerType, granule, serial, seq, packets) {
  const segTable = [];
  let totalBody = 0;
  for (const pkt of packets) {
    let rem = pkt.length;
    totalBody += rem;
    while (rem >= 255) {
      segTable.push(255);
      rem -= 255;
    }
    segTable.push(rem);
  }
  const page = new Uint8Array(27 + segTable.length + totalBody);
  page.set(asciiEncoder.encode('OggS'), 0);
  page[4] = 0;
  page[5] = headerType;
  const gLo = granule % 0x100000000;
  const gHi = Math.floor(granule / 0x100000000);
  putU32LE(page, 6, gLo >>> 0);
  putU32LE(page, 10, gHi >>> 0);
  putU32LE(page, 14, serial >>> 0);
  putU32LE(page, 18, seq >>> 0);
  page[26] = segTable.length;
  for (let i = 0; i < segTable.length; i++) page[27 + i] = segTable[i];
  let off = 27 + segTable.length;
  for (const pkt of packets) {
    page.set(pkt, off);
    off += pkt.length;
  }
  putU32LE(page, 22, oggCRC32(page));
  return page;
}

export function muxOggOpus(packets, channels, inputSampleRate) {
  if (!packets || packets.length === 0) throw new Error('At least one Opus packet is required.');
  const serial = 0x4c554f50;
  const pages = [];
  let seq = 0;

  pages.push(makeOggPage(0x02, 0, serial, seq++, [buildOpusHead(channels, inputSampleRate)]));

  const vendor = asciiEncoder.encode('LibreUtils');
  const tags = new Uint8Array(8 + 4 + vendor.length + 4);
  tags.set(asciiEncoder.encode('OpusTags'), 0);
  putU32LE(tags, 8, vendor.length);
  tags.set(vendor, 12);
  putU32LE(tags, 12 + vendor.length, 0);
  pages.push(makeOggPage(0x00, 0, serial, seq++, [tags]));

  let granule = 312;
  let batch = [];
  for (let i = 0; i < packets.length; i++) {
    const pkt = packets[i];
    granule += pkt.samples48k > 0 ? pkt.samples48k : 960;
    batch.push(toU8(pkt.data));
    const isLast = i === packets.length - 1;
    if (isLast || batch.length >= 25) {
      pages.push(makeOggPage(isLast ? 0x04 : 0x00, granule, serial, seq++, batch));
      batch = [];
    }
  }
  return concatBytes(pages);
}

export function verifyOggOpus(bytes) {
  const data = toU8(bytes);
  const info = { pages: 0, channels: 0, preSkip: 0, sampleRate: 0, granulePos: 0, durationSec: 0 };
  let pos = 0;
  while (pos < data.length) {
    if (pos + 27 > data.length || readAscii(data, pos, pos + 4) !== 'OggS') {
      throw new Error('Corrupt Ogg: invalid OggS header.');
    }
    const numSegs = data[pos + 26];
    if (pos + 27 + numSegs > data.length) throw new Error('Corrupt Ogg: truncated segment table.');
    let bodyLen = 0;
    for (let i = 0; i < numSegs; i++) bodyLen += data[pos + 27 + i];
    const pageEnd = pos + 27 + numSegs + bodyLen;
    if (pageEnd > data.length) throw new Error('Corrupt Ogg: truncated page body.');
    const storedCRC = u32LE(data, pos + 22);
    const copy = data.slice(pos, pageEnd);
    copy[22] = 0; copy[23] = 0; copy[24] = 0; copy[25] = 0;
    if (oggCRC32(copy) !== storedCRC) throw new Error('Corrupt Ogg: CRC mismatch.');

    const body = data.subarray(pos + 27 + numSegs, pageEnd);
    const granule = u32LE(data, pos + 6) + u32LE(data, pos + 10) * 0x100000000;
    if (info.pages === 0) {
      if (body.length < 19 || readAscii(body, 0, 8) !== 'OpusHead') {
        throw new Error('Corrupt Ogg: first packet is not OpusHead.');
      }
      info.channels = body[9];
      info.preSkip = u16LE(body, 10);
      info.sampleRate = u32LE(body, 12);
    }
    if (granule > info.granulePos) info.granulePos = granule;
    info.pages++;
    pos = pageEnd;
  }
  if (info.pages < 3) throw new Error('Corrupt Ogg: fewer than 3 pages.');
  if (info.granulePos > info.preSkip) info.durationSec = (info.granulePos - info.preSkip) / 48000;
  return info;
}

// --- GIF89a / Median-Cut / LZW Animated GIF Encoder --------------------------

function buildMedianCutPalette(frames, pixelCount, maxColors) {
  const totalPixels = frames.length * pixelCount;
  const step = Math.max(Math.trunc(totalPixels / 16384), 1);
  const samples = [];
  let idx = 0;
  for (let f = 0; f < frames.length; f++) {
    const rgba = frames[f].rgba;
    for (let p = 0; p < pixelCount; p++) {
      if (idx % step === 0) {
        const off = p * 4;
        samples.push((rgba[off] << 16) | (rgba[off + 1] << 8) | rgba[off + 2]);
      }
      idx++;
    }
  }
  if (samples.length === 0) return new Uint8Array(maxColors * 3);

  const measure = (px) => {
    let minR = (px[0] >>> 16) & 0xff; let maxR = minR;
    let minG = (px[0] >>> 8) & 0xff; let maxG = minG;
    let minB = px[0] & 0xff; let maxB = minB;
    for (let i = 1; i < px.length; i++) {
      const c = px[i];
      const r = (c >>> 16) & 0xff;
      const g = (c >>> 8) & 0xff;
      const b = c & 0xff;
      if (r < minR) minR = r;
      if (r > maxR) maxR = r;
      if (g < minG) minG = g;
      if (g > maxG) maxG = g;
      if (b < minB) minB = b;
      if (b > maxB) maxB = b;
    }
    const dr = maxR - minR;
    const dg = maxG - minG;
    const db = maxB - minB;
    if (dr >= dg && dr >= db) return { ch: 0, span: dr };
    if (dg >= db) return { ch: 1, span: dg };
    return { ch: 2, span: db };
  };

  const m0 = measure(samples);
  const buckets = [{ pixels: samples, ch: m0.ch, span: m0.span }];

  while (buckets.length < maxColors) {
    let bestIdx = -1;
    let bestSpan = 0;
    let bestCount = 0;
    for (let i = 0; i < buckets.length; i++) {
      const bk = buckets[i];
      if (bk.pixels.length < 2 || bk.span === 0) continue;
      if (bestIdx === -1 || bk.span > bestSpan || (bk.span === bestSpan && bk.pixels.length > bestCount)) {
        bestIdx = i;
        bestSpan = bk.span;
        bestCount = bk.pixels.length;
      }
    }
    if (bestIdx === -1) break;
    const bk = buckets[bestIdx];
    const splitCh = bk.ch;
    bk.pixels.sort((a, b) => {
      const av = splitCh === 0 ? ((a >>> 16) & 0xff) : splitCh === 1 ? ((a >>> 8) & 0xff) : (a & 0xff);
      const bv = splitCh === 0 ? ((b >>> 16) & 0xff) : splitCh === 1 ? ((b >>> 8) & 0xff) : (b & 0xff);
      if (av !== bv) return av - bv;
      return a - b;
    });
    const mid = Math.trunc(bk.pixels.length / 2);
    const leftPx = bk.pixels.slice(0, mid);
    const rightPx = bk.pixels.slice(mid);
    const lm = measure(leftPx);
    const rm = measure(rightPx);
    buckets[bestIdx] = { pixels: leftPx, ch: lm.ch, span: lm.span };
    buckets.push({ pixels: rightPx, ch: rm.ch, span: rm.span });
  }

  const palette = new Uint8Array(maxColors * 3);
  for (let i = 0; i < buckets.length; i++) {
    const px = buckets[i].pixels;
    let sumR = 0; let sumG = 0; let sumB = 0;
    for (let j = 0; j < px.length; j++) {
      const c = px[j];
      sumR += (c >>> 16) & 0xff;
      sumG += (c >>> 8) & 0xff;
      sumB += c & 0xff;
    }
    const n = px.length;
    palette[i * 3] = Math.trunc((sumR + Math.trunc(n / 2)) / n);
    palette[i * 3 + 1] = Math.trunc((sumG + Math.trunc(n / 2)) / n);
    palette[i * 3 + 2] = Math.trunc((sumB + Math.trunc(n / 2)) / n);
  }
  return palette;
}

function mapFrameToPalette(rgba, palette, out) {
  const cache = new Int16Array(32768);
  cache.fill(-1);
  const nColors = palette.length / 3;
  for (let p = 0; p < out.length; p++) {
    const off = p * 4;
    const r = rgba[off];
    const g = rgba[off + 1];
    const b = rgba[off + 2];
    const key = ((r >> 3) << 10) | ((g >> 3) << 5) | (b >> 3);
    const cached = cache[key];
    if (cached >= 0) {
      out[p] = cached;
      continue;
    }
    const qr = (r & ~7) | 4;
    const qg = (g & ~7) | 4;
    const qb = (b & ~7) | 4;
    let bestIdx = 0;
    let bestDist = 0x3fffffff;
    for (let ci = 0; ci < nColors; ci++) {
      const dr = qr - palette[ci * 3];
      const dg = qg - palette[ci * 3 + 1];
      const db = qb - palette[ci * 3 + 2];
      const d = dr * dr + dg * dg + db * db;
      if (d < bestDist) {
        bestDist = d;
        bestIdx = ci;
        if (d === 0) break;
      }
    }
    cache[key] = bestIdx;
    out[p] = bestIdx;
  }
}

function encodeLZW(indices, minCodeSize) {
  const clearCode = 1 << minCodeSize;
  const eoiCode = clearCode + 1;
  let nextCode = eoiCode + 1;
  let codeSize = minCodeSize + 1;

  const tableSize = 8192;
  const tableMask = tableSize - 1;
  const keys = new Int32Array(tableSize);
  const vals = new Int16Array(tableSize);
  const resetTable = () => {
    keys.fill(-1);
    nextCode = eoiCode + 1;
    codeSize = minCodeSize + 1;
  };
  resetTable();

  const out = [];
  let bitBuf = 0;
  let bitCount = 0;
  const emit = (code) => {
    bitBuf |= (code << bitCount);
    bitCount += codeSize;
    while (bitCount >= 8) {
      out.push(bitBuf & 0xff);
      bitBuf >>>= 8;
      bitCount -= 8;
    }
  };

  emit(clearCode);
  if (indices.length === 0) {
    emit(eoiCode);
    if (bitCount > 0) out.push(bitBuf & 0xff);
    return new Uint8Array(out);
  }

  let prefix = indices[0];
  for (let i = 1; i < indices.length; i++) {
    const k = indices[i];
    const pair = (prefix << 8) | k;
    let h = ((Math.imul(pair, 2654435761) >>> 19) & tableMask);
    let found = -1;
    while (true) {
      const kh = keys[h];
      if (kh === -1) break;
      if (kh === pair) {
        found = vals[h];
        break;
      }
      h = (h + 1) & tableMask;
    }
    if (found >= 0) {
      prefix = found;
      continue;
    }
    emit(prefix);
    if (nextCode < 4096) {
      keys[h] = pair;
      vals[h] = nextCode;
      if (nextCode === (1 << codeSize) && codeSize < 12) codeSize++;
      nextCode++;
    } else {
      emit(clearCode);
      resetTable();
    }
    prefix = k;
  }
  emit(prefix);
  emit(eoiCode);
  if (bitCount > 0) out.push(bitBuf & 0xff);
  return new Uint8Array(out);
}

function gifSubBlocks(data) {
  const parts = [];
  let pos = 0;
  while (pos < data.length) {
    const n = Math.min(data.length - pos, 255);
    const blk = new Uint8Array(1 + n);
    blk[0] = n;
    blk.set(data.subarray(pos, pos + n), 1);
    parts.push(blk);
    pos += n;
  }
  parts.push(new Uint8Array([0]));
  return concatBytes(parts);
}

export function encodeGIF(width, height, frames) {
  if (width <= 0 || height <= 0 || width > MAX_GIF_DIMENSION || height > MAX_GIF_DIMENSION) {
    throw new Error(`GIF dimensions ${width}x${height} exceed the ${MAX_GIF_DIMENSION}px cap.`);
  }
  if (!frames || frames.length === 0) throw new Error('At least one frame is required for GIF.');
  if (frames.length > MAX_GIF_FRAMES) throw new Error(`Animated GIF exceeds the ${MAX_GIF_FRAMES}-frame limit.`);
  const pixelCount = width * height;
  let totalCs = 0;
  for (let i = 0; i < frames.length; i++) {
    if (frames[i].rgba.length !== pixelCount * 4) {
      throw new Error(`Frame ${i} RGBA length mismatch.`);
    }
    totalCs += Math.max(frames[i].delayCs || 0, 2);
  }
  if (totalCs / 100.0 > MAX_GIF_DURATION_SEC + 0.5) {
    throw new Error('Animated GIF exceeds the 30-second limit.');
  }

  const palette = buildMedianCutPalette(frames, pixelCount, 256);
  const header = new Uint8Array(13);
  header.set(asciiEncoder.encode('GIF89a'), 0);
  putU16LE(header, 6, width);
  putU16LE(header, 8, height);
  header[10] = 0xf7;
  header[11] = 0;
  header[12] = 0;

  const netscape = new Uint8Array([
    0x21, 0xff, 0x0b,
    0x4e, 0x45, 0x54, 0x53, 0x43, 0x41, 0x50, 0x45, 0x32, 0x2e, 0x30,
    0x03, 0x01, 0x00, 0x00, 0x00,
  ]);

  const parts = [header, palette, netscape];
  const indices = new Uint8Array(pixelCount);

  for (let i = 0; i < frames.length; i++) {
    const d = Math.max(frames[i].delayCs || 0, 2);
    const gceAndDesc = new Uint8Array(19);
    gceAndDesc.set([0x21, 0xf9, 0x04, 0x04, d & 0xff, (d >>> 8) & 0xff, 0x00, 0x00], 0);
    gceAndDesc[8] = 0x2c;
    putU16LE(gceAndDesc, 13, width);
    putU16LE(gceAndDesc, 15, height);
    gceAndDesc[17] = 0x00;
    gceAndDesc[18] = 8; // LZW min code size
    mapFrameToPalette(frames[i].rgba, palette, indices);
    parts.push(gceAndDesc, gifSubBlocks(encodeLZW(indices, 8)));
  }

  parts.push(new Uint8Array([0x3b]));
  return concatBytes(parts);
}

export function inspectGIF(bytes) {
  const data = toU8(bytes);
  if (data.length < 14) throw new Error('Corrupt GIF: file too short.');
  const version = readAscii(data, 0, 6);
  if (version !== 'GIF87a' && version !== 'GIF89a') throw new Error('Corrupt GIF: invalid header.');
  const info = {
    version,
    width: u16LE(data, 6),
    height: u16LE(data, 8),
    frameCount: 0,
    durationSec: 0,
    hasNetscape: false,
  };
  let pos = 13;
  if (data[10] & 0x80) {
    const gctSize = 3 * (1 << ((data[10] & 0x07) + 1));
    if (pos + gctSize > data.length) throw new Error('Corrupt GIF: truncated global color table.');
    pos += gctSize;
  }
  let pendingDelayCs = 0;
  let totalCs = 0;
  let sawTrailer = false;

  while (pos < data.length) {
    const b = data[pos++];
    if (b === 0x3b) {
      sawTrailer = true;
      break;
    } else if (b === 0x21) {
      if (pos >= data.length) throw new Error('Corrupt GIF: truncated extension.');
      const label = data[pos++];
      if (label === 0xf9 && pos + 6 <= data.length && data[pos] === 4) {
        pendingDelayCs = u16LE(data, pos + 2);
      } else if (label === 0xff && pos + 12 <= data.length && data[pos] === 11) {
        if (readAscii(data, pos + 1, pos + 12) === 'NETSCAPE2.0') info.hasNetscape = true;
      }
      while (pos < data.length) {
        const subLen = data[pos++];
        if (subLen === 0) break;
        if (pos + subLen > data.length) throw new Error('Corrupt GIF: truncated extension sub-block.');
        pos += subLen;
      }
    } else if (b === 0x2c) {
      if (pos + 9 > data.length) throw new Error('Corrupt GIF: truncated image descriptor.');
      const imgPacked = data[pos + 8];
      pos += 9;
      if (imgPacked & 0x80) {
        const lctSize = 3 * (1 << ((imgPacked & 0x07) + 1));
        if (pos + lctSize > data.length) throw new Error('Corrupt GIF: truncated local color table.');
        pos += lctSize;
      }
      if (pos >= data.length) throw new Error('Corrupt GIF: truncated LZW code size.');
      pos++;
      while (pos < data.length) {
        const subLen = data[pos++];
        if (subLen === 0) break;
        if (pos + subLen > data.length) throw new Error('Corrupt GIF: truncated image sub-block.');
        pos += subLen;
      }
      info.frameCount++;
      totalCs += pendingDelayCs > 0 ? pendingDelayCs : 10;
      pendingDelayCs = 0;
    } else {
      throw new Error(`Corrupt GIF: unexpected block 0x${hex2(b)}.`);
    }
  }
  if (!sawTrailer) throw new Error('Corrupt GIF: missing trailer.');
  info.durationSec = totalCs / 100.0;
  return info;
}

// --- Browser WebCodecs Transcoding Pipeline ----------------------------------

const sleep = (ms) => new Promise((resolve) => setTimeout(resolve, ms));

function checkAbort(signal) {
  if (signal?.aborted) throw new DOMException('Conversion cancelled.', 'AbortError');
}

function makeCanvas(width, height) {
  if (typeof OffscreenCanvas === 'function') {
    return new OffscreenCanvas(width, height);
  }
  const canvas = document.createElement('canvas');
  canvas.width = width;
  canvas.height = height;
  return canvas;
}

async function detectWebCodecs() {
  const hasVideo = typeof VideoDecoder === 'function'
    && typeof VideoEncoder === 'function'
    && typeof VideoFrame === 'function'
    && typeof EncodedVideoChunk === 'function';
  const hasAudio = typeof AudioDecoder === 'function'
    && typeof AudioEncoder === 'function'
    && typeof AudioData === 'function'
    && typeof EncodedAudioChunk === 'function';
  const caps = {
    available: hasVideo,
    hasAudio,
    h264: false,
    vp9: false,
    vp8: false,
    aac: false,
    opus: false,
  };
  if (hasVideo) {
    const probeVideo = async (codec) => {
      try {
        const r = await VideoEncoder.isConfigSupported({ codec, width: 640, height: 360, bitrate: 500_000, framerate: 24 });
        return Boolean(r?.supported);
      } catch {
        return false;
      }
    };
    caps.h264 = (await probeVideo('avc1.42001f')) || (await probeVideo('avc1.640028'));
    caps.vp9 = await probeVideo('vp09.00.10.08');
    caps.vp8 = await probeVideo('vp8');
  }
  if (hasAudio) {
    const probeAudio = async (codec) => {
      try {
        const r = await AudioEncoder.isConfigSupported({ codec, sampleRate: 48000, numberOfChannels: 2, bitrate: 96_000 });
        return Boolean(r?.supported);
      } catch {
        return false;
      }
    };
    caps.aac = await probeAudio('mp4a.40.2');
    caps.opus = await probeAudio('opus');
  }
  return caps;
}

async function pickH264Codec(width, height, bitrate, framerate) {
  const candidates = (width * height > 921_600)
    ? ['avc1.640028', 'avc1.420028', 'avc1.4d0028', 'avc1.42001f']
    : ['avc1.42001f', 'avc1.640028', 'avc1.4d001f', 'avc1.420028'];
  for (const codec of candidates) {
    const cfg = { codec, width, height, bitrate, framerate, avc: { format: 'avc' } };
    try {
      const res = await VideoEncoder.isConfigSupported(cfg);
      if (res?.supported) return { codec, config: res.config || cfg };
    } catch {
      // try next profile
    }
  }
  throw new Error('This browser cannot encode H.264 MP4 video with WebCodecs.');
}

async function pickWebMVideoCodec(width, height, bitrate, framerate) {
  const candidates = [
    { codec: 'vp09.00.10.08', codecId: 'V_VP9' },
    { codec: 'vp8', codecId: 'V_VP8' },
  ];
  for (const c of candidates) {
    const cfg = { codec: c.codec, width, height, bitrate, framerate };
    try {
      const res = await VideoEncoder.isConfigSupported(cfg);
      if (res?.supported) return { codec: c.codec, codecId: c.codecId, config: res.config || cfg };
    } catch {
      // try next codec
    }
  }
  throw new Error('This browser cannot encode VP9 or VP8 WebM video with WebCodecs.');
}

async function encodeAudioOpus(pcm, bitrate, signal) {
  const targetRate = 48000;
  const ch = Math.min(Math.max(pcm.channels || 1, 1), 2);
  const resampled = resamplePlanar(pcm.channelsData.slice(0, ch), pcm.sampleRate, targetRate);
  const frameLen = 960; // 20 ms at 48 kHz
  const totalSamples = resampled[0].length;
  const packets = [];
  let opusHead = buildOpusHead(ch, targetRate);
  let encError = null;

  const encoder = new AudioEncoder({
    output: (chunk, meta) => {
      const buf = new Uint8Array(chunk.byteLength);
      chunk.copyTo(buf);
      if (meta?.decoderConfig?.description && packets.length === 0) {
        const desc = toU8(meta.decoderConfig.description);
        if (desc.length >= 19 && readAscii(desc, 0, 8) === 'OpusHead') opusHead = desc.slice();
      }
      packets.push({
        data: buf,
        timestampUs: chunk.timestamp,
        durationUs: chunk.duration || 20_000,
        samples48k: Math.round(((chunk.duration || 20_000) * 48000) / 1_000_000),
      });
    },
    error: (err) => { encError = err; },
  });

  try {
    encoder.configure({
      codec: 'opus',
      sampleRate: targetRate,
      numberOfChannels: ch,
      bitrate: bitrate || 96_000,
    });
    for (let offset = 0; offset < totalSamples; offset += frameLen) {
      checkAbort(signal);
      if (encError) throw encError;
      while (encoder.encodeQueueSize > 16) {
        checkAbort(signal);
        await sleep(5);
      }
      const n = Math.min(frameLen, totalSamples - offset);
      const planar = new Float32Array(n * ch);
      for (let c = 0; c < ch; c++) {
        planar.set(resampled[c].subarray(offset, offset + n), c * n);
      }
      const tsUs = Math.round((offset * 1_000_000) / targetRate);
      const audioData = new AudioData({
        format: 'f32-planar',
        sampleRate: targetRate,
        numberOfFrames: n,
        numberOfChannels: ch,
        timestamp: tsUs,
        data: planar,
      });
      try {
        encoder.encode(audioData);
      } finally {
        audioData.close();
      }
    }
    checkAbort(signal);
    await encoder.flush();
    if (encError) throw encError;
  } finally {
    if (encoder.state !== 'closed') encoder.close();
  }
  return { packets, config: opusHead, sampleRate: targetRate, channels: ch, codec: 'opus' };
}

async function encodeAudioAAC(pcm, bitrate, signal) {
  const ch = Math.min(Math.max(pcm.channels || 1, 1), 2);
  const sampleRate = pcm.sampleRate === 44100 ? 44100 : 48000;
  const resampled = resamplePlanar(pcm.channelsData.slice(0, ch), pcm.sampleRate, sampleRate);
  const frameLen = 1024;
  const totalSamples = resampled[0].length;
  const packets = [];
  let asc = null;
  let encError = null;

  const encoder = new AudioEncoder({
    output: (chunk, meta) => {
      const buf = new Uint8Array(chunk.byteLength);
      chunk.copyTo(buf);
      if (meta?.decoderConfig?.description && !asc) {
        asc = toU8(meta.decoderConfig.description).slice();
      }
      packets.push({
        data: buf,
        timestampUs: chunk.timestamp,
        durationUs: chunk.duration || Math.round((frameLen * 1_000_000) / sampleRate),
        isKeyframe: true,
      });
    },
    error: (err) => { encError = err; },
  });

  try {
    encoder.configure({
      codec: 'mp4a.40.2',
      sampleRate,
      numberOfChannels: ch,
      bitrate: bitrate || 96_000,
    });
    for (let offset = 0; offset < totalSamples; offset += frameLen) {
      checkAbort(signal);
      if (encError) throw encError;
      while (encoder.encodeQueueSize > 16) {
        checkAbort(signal);
        await sleep(5);
      }
      const n = Math.min(frameLen, totalSamples - offset);
      const planar = new Float32Array(n * ch);
      for (let c = 0; c < ch; c++) {
        planar.set(resampled[c].subarray(offset, offset + n), c * n);
      }
      const audioData = new AudioData({
        format: 'f32-planar',
        sampleRate,
        numberOfFrames: n,
        numberOfChannels: ch,
        timestamp: Math.round((offset * 1_000_000) / sampleRate),
        data: planar,
      });
      try {
        encoder.encode(audioData);
      } finally {
        audioData.close();
      }
    }
    checkAbort(signal);
    await encoder.flush();
    if (encError) throw encError;
  } finally {
    if (encoder.state !== 'closed') encoder.close();
  }
  return { packets, config: asc, sampleRate, channels: ch, codec: 'aac' };
}

function resamplePlanar(channelsData, srcRate, dstRate) {
  if (srcRate === dstRate || channelsData.length === 0) return channelsData;
  const srcLen = channelsData[0].length;
  const dstLen = Math.max(1, Math.round((srcLen * dstRate) / srcRate));
  const ratio = srcRate / dstRate;
  return channelsData.map((src) => {
    const dst = new Float32Array(dstLen);
    for (let i = 0; i < dstLen; i++) {
      const pos = i * ratio;
      const idx = Math.floor(pos);
      const frac = pos - idx;
      const a = src[Math.min(idx, srcLen - 1)];
      const b = src[Math.min(idx + 1, srcLen - 1)];
      dst[i] = a + (b - a) * frac;
    }
    return dst;
  });
}

function planarToInt16Interleaved(channelsData) {
  const ch = channelsData.length;
  const frames = channelsData[0]?.length || 0;
  const out = new Int16Array(frames * ch);
  for (let i = 0; i < frames; i++) {
    for (let c = 0; c < ch; c++) {
      const v = Math.max(-1, Math.min(1, channelsData[c][i]));
      out[i * ch + c] = v < 0 ? Math.round(v * 32768) : Math.round(v * 32767);
    }
  }
  return out;
}

function extractAudioDataPlanar(audioData) {
  const ch = audioData.numberOfChannels;
  const frames = audioData.numberOfFrames;
  const fmt = audioData.format || 'f32-planar';
  const result = [];
  if (fmt === 'f32-planar') {
    for (let c = 0; c < ch; c++) {
      const arr = new Float32Array(frames);
      audioData.copyTo(arr, { planeIndex: c, format: 'f32-planar' });
      result.push(arr);
    }
    return result;
  }
  if (fmt === 'f32') {
    const inter = new Float32Array(frames * ch);
    audioData.copyTo(inter, { planeIndex: 0, format: 'f32' });
    for (let c = 0; c < ch; c++) {
      const arr = new Float32Array(frames);
      for (let i = 0; i < frames; i++) arr[i] = inter[i * ch + c];
      result.push(arr);
    }
    return result;
  }
  if (fmt === 's16-planar') {
    for (let c = 0; c < ch; c++) {
      const raw = new Int16Array(frames);
      audioData.copyTo(raw, { planeIndex: c, format: 's16-planar' });
      const arr = new Float32Array(frames);
      for (let i = 0; i < frames; i++) arr[i] = raw[i] / 32768;
      result.push(arr);
    }
    return result;
  }
  const raw = new Int16Array(frames * ch);
  audioData.copyTo(raw, { planeIndex: 0, format: 's16' });
  for (let c = 0; c < ch; c++) {
    const arr = new Float32Array(frames);
    for (let i = 0; i < frames; i++) arr[i] = raw[i * ch + c] / 32768;
    result.push(arr);
  }
  return result;
}

async function decodeAudioFromTrack(fileBytes, audioTrack, signal) {
  if (typeof AudioDecoder === 'function' && audioTrack && audioTrack.samples.length > 0) {
    const cfg = {
      codec: audioTrack.codecString || 'opus',
      sampleRate: audioTrack.sampleRate || 48000,
      numberOfChannels: audioTrack.channels || 2,
    };
    if (cfg.codec === 'opus') {
      cfg.description = buildOpusHead(cfg.numberOfChannels, cfg.sampleRate);
    } else if (audioTrack.config && audioTrack.config.length > 0) {
      cfg.description = audioTrack.config;
    }
    let supported = false;
    try {
      const res = await AudioDecoder.isConfigSupported(cfg);
      supported = Boolean(res?.supported);
    } catch {
      supported = false;
    }
    if (supported) {
      const chunks = [];
      let sampleRate = cfg.sampleRate;
      let channels = cfg.numberOfChannels;
      let decErr = null;
      const decoder = new AudioDecoder({
        output: (ad) => {
          try {
            sampleRate = ad.sampleRate;
            channels = ad.numberOfChannels;
            chunks.push(extractAudioDataPlanar(ad));
          } finally {
            ad.close();
          }
        },
        error: (err) => { decErr = err; },
      });
      try {
        decoder.configure(cfg);
        for (const s of audioTrack.samples) {
          checkAbort(signal);
          if (decErr) throw decErr;
          while (decoder.decodeQueueSize > 24) {
            checkAbort(signal);
            await sleep(5);
          }
          decoder.decode(new EncodedAudioChunk({
            type: 'key',
            timestamp: s.timestampUs,
            duration: s.durationUs,
            data: fileBytes.subarray(s.offset, s.offset + s.size),
          }));
        }
        await decoder.flush();
        if (decErr) throw decErr;
      } finally {
        if (decoder.state !== 'closed') decoder.close();
      }
      if (chunks.length > 0) {
        const total = chunks.reduce((sum, chs) => sum + chs[0].length, 0);
        const merged = Array.from({ length: channels }, () => new Float32Array(total));
        let off = 0;
        for (const chs of chunks) {
          const n = chs[0].length;
          for (let c = 0; c < channels; c++) merged[c].set(chs[Math.min(c, chs.length - 1)], off);
          off += n;
        }
        return { sampleRate, channels, channelsData: merged };
      }
    }
  }

  // Fallback: OfflineAudioContext / AudioContext.decodeAudioData.
  const Ctx = window.AudioContext || window.webkitAudioContext;
  if (typeof Ctx === 'function') {
    const ctx = new Ctx();
    try {
      const audioBuf = await ctx.decodeAudioData(fileBytes.slice().buffer);
      const channelsData = [];
      for (let c = 0; c < audioBuf.numberOfChannels; c++) {
        channelsData.push(audioBuf.getChannelData(c).slice());
      }
      return {
        sampleRate: audioBuf.sampleRate,
        channels: audioBuf.numberOfChannels,
        channelsData,
      };
    } finally {
      await ctx.close().catch(() => {});
    }
  }
  throw new Error('Could not decode audio track from this file.');
}

// Decode video frames via WebCodecs VideoDecoder (primary) or <video> stepping fallback.
async function forEachDecodedFrame(fileBytes, container, videoTrack, onFrame, onProgress, signal) {
  let usedDirect = false;
  if (videoTrack && videoTrack.samples.length > 0 && typeof VideoDecoder === 'function') {
    const cfg = {
      codec: videoTrack.codecString,
      codedWidth: videoTrack.width || undefined,
      codedHeight: videoTrack.height || undefined,
    };
    if (videoTrack.config && videoTrack.config.length > 0 && videoTrack.codecString.startsWith('avc')) {
      cfg.description = videoTrack.config;
    }
    let supported = false;
    try {
      const res = await VideoDecoder.isConfigSupported(cfg);
      supported = Boolean(res?.supported);
    } catch {
      supported = false;
    }
    if (supported) {
      usedDirect = true;
      let decErr = null;
      let chain = Promise.resolve();
      const total = videoTrack.samples.length;
      let decodedCount = 0;
      const decoder = new VideoDecoder({
        output: (frame) => {
          decodedCount++;
          const pct = Math.min(1, decodedCount / total);
          chain = chain.then(async () => {
            try {
              if (!signal?.aborted) {
                await onFrame(frame, pct);
              }
            } finally {
              frame.close();
            }
          }).catch((err) => {
            if (!decErr) decErr = err;
          });
        },
        error: (err) => { decErr = err; },
      });

      try {
        decoder.configure(cfg);
        for (let i = 0; i < total; i++) {
          checkAbort(signal);
          if (decErr) throw decErr;
          while (decoder.decodeQueueSize > 8) {
            checkAbort(signal);
            await sleep(5);
          }
          const s = videoTrack.samples[i];
          decoder.decode(new EncodedVideoChunk({
            type: s.isKeyframe ? 'key' : 'delta',
            timestamp: s.timestampUs,
            duration: s.durationUs,
            data: fileBytes.subarray(s.offset, s.offset + s.size),
          }));
          if (onProgress && i % 4 === 0) onProgress(Math.min(0.85, (i / total) * 0.85));
        }
        await decoder.flush();
        await chain;
        if (decErr) throw decErr;
      } finally {
        if (decoder.state !== 'closed') decoder.close();
      }
      return;
    }
  }

  if (usedDirect) return;

  // Fallback: <video> element frame stepping for browser-playable files.
  const mime = container === 'webm' ? 'video/webm' : container === 'mov' ? 'video/quicktime' : 'video/mp4';
  const url = URL.createObjectURL(new Blob([fileBytes], { type: mime }));
  const video = document.createElement('video');
  video.muted = true;
  video.playsInline = true;
  video.preload = 'auto';
  video.src = url;
  try {
    await new Promise((resolve, reject) => {
      video.onloadedmetadata = resolve;
      video.onerror = () => reject(new Error('Browser cannot decode this video codec or container.'));
    });
    const dur = Number.isFinite(video.duration) && video.duration > 0 ? video.duration : 2.0;
    const stepFps = 15;
    const totalFrames = Math.max(1, Math.round(dur * stepFps));
    const stepSec = 1 / stepFps;
    for (let i = 0; i < totalFrames; i++) {
      checkAbort(signal);
      const t = Math.min(dur - 0.001, i * stepSec);
      await new Promise((resolve, reject) => {
        const onSeeked = () => {
          video.removeEventListener('seeked', onSeeked);
          resolve();
        };
        video.addEventListener('seeked', onSeeked, { once: true });
        video.onerror = () => reject(new Error('Video frame seek failed.'));
        video.currentTime = Math.max(0, t);
      });
      const tsUs = Math.round(i * stepSec * 1_000_000);
      const frame = new VideoFrame(video, { timestamp: tsUs, duration: Math.round(stepSec * 1_000_000) });
      try {
        await onFrame(frame, (i + 1) / totalFrames);
      } finally {
        frame.close();
      }
      if (onProgress) onProgress(Math.min(0.9, ((i + 1) / totalFrames) * 0.9));
    }
  } finally {
    video.removeAttribute('src');
    video.load();
    URL.revokeObjectURL(url);
  }
}

async function generateSyntheticSampleMP4(caps) {
  if (!caps.available || !caps.h264) {
    throw new Error('This browser does not support WebCodecs H.264 encoding needed to synthesize the sample MP4.');
  }
  const width = 960;
  const height = 540;
  const fps = 24;
  const durationSec = 2.0;
  const totalFrames = Math.round(durationSec * fps);
  const frameDurUs = Math.round(1_000_000 / fps);
  const bitrate = 2_400_000;

  const picked = await pickH264Codec(width, height, bitrate, fps);
  const canvas = makeCanvas(width, height);
  const ctx = canvas.getContext('2d');

  const videoSamples = [];
  let avcC = null;
  let encErr = null;
  const encoder = new VideoEncoder({
    output: (chunk, meta) => {
      const buf = new Uint8Array(chunk.byteLength);
      chunk.copyTo(buf);
      if (meta?.decoderConfig?.description && !avcC) {
        avcC = toU8(meta.decoderConfig.description).slice();
      }
      videoSamples.push({
        data: buf,
        timestampUs: chunk.timestamp,
        durationUs: chunk.duration || frameDurUs,
        isKeyframe: chunk.type === 'key',
      });
    },
    error: (err) => { encErr = err; },
  });

  try {
    encoder.configure(picked.config);
    for (let i = 0; i < totalFrames; i++) {
      while (encoder.encodeQueueSize > 8) await sleep(5);
      if (encErr) throw encErr;
      const t = i / totalFrames;

      // Rich high-frequency animated pattern so compression makes a real size difference.
      const grad = ctx.createLinearGradient(0, 0, width, height);
      grad.addColorStop(0, `hsl(${Math.round(t * 360)}, 75%, 24%)`);
      grad.addColorStop(0.5, `hsl(${Math.round((t * 360 + 120) % 360)}, 70%, 42%)`);
      grad.addColorStop(1, `hsl(${Math.round((t * 360 + 240) % 360)}, 80%, 28%)`);
      ctx.fillStyle = grad;
      ctx.fillRect(0, 0, width, height);

      // Moving high-contrast checkerboard bars and circles for genuine spatial detail.
      const shift = Math.round(t * 320);
      for (let y = 0; y < height; y += 36) {
        for (let x = 0; x < width; x += 36) {
          if (((x + y + shift) >> 5) % 2 === 0) {
            ctx.fillStyle = 'rgba(255, 255, 255, 0.16)';
            ctx.fillRect(x, y, 24, 24);
          }
        }
      }
      const cx = width * (0.2 + 0.6 * (0.5 + 0.5 * Math.sin(t * Math.PI * 2)));
      const cy = height * (0.5 + 0.25 * Math.cos(t * Math.PI * 4));
      ctx.fillStyle = '#ffffff';
      ctx.beginPath();
      ctx.arc(cx, cy, 56, 0, Math.PI * 2);
      ctx.fill();

      ctx.fillStyle = '#141517';
      ctx.font = 'bold 42px monospace';
      ctx.fillText(`SAMPLE ${String(i + 1).padStart(2, '0')}/${totalFrames}`, 44, 72);
      ctx.font = '24px monospace';
      ctx.fillText(`${width}x${height} ${fps}fps`, 44, 110);

      const frame = new VideoFrame(canvas, { timestamp: i * frameDurUs, duration: frameDurUs });
      try {
        encoder.encode(frame, { keyFrame: i % fps === 0 });
      } finally {
        frame.close();
      }
    }
    await encoder.flush();
    if (encErr) throw encErr;
  } finally {
    if (encoder.state !== 'closed') encoder.close();
  }

  // Synthesize a 2-second 48kHz stereo dual-tone audio track (440 Hz + 660 Hz).
  let audioRes = null;
  if (caps.hasAudio && (caps.aac || caps.opus)) {
    const sr = 48000;
    const totalSmp = Math.round(sr * durationSec);
    const left = new Float32Array(totalSmp);
    const right = new Float32Array(totalSmp);
    for (let i = 0; i < totalSmp; i++) {
      const env = Math.min(1, i / 1200, (totalSmp - i) / 1200);
      left[i] = 0.25 * env * Math.sin((2 * Math.PI * 440 * i) / sr);
      right[i] = 0.25 * env * Math.sin((2 * Math.PI * 660 * i) / sr);
    }
    const pcm = { sampleRate: sr, channels: 2, channelsData: [left, right] };
    audioRes = caps.aac
      ? await encodeAudioAAC(pcm, 128_000, null)
      : await encodeAudioOpus(pcm, 128_000, null);
  }

  return muxMP4({
    width,
    height,
    videoCodec: 'avc1',
    videoConfig: avcC,
    videoSamples,
    hasAudio: Boolean(audioRes),
    audioCodec: audioRes?.codec || 'opus',
    audioRate: audioRes?.sampleRate || 48000,
    audioChannels: audioRes?.channels || 2,
    audioConfig: audioRes?.config || null,
    audioSamples: audioRes?.packets || [],
  });
}

// --- UI Helpers & Tool Initialization ----------------------------------------

function formatDuration(sec) {
  if (!Number.isFinite(sec) || sec <= 0) return '0.0 s';
  if (sec < 60) return `${sec.toFixed(1)} s`;
  const m = Math.floor(sec / 60);
  const s = (sec % 60).toFixed(1).padStart(4, '0');
  return `${m}m ${s}s`;
}

function formatBitrate(bps) {
  if (!Number.isFinite(bps) || bps <= 0) return '—';
  if (bps >= 1_000_000) return `${(bps / 1_000_000).toFixed(2)} Mbps`;
  return `${Math.round(bps / 1000)} kbps`;
}

function baseName(filename) {
  const dot = filename.lastIndexOf('.');
  return dot > 0 ? filename.slice(0, dot) : filename;
}

function outputExtAndMime(mode) {
  switch (mode) {
    case 'mp4': return { ext: 'mp4', mime: 'video/mp4', label: 'MP4 (H.264)' };
    case 'webm': return { ext: 'webm', mime: 'video/webm', label: 'WebM' };
    case 'gif': return { ext: 'gif', mime: 'image/gif', label: 'Animated GIF' };
    case 'wav': return { ext: 'wav', mime: 'audio/wav', label: 'WAV (16-bit PCM)' };
    case 'ogg': return { ext: 'ogg', mime: 'audio/ogg', label: 'OGG (Opus)' };
    default: return { ext: 'bin', mime: 'application/octet-stream', label: mode };
  }
}

export async function init(lu) {
  const { $, $$, el, formatBytes, triggerDownload, setStatus, errorText, bindDropzone, readFile } = lu;

  const dropzone = $('#vc-drop');
  const fileInput = $('#vc-file');
  const sampleBtn = $('#vc-sample');
  const clearBtn = $('#vc-clear');
  const compatBanner = $('#vc-compat');
  const metaCard = $('#vc-meta-card');
  const metaList = $('#vc-meta');
  const gifWarning = $('#vc-gif-warning');
  const progressWrap = $('#vc-progress-wrap');
  const progressLabel = $('#vc-progress-label');
  const progressPct = $('#vc-progress-pct');
  const progressBar = $('#vc-progress');
  const convertBtn = $('#vc-convert');
  const cancelBtn = $('#vc-cancel');
  const statusArea = $('#vc-status');
  const previews = $('#vc-previews');
  const inMeta = $('#vc-in-meta');
  const inVideo = $('#vc-in-video');
  const outPane = $('#vc-out-pane');
  const outMeta = $('#vc-out-meta');
  const outVideo = $('#vc-out-video');
  const outImg = $('#vc-out-img');
  const outAudio = $('#vc-out-audio');
  const resultCard = $('#vc-result');
  const resultName = $('#vc-result-name');
  const resultMeta = $('#vc-result-meta');
  const resultStats = $('#vc-result-stats');
  const downloadBtn = $('#vc-download');
  const formatPills = $$('[data-format]', $('#vc-formats'));
  const videoOpts = $('#vc-video-opts');
  const presetWrap = $('#vc-preset-wrap');
  const stripWrap = $('#vc-strip-wrap');
  const presetSelect = $('#vc-preset');
  const resSelect = $('#vc-res');
  const fpsSelect = $('#vc-fps');
  const stripCheckbox = $('#vc-strip-audio');
  const optsHint = $('#vc-opts-hint');

  const caps = await detectWebCodecs();
  if (!caps.available) {
    compatBanner.textContent = 'WebCodecs (VideoDecoder / VideoEncoder) is not available in this browser. Use a Chromium-based browser or Safari 16.4+ for local video conversion.';
    compatBanner.hidden = false;
  }

  let currentFile = null; // { name, bytes, info, parsed, url }
  let currentOutput = null; // { name, bytes, mime, url }
  let selectedMode = 'mp4';
  let activeAbort = null;

  const revokeInputURL = () => {
    if (currentFile?.url) URL.revokeObjectURL(currentFile.url);
    inVideo.removeAttribute('src');
    inVideo.load();
  };

  const revokeOutputURL = () => {
    if (currentOutput?.url) URL.revokeObjectURL(currentOutput.url);
    currentOutput = null;
    outVideo.removeAttribute('src');
    outVideo.load();
    outImg.removeAttribute('src');
    outAudio.removeAttribute('src');
    outAudio.load();
    outVideo.hidden = true;
    outImg.hidden = true;
    outAudio.hidden = true;
    outPane.hidden = true;
    resultCard.hidden = true;
  };

  const setProgress = (fraction, label) => {
    const pct = Math.max(0, Math.min(100, Math.round(fraction * 100)));
    progressBar.value = pct;
    progressPct.textContent = `${pct}%`;
    if (label) progressLabel.textContent = label;
  };

  const setRunning = (running) => {
    convertBtn.disabled = running || !canConvertNow();
    sampleBtn.disabled = running;
    clearBtn.disabled = running;
    cancelBtn.hidden = !running;
    progressWrap.hidden = !running;
    if (running) dropzone.setAttribute('aria-disabled', 'true');
    else dropzone.removeAttribute('aria-disabled');
    for (const pill of formatPills) pill.disabled = running;
    presetSelect.disabled = running;
    resSelect.disabled = running;
    fpsSelect.disabled = running;
    stripCheckbox.disabled = running;
  };

  const computeCurrentTarget = () => {
    if (!currentFile) return null;
    const { info } = currentFile;
    if (selectedMode === 'wav' || selectedMode === 'ogg') {
      return computeTarget({
        mode: selectedMode,
        preset: presetSelect.value,
        hasAudio: info.hasAudio,
      });
    }
    if (!info.width || !info.height) return null;
    return computeTarget({
      srcWidth: info.width,
      srcHeight: info.height,
      srcFps: info.fps || 30,
      durationSec: info.durationSec,
      mode: selectedMode,
      preset: presetSelect.value,
      resolution: resSelect.value,
      fpsCap: Number(fpsSelect.value) || 0,
      stripAudio: stripCheckbox.checked,
      hasAudio: info.hasAudio,
    });
  };

  const canConvertNow = () => {
    if (!currentFile || !currentFile.info.supported) return false;
    const isAudioOnly = selectedMode === 'wav' || selectedMode === 'ogg';
    if (isAudioOnly) {
      return currentFile.info.hasAudio;
    }
    if (!caps.available && selectedMode !== 'gif') return false;
    const target = computeCurrentTarget();
    if (!target || target.gifExceeded) return false;
    return true;
  };

  const syncControls = () => {
    const isAudioOnly = selectedMode === 'wav' || selectedMode === 'ogg';
    const isGIF = selectedMode === 'gif';
    videoOpts.hidden = isAudioOnly;
    presetWrap.hidden = isGIF;
    stripWrap.hidden = isGIF || isAudioOnly;

    gifWarning.hidden = true;
    gifWarning.textContent = '';

    if (currentFile) {
      const target = computeCurrentTarget();
      if (isGIF && target?.gifExceeded) {
        gifWarning.textContent = target.warning;
        gifWarning.hidden = false;
      } else if (isAudioOnly && !currentFile.info.hasAudio) {
        gifWarning.textContent = 'This video does not contain an audio track to extract.';
        gifWarning.hidden = false;
      }
      if (target && !isAudioOnly) {
        const audioNote = isGIF ? 'no audio' : target.keepAudio ? `audio ${formatBitrate(target.audioBitrate)}` : 'muted (no audio)';
        const bitrateNote = isGIF ? 'GIF89a median-cut' : formatBitrate(target.videoBitrate);
        optsHint.textContent = `Target: ${target.width}×${target.height}, ${target.fps} fps, ${bitrateNote}, ${audioNote}.`;
      } else if (isAudioOnly) {
        optsHint.textContent = selectedMode === 'wav'
          ? 'Extracts uncompressed 16-bit PCM stereo WAV audio with zero video track.'
          : 'Extracts OGG/Opus audio with zero video track.';
      }
    } else {
      optsHint.textContent = isGIF
        ? 'Animated GIF export is capped at 480 px, 15 fps and 30 seconds.'
        : isAudioOnly
          ? 'Audio extraction removes the video track and outputs WAV or OGG/Opus.'
          : 'MP4 uses H.264 and WebM uses VP9/VP8 + Opus, always keeping even dimensions.';
    }

    if (!activeAbort) {
      convertBtn.disabled = !canConvertNow();
    }
  };

  const renderMetadata = (info) => {
    const codecLabel = [info.videoCodec, info.audioCodec].filter(Boolean).join(' + ') || '—';
    const items = [
      ['Container', info.label],
      ['Resolution', info.width && info.height ? `${info.width}×${info.height}` : '—'],
      ['Duration', formatDuration(info.durationSec)],
      ['Size', formatBytes(info.byteSize)],
      ['Codecs', codecLabel],
    ];
    metaList.replaceChildren(...items.map(([k, v]) => el('div', {}, el('dt', { text: k }), el('dd', { text: v }))));
    metaCard.hidden = false;
  };

  const loadVideoBytes = (name, bytes) => {
    revokeInputURL();
    revokeOutputURL();
    currentFile = null;
    metaCard.hidden = true;
    previews.hidden = true;
    clearBtn.hidden = true;

    let info;
    try {
      info = inspectVideo(bytes);
    } catch (err) {
      setStatus(statusArea, errorText(err), 'error');
      syncControls();
      return;
    }

    if (!info.supported) {
      renderMetadata(info);
      setStatus(statusArea, info.unsupportedReason || 'This video codec is not supported in browser WebCodecs.', 'error');
      syncControls();
      return;
    }

    let parsed = null;
    try {
      if (info.container === 'mp4' || info.container === 'mov') parsed = parseMP4(bytes);
      else if (info.container === 'webm' || info.container === 'mkv') parsed = parseEBML(bytes);
    } catch {
      parsed = null;
    }

    const mime = info.container === 'webm' ? 'video/webm'
      : info.container === 'mov' ? 'video/quicktime'
        : info.container === 'mkv' ? 'video/x-matroska'
          : info.container === 'gif' ? 'image/gif'
            : 'video/mp4';
    const url = URL.createObjectURL(new Blob([bytes], { type: mime }));
    currentFile = { name, bytes, info, parsed, url };

    // Update dropzone footer so sample clip also displays its filename cleanly.
    const strip = $('.dropzone-file', dropzone);
    if (strip) {
      strip.replaceChildren(
        el('span', { class: 'dropzone-file-name', text: name }),
        el('span', { class: 'dropzone-file-size', text: formatBytes(bytes.length) }),
      );
      strip.hidden = false;
    }

    renderMetadata(info);
    inMeta.textContent = `${info.label} · ${info.width}×${info.height} · ${formatBytes(bytes.length)}`;
    if (info.container !== 'gif') {
      inVideo.src = url;
    }
    previews.hidden = false;
    clearBtn.hidden = false;
    setStatus(statusArea, `Loaded ${name} (${info.label}, ${info.width}×${info.height}, ${formatDuration(info.durationSec)}).`, 'ok');
    syncControls();
  };

  bindDropzone(dropzone, fileInput, async (files) => {
    const file = files[0];
    if (!file) return;
    try {
      setStatus(statusArea, `Inspecting ${file.name}…`, 'info');
      const bytes = await readFile(file, MAX_FILE_BYTES);
      loadVideoBytes(file.name, bytes);
    } catch (err) {
      setStatus(statusArea, errorText(err), 'error');
    }
  });

  sampleBtn.addEventListener('click', async () => {
    try {
      sampleBtn.disabled = true;
      setStatus(statusArea, 'Generating 2-second sample MP4 clip…', 'info');
      const mp4Bytes = await generateSyntheticSampleMP4(caps);
      loadVideoBytes('sample-clip.mp4', mp4Bytes);
    } catch (err) {
      setStatus(statusArea, errorText(err), 'error');
    } finally {
      sampleBtn.disabled = false;
    }
  });

  clearBtn.addEventListener('click', () => {
    revokeInputURL();
    revokeOutputURL();
    currentFile = null;
    metaCard.hidden = true;
    previews.hidden = true;
    clearBtn.hidden = true;
    const strip = $('.dropzone-file', dropzone);
    if (strip) strip.hidden = true;
    setStatus(statusArea, '', 'info');
    syncControls();
  });

  for (const pill of formatPills) {
    pill.addEventListener('click', () => {
      selectedMode = pill.dataset.format;
      for (const other of formatPills) {
        other.setAttribute('aria-pressed', String(other === pill));
      }
      syncControls();
    });
  }

  for (const ctrl of [presetSelect, resSelect, fpsSelect, stripCheckbox]) {
    ctrl.addEventListener('change', syncControls);
  }

  cancelBtn.addEventListener('click', () => {
    activeAbort?.abort();
  });

  downloadBtn.addEventListener('click', () => {
    if (!currentOutput) return;
    triggerDownload(currentOutput.name, currentOutput.bytes, currentOutput.mime);
  });

  convertBtn.addEventListener('click', async () => {
    if (!currentFile || activeAbort) return;
    const target = computeCurrentTarget();
    if (!target) return;
    if (target.gifExceeded) {
      setStatus(statusArea, target.warning, 'error');
      return;
    }

    const abort = new AbortController();
    activeAbort = abort;
    const { signal } = abort;
    revokeOutputURL();
    setRunning(true);
    setProgress(0.02, 'Preparing conversion…');
    setStatus(statusArea, `Converting to ${outputExtAndMime(selectedMode).label}…`, 'info');

    try {
      const { bytes: srcBytes, info, parsed, name: srcName } = currentFile;
      const videoTrack = parsed?.tracks?.find((t) => t.kind === 'video') || null;
      const audioTrack = parsed?.tracks?.find((t) => t.kind === 'audio') || null;
      let outBytes;
      let outDetails = '';

      if (selectedMode === 'wav' || selectedMode === 'ogg') {
        setProgress(0.2, 'Decoding audio track…');
        const pcm = await decodeAudioFromTrack(srcBytes, audioTrack, signal);
        checkAbort(signal);
        if (selectedMode === 'wav') {
          setProgress(0.75, 'Encoding 16-bit PCM WAV…');
          const pcm16 = planarToInt16Interleaved(pcm.channelsData);
          outBytes = encodeWAV(pcm16, pcm.sampleRate, pcm.channels);
          outDetails = `${pcm.sampleRate} Hz · ${pcm.channels} ch · 16-bit PCM`;
        } else {
          if (!caps.hasAudio || !caps.opus) {
            throw new Error('This browser does not support WebCodecs Opus audio encoding.');
          }
          setProgress(0.6, 'Encoding OGG/Opus audio…');
          const enc = await encodeAudioOpus(pcm, target.audioBitrate, signal);
          outBytes = muxOggOpus(enc.packets, enc.channels, enc.sampleRate);
          outDetails = `48000 Hz · ${enc.channels} ch · Opus`;
        }
        setProgress(1, 'Done');
      } else if (selectedMode === 'gif') {
        const w = target.width;
        const h = target.height;
        const gifFps = target.fps;
        const minIntervalUs = Math.round(1_000_000 / gifFps);
        const delayCs = Math.max(2, Math.round(100 / gifFps));
        const canvas = makeCanvas(w, h);
        const ctx = canvas.getContext('2d', { willReadFrequently: true });
        const frames = [];
        let nextTsUs = 0;

        setProgress(0.1, 'Decoding frames for GIF…');
        await forEachDecodedFrame(srcBytes, info.container, videoTrack, async (frame) => {
          const ts = frame.timestamp || 0;
          if (frames.length === 0 || ts >= nextTsUs - 1000) {
            // A container that understates its duration must not make the tab
            // hold unbounded frames: stop as soon as the cap is reached.
            if (frames.length >= MAX_GIF_FRAMES) {
              throw new Error(`Animated GIF exceeds the ${MAX_GIF_FRAMES}-frame limit.`);
            }
            ctx.drawImage(frame, 0, 0, w, h);
            const imgData = ctx.getImageData(0, 0, w, h);
            frames.push({ rgba: new Uint8Array(imgData.data), delayCs });
            nextTsUs = ts + minIntervalUs;
          }
        }, (p) => setProgress(0.1 + p * 0.65, 'Decoding frames…'), signal);

        checkAbort(signal);
        if (frames.length === 0) throw new Error('No video frames could be decoded for GIF export.');
        setProgress(0.82, 'Quantizing palette and LZW encoding GIF…');
        await sleep(0);
        outBytes = encodeGIF(w, h, frames);
        outDetails = `${w}×${h} · ${frames.length} frames · ${gifFps} fps`;
        setProgress(1, 'Done');
      } else {
        // MP4 or WebM transcode.
        const isWebM = selectedMode === 'webm';
        const outW = target.width;
        const outH = target.height;
        const outFPS = target.fps;
        const minIntervalUs = Math.round(1_000_000 / outFPS);
        const keyInterval = Math.max(1, Math.round(outFPS * 2));

        const pickedVideo = isWebM
          ? await pickWebMVideoCodec(outW, outH, target.videoBitrate, outFPS)
          : await pickH264Codec(outW, outH, target.videoBitrate, outFPS);

        const canvas = makeCanvas(outW, outH);
        const ctx = canvas.getContext('2d');
        const encodedVideo = [];
        let videoConfig = null;
        let encErr = null;
        let encodedIdx = 0;
        let nextTsUs = 0;

        const vEncoder = new VideoEncoder({
          output: (chunk, meta) => {
            const buf = new Uint8Array(chunk.byteLength);
            chunk.copyTo(buf);
            if (meta?.decoderConfig?.description && !videoConfig) {
              videoConfig = toU8(meta.decoderConfig.description).slice();
            }
            encodedVideo.push({
              data: buf,
              timestampUs: chunk.timestamp,
              durationUs: chunk.duration || minIntervalUs,
              isKeyframe: chunk.type === 'key',
            });
          },
          error: (err) => { encErr = err; },
        });

        try {
          vEncoder.configure(pickedVideo.config);
          setProgress(0.1, 'Transcoding video frames…');

          await forEachDecodedFrame(srcBytes, info.container, videoTrack, async (frame) => {
            checkAbort(signal);
            if (encErr) throw encErr;
            const ts = frame.timestamp || 0;
            if (encodedIdx === 0 || ts >= nextTsUs - 1000) {
              while (vEncoder.encodeQueueSize > 8) {
                checkAbort(signal);
                await sleep(5);
              }
              ctx.drawImage(frame, 0, 0, outW, outH);
              const outTsUs = Math.round(encodedIdx * (1_000_000 / outFPS));
              const outFrame = new VideoFrame(canvas, { timestamp: outTsUs, duration: minIntervalUs });
              try {
                vEncoder.encode(outFrame, { keyFrame: encodedIdx % keyInterval === 0 });
              } finally {
                outFrame.close();
              }
              encodedIdx++;
              nextTsUs = ts + minIntervalUs;
            }
          }, (p) => setProgress(0.1 + p * 0.65, 'Transcoding video…'), signal);

          checkAbort(signal);
          await vEncoder.flush();
          if (encErr) throw encErr;
        } finally {
          if (vEncoder.state !== 'closed') vEncoder.close();
        }

        if (encodedVideo.length === 0) throw new Error('No video frames were encoded.');

        // Audio track (keep or strip).
        let audioRes = null;
        if (target.keepAudio && audioTrack && caps.hasAudio) {
          setProgress(0.8, 'Transcoding audio track…');
          const pcm = await decodeAudioFromTrack(srcBytes, audioTrack, signal);
          checkAbort(signal);
          if (isWebM) {
            if (caps.opus) audioRes = await encodeAudioOpus(pcm, target.audioBitrate, signal);
          } else if (caps.aac) {
            audioRes = await encodeAudioAAC(pcm, target.audioBitrate, signal);
          } else if (caps.opus) {
            audioRes = await encodeAudioOpus(pcm, target.audioBitrate, signal);
          }
        }

        setProgress(0.92, isWebM ? 'Muxing WebM container…' : 'Muxing MP4 container…');
        if (isWebM) {
          outBytes = muxWebM({
            width: outW,
            height: outH,
            videoCodecId: pickedVideo.codecId,
            videoSamples: encodedVideo,
            hasAudio: Boolean(audioRes),
            audioRate: audioRes?.sampleRate || 48000,
            audioChannels: audioRes?.channels || 2,
            audioConfig: audioRes?.config || null,
            audioSamples: audioRes?.packets || [],
          });
          outDetails = `${outW}×${outH} · ${pickedVideo.codecId === 'V_VP9' ? 'VP9' : 'VP8'}${audioRes ? ' + Opus' : ' (muted)'}`;
        } else {
          outBytes = muxMP4({
            width: outW,
            height: outH,
            videoCodec: 'avc1',
            videoConfig,
            videoSamples: encodedVideo,
            hasAudio: Boolean(audioRes),
            audioCodec: audioRes?.codec || 'opus',
            audioRate: audioRes?.sampleRate || 48000,
            audioChannels: audioRes?.channels || 2,
            audioConfig: audioRes?.config || null,
            audioSamples: audioRes?.packets || [],
          });
          outDetails = `${outW}×${outH} · H.264${audioRes ? ` + ${audioRes.codec.toUpperCase()}` : ' (muted)'}`;
        }
        setProgress(1, 'Done');
      }

      const { ext, mime, label } = outputExtAndMime(selectedMode);
      const outName = `${baseName(srcName)}.${ext}`;
      const outUrl = URL.createObjectURL(new Blob([outBytes], { type: mime }));
      currentOutput = { name: outName, bytes: outBytes, mime, url: outUrl };

      // Render output preview.
      outMeta.textContent = `${label} · ${formatBytes(outBytes.length)}`;
      if (selectedMode === 'gif') {
        outImg.src = outUrl;
        outImg.hidden = false;
      } else if (selectedMode === 'wav' || selectedMode === 'ogg') {
        outAudio.src = outUrl;
        outAudio.hidden = false;
      } else {
        outVideo.src = outUrl;
        outVideo.hidden = false;
      }
      outPane.hidden = false;

      // Exact before / after size comparison & percentage.
      const beforeSz = srcBytes.length;
      const afterSz = outBytes.length;
      const deltaPct = beforeSz > 0 ? ((beforeSz - afterSz) / beforeSz) * 100 : 0;
      const pctText = deltaPct >= 0
        ? `-${deltaPct.toFixed(1)}% smaller`
        : `+${Math.abs(deltaPct).toFixed(1)}% larger`;

      resultName.textContent = outName;
      resultMeta.textContent = outDetails;
      resultStats.replaceChildren(
        el('div', {}, el('dt', { text: 'Original' }), el('dd', { text: formatBytes(beforeSz) })),
        el('div', {}, el('dt', { text: 'Output' }), el('dd', { text: formatBytes(afterSz) })),
        el('div', {}, el('dt', { text: 'Change' }), el('dd', { text: pctText })),
        el('div', {}, el('dt', { text: 'Format' }), el('dd', { text: label })),
      );
      resultCard.hidden = false;
      setStatus(statusArea, `Converted to ${outName} (${formatBytes(afterSz)}, ${pctText}).`, 'ok');
    } catch (err) {
      if (err?.name === 'AbortError') {
        setStatus(statusArea, 'Conversion cancelled.', 'info');
      } else {
        setStatus(statusArea, errorText(err), 'error');
      }
    } finally {
      activeAbort = null;
      setRunning(false);
      syncControls();
    }
  });

  syncControls();
}
