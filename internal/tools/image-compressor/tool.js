// Image Compressor. Decoding, resizing and encoding are done by the browser's
// own image codecs through a canvas. The limits and the resizing arithmetic
// follow pkg/tools/imagecompress.

export const MAX_FILE_BYTES = 64 * 1024 * 1024;
export const MAX_PIXELS = 64_000_000;
export const DEFAULT_QUALITY = 82;

export const FORMATS = {
  jpeg: { mime: 'image/jpeg', extension: 'jpg', lossy: true },
  webp: { mime: 'image/webp', extension: 'webp', lossy: true },
  png: { mime: 'image/png', extension: 'png', lossy: false },
};

// fitDimensions scales width×height down, keeping the proportions, to fit
// within maxWidth×maxHeight. A bound of zero is ignored and nothing is ever
// enlarged.
export function fitDimensions(width, height, maxWidth, maxHeight) {
  let scale = 1;
  if (maxWidth > 0 && width > maxWidth) scale = Math.min(scale, maxWidth / width);
  if (maxHeight > 0 && height > maxHeight) scale = Math.min(scale, maxHeight / height);
  if (scale >= 1) return [width, height];
  let w = Math.min(Math.max(1, Math.floor(width * scale + 0.5)), width);
  let h = Math.min(Math.max(1, Math.floor(height * scale + 0.5)), height);
  if (maxWidth > 0) w = Math.min(w, maxWidth);
  if (maxHeight > 0) h = Math.min(h, maxHeight);
  return [w, h];
}

// extensionFor names a file after what the browser actually produced. A
// browser that cannot write the requested format answers with PNG instead.
export function extensionFor(mime) {
  return Object.values(FORMATS).find((format) => format.mime === mime)?.extension ?? 'png';
}

export function outputName(name, mime) {
  const dot = name.lastIndexOf('.');
  return `${dot > 0 ? name.slice(0, dot) : name}-compressed.${extensionFor(mime)}`;
}

// changeText says how the new size compares with the old one.
export function changeText(originalSize, newSize) {
  if (newSize === originalSize || !originalSize) return 'the same size';
  const percent = Math.round((Math.abs(originalSize - newSize) / originalSize) * 100);
  return `${percent < 1 ? 'less than 1' : percent}% ${newSize < originalSize ? 'smaller' : 'larger'}`;
}

function readBound(input) {
  const value = Number.parseInt(input.value, 10);
  return Number.isFinite(value) && value > 0 ? value : 0;
}

// probe loads the file into an image element, which is the cheapest way to
// learn its size and whether the browser can read it at all.
function probe(url) {
  return new Promise((resolve, reject) => {
    const image = new Image();
    image.onload = () => resolve(image);
    image.onerror = () => reject(new Error('This file is not an image your browser can read.'));
    image.src = url;
  });
}

async function compress(file, { format, quality, maxWidth, maxHeight }) {
  if (file.size > MAX_FILE_BYTES) throw new Error(`The image is larger than ${MAX_FILE_BYTES / 1024 / 1024} MiB.`);
  const url = URL.createObjectURL(file);
  const canvas = document.createElement('canvas');
  let bitmap = null;
  try {
    const image = await probe(url);
    const [width, height] = [image.naturalWidth, image.naturalHeight];
    if (!width || !height) throw new Error('This image has no size.');
    // Divide instead of multiplying, as the Go engine does.
    if (width > MAX_PIXELS / height) {
      throw new Error(`The image is ${width}×${height} pixels; the limit is ${MAX_PIXELS / 1_000_000} megapixels.`);
    }

    // A bitmap is decoded off the main thread. Where that is not possible
    // the image element is drawn directly.
    if (globalThis.createImageBitmap) {
      bitmap = await createImageBitmap(file, { imageOrientation: 'from-image' }).catch(() => null);
    }
    const source = bitmap ?? image;
    const [sourceWidth, sourceHeight] = bitmap ? [bitmap.width, bitmap.height] : [width, height];
    [canvas.width, canvas.height] = fitDimensions(sourceWidth, sourceHeight, maxWidth, maxHeight);

    const context = canvas.getContext('2d');
    if (!context) throw new Error('Your browser could not prepare a canvas of this size.');
    if (format.mime === FORMATS.jpeg.mime) {
      // JPEG has no transparency: without this, transparent areas turn black.
      context.fillStyle = '#fff';
      context.fillRect(0, 0, canvas.width, canvas.height);
    }
    context.imageSmoothingQuality = 'high';
    context.drawImage(source, 0, 0, canvas.width, canvas.height);

    const blob = await new Promise((resolve) => {
      canvas.toBlob(resolve, format.mime, format.lossy ? quality / 100 : undefined);
    });
    if (!blob) throw new Error('Your browser could not encode this image. Try a smaller size.');
    return { blob, width: canvas.width, height: canvas.height, originalWidth: sourceWidth, originalHeight: sourceHeight };
  } finally {
    bitmap?.close();
    URL.revokeObjectURL(url);
    // Release the pixel buffer without waiting for garbage collection.
    canvas.width = 0;
    canvas.height = 0;
  }
}

