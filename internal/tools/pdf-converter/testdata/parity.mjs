import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const req = JSON.parse(readFileSync(0, 'utf8'));

const fromB64 = (s) => new Uint8Array(Buffer.from(s, 'base64'));
const toB64 = (u8) => Buffer.from(u8).toString('base64');
const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const jpegBytes = fromB64(req.jpegB64);
const pngBytes = fromB64(req.pngB64);
const bloatedPDF = fromB64(req.bloatedPDFB64);
const samplePDF = fromB64(req.samplePDFB64);

const jpegPDF = tool.buildImagesPDF([{ format: 'jpeg', data: jpegBytes }], req.layoutOpts);
const pngPDF = tool.buildImagesPDF([{ format: 'png', data: pngBytes }], req.layoutOpts);
const inspected = tool.inspectPDFPages(jpegPDF, 'all');
const inspectedSample = tool.inspectPDFPages(samplePDF, '1-2');
const compressed = tool.compressPDF(bloatedPDF, { preset: 'balanced', stripMetadata: true });

const hostileErrors = {};
for (const [name, b64] of Object.entries(req.hostilePDFs)) {
  const res = attempt(() => tool.parsePDF(fromB64(b64)));
  hostileErrors[name] = res.error || '';
}

process.stdout.write(JSON.stringify({
  layouts: req.layouts.map((l) => attempt(() => tool.computeImageLayout(l.w, l.h, l.opts))),
  jpegInfo: tool.parseJPEGInfo(jpegBytes),
  jpegPDFB64: toB64(jpegPDF),
  pngPDFB64: toB64(pngPDF),
  inspected,
  inspectedSample,
  compressedB64: toB64(compressed.bytes),
  compressedMeta: {
    strippedMetadata: compressed.strippedMetadata,
    removedObjects: compressed.removedObjects,
    pageCount: compressed.pageCount,
  },
  hostileErrors,
  badRangeErr: attempt(() => tool.inspectPDFPages(samplePDF, '99')).error || '',
  notPDFErr: attempt(() => tool.parsePDF(new TextEncoder().encode('hello'))).error || '',
}));