export function init(lu) {
  const { $, el } = lu;
  const zone = $('#ic-drop');
  const formatSelect = $('#ic-format');
  const quality = $('#ic-quality');
  const qualityValue = $('#ic-quality-value');
  const status = $('#ic-status');
  const resultBox = $('#ic-result');
  const preview = $('#ic-preview');
  const stats = $('#ic-stats');
  const options = [formatSelect, quality, $('#ic-max-width'), $('#ic-max-height')];

  let file = null;
  let result = null; // { blob, name }
  let working = false;
  let again = false;

  const syncQuality = () => {
    qualityValue.textContent = quality.value;
    // Quality means nothing for a lossless format.
    quality.disabled = !FORMATS[formatSelect.value].lossy;
  };

  const run = async () => {
    if (!file) return;
    if (working) {
      again = true; // an option changed meanwhile: go once more afterwards
      return;
    }
    working = true;
    lu.setStatus(status, `Compressing ${file.name}…`);
    try {
      const source = file;
      const done = await lu.busy([zone], () => compress(source, {
        format: FORMATS[formatSelect.value],
        quality: Number(quality.value),
        maxWidth: readBound($('#ic-max-width')),
        maxHeight: readBound($('#ic-max-height')),
      }));
      if (preview.src) URL.revokeObjectURL(preview.src);
      preview.src = URL.createObjectURL(done.blob);
      result = { blob: done.blob, name: outputName(source.name, done.blob.type) };
      resultBox.hidden = false;

      const larger = done.blob.size > source.size;
      const resized = done.width !== done.originalWidth || done.height !== done.originalHeight;
      const stat = (term, value, trend) => el('div', { class: 'stat', data: trend ? { trend } : {} },
        el('dt', { text: term }), el('dd', { text: value }));
      stats.replaceChildren(
        stat('Original', lu.formatBytes(source.size)),
        stat('Result', lu.formatBytes(done.blob.size)),
        stat('Change', changeText(source.size, done.blob.size), larger ? 'up' : 'down'),
        stat('Pixels', `${done.width}×${done.height}`),
      );
      const fallback = done.blob.type !== FORMATS[formatSelect.value].mime;
      lu.setStatus(status, [
        `${lu.formatBytes(source.size)} → ${lu.formatBytes(done.blob.size)} (${changeText(source.size, done.blob.size)}),`,
        resized ? `${done.originalWidth}×${done.originalHeight} → ${done.width}×${done.height} pixels.` : `${done.width}×${done.height} pixels.`,
        fallback ? 'Your browser cannot write that format, so the image was saved as PNG.' : '',
        larger ? 'The result is larger than the original: try a lower quality, a smaller size or another format.' : '',
      ].filter(Boolean).join(' '), larger || fallback ? 'warn' : 'ok');
    } catch (err) {
      result = null;
      resultBox.hidden = true;
      lu.setStatus(status, lu.errorText(err), 'error');
    } finally {
      working = false;
      if (again) {
        again = false;
        run();
      }
    }
  };

  syncQuality();
  quality.addEventListener('input', syncQuality);
  formatSelect.addEventListener('change', syncQuality);
  for (const option of options) option.addEventListener('change', run);

  lu.bindDropzone(zone, $('#ic-file'), ([chosen]) => {
    file = chosen;
    run();
  });
  $('#ic-download').addEventListener('click', () => {
    if (result) lu.triggerDownload(result.name, result.blob);
  });
}
