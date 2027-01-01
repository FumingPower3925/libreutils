// CSS Box Shadow & Gradient Generator: validates and formats multi-layer
// box-shadow and linear/radial/conic CSS gradients, rendering live previews on
// HTML5 Canvas2D with zero inline styles. Browser twin of pkg/tools/csseffects.

export function validateHex(raw) {
  const s = String(raw ?? '').trim();
  if (!s.startsWith('#')) throw new Error('color must start with #');
  let h = s.slice(1).toLowerCase();
  if (h.length !== 3 && h.length !== 6) throw new Error('hex color must have 3 or 6 digits');
  if (!/^[0-9a-f]+$/.test(h)) throw new Error('hex color contains non-hexadecimal characters');
  if (h.length === 3) h = `${h[0]}${h[0]}${h[1]}${h[1]}${h[2]}${h[2]}`;
  return {
    r: parseInt(h.slice(0, 2), 16),
    g: parseInt(h.slice(2, 4), 16),
    b: parseInt(h.slice(4, 6), 16),
    normalized: `#${h}`,
  };
}

function roundHalfAway(v) {
  return v < 0 ? -Math.round(-v) : Math.round(v);
}

function formatNum(v) {
  const r = roundHalfAway(v * 100) / 100;
  if (r === 0) return '0';
  return String(r);
}

function formatPx(v) {
  const s = formatNum(v);
  return s === '0' ? '0' : `${s}px`;
}

export function formatShadow(layers) {
  if (!Array.isArray(layers) || layers.length === 0) {
    throw new Error('at least one shadow layer is required');
  }
  const parts = [];
  for (let i = 0; i < layers.length; i++) {
    const l = layers[i];
    if (!Number.isFinite(l.offsetX) || !Number.isFinite(l.offsetY) || !Number.isFinite(l.blur) || !Number.isFinite(l.spread)) {
      throw new Error(`shadow layer ${i + 1} has an invalid numeric value`);
    }
    if (l.blur < 0) throw new Error(`shadow layer ${i + 1} blur cannot be negative`);
    if (!Number.isFinite(l.opacity) || l.opacity < 0 || l.opacity > 1) {
      throw new Error(`shadow layer ${i + 1} opacity must be between 0 and 1`);
    }
    let hex;
    try {
      hex = validateHex(l.color);
    } catch (err) {
      throw new Error(`shadow layer ${i + 1} color: ${err.message}`);
    }
    const op = roundHalfAway(l.opacity * 100) / 100;
    const colorStr = op < 1 ? `rgba(${hex.r}, ${hex.g}, ${hex.b}, ${formatNum(op)})` : hex.normalized;
    const prefix = l.inset ? 'inset ' : '';
    parts.push(`${prefix}${formatPx(l.offsetX)} ${formatPx(l.offsetY)} ${formatPx(l.blur)} ${formatPx(l.spread)} ${colorStr}`);
  }
  if (parts.length === 1) {
    return {
      value: parts[0],
      declaration: `box-shadow: ${parts[0]};`,
    };
  }
  return {
    value: parts.join(', '),
    declaration: `box-shadow:\n  ${parts.join(',\n  ')};`,
  };
}

export function formatGradient(g) {
  if (!g || (g.kind !== 'linear' && g.kind !== 'radial' && g.kind !== 'conic')) {
    throw new Error(`unsupported gradient type "${g?.kind ?? ''}"`);
  }
  if (!Number.isFinite(g.angle)) throw new Error('gradient angle is invalid');
  if (!Array.isArray(g.stops) || g.stops.length < 2) {
    throw new Error('gradient requires at least 2 color stops');
  }
  const stopStrs = [];
  let firstColor = '';
  for (let i = 0; i < g.stops.length; i++) {
    const st = g.stops[i];
    if (!Number.isFinite(st.position) || st.position < 0 || st.position > 100) {
      throw new Error(`gradient stop ${i + 1} position must be between 0% and 100%`);
    }
    let hex;
    try {
      hex = validateHex(st.color);
    } catch (err) {
      throw new Error(`gradient stop ${i + 1} color: ${err.message}`);
    }
    if (i === 0) firstColor = hex.normalized;
    stopStrs.push(`${hex.normalized} ${formatNum(st.position)}%`);
  }
  let angle = g.angle % 360;
  if (angle < 0) angle += 360;
  if (angle >= 360 || angle === 0) angle = 0;

  let value = '';
  if (g.kind === 'linear') {
    value = `linear-gradient(${formatNum(angle)}deg, ${stopStrs.join(', ')})`;
  } else if (g.kind === 'radial') {
    value = `radial-gradient(circle, ${stopStrs.join(', ')})`;
  } else {
    value = `conic-gradient(from ${formatNum(angle)}deg, ${stopStrs.join(', ')})`;
  }
  return {
    value,
    declaration: `background-color: ${firstColor};\nbackground-image: ${value};`,
  };
}

export function reverseGradient(g) {
  const n = g.stops.length;
  const stops = new Array(n);
  for (let i = 0; i < n; i++) {
    stops[n - 1 - i] = {
      color: g.stops[i].color,
      position: roundHalfAway((100 - g.stops[i].position) * 100) / 100,
    };
  }
  return { kind: g.kind, angle: g.angle, stops };
}

// --- Canvas2D preview renderers (ZERO inline styles!) -----------------------

const SHADOW_PRESETS = {
  soft: [
    { offsetX: 0, offsetY: 2, blur: 6, spread: 0, color: '#141517', opacity: 0.08, inset: false },
    { offsetX: 0, offsetY: 12, blur: 28, spread: -4, color: '#141517', opacity: 0.14, inset: false },
  ],
  modal: [
    { offsetX: 0, offsetY: 4, blur: 10, spread: -2, color: '#141517', opacity: 0.12, inset: false },
    { offsetX: 0, offsetY: 24, blur: 48, spread: -8, color: '#141517', opacity: 0.24, inset: false },
  ],
  brutal: [
    { offsetX: 8, offsetY: 8, blur: 0, spread: 0, color: '#141517', opacity: 1, inset: false },
  ],
  inset: [
    { offsetX: 0, offsetY: 3, blur: 10, spread: 0, color: '#141517', opacity: 0.22, inset: true },
    { offsetX: 0, offsetY: 1, blur: 2, spread: 0, color: '#141517', opacity: 0.12, inset: true },
  ],
};

const GRADIENT_PRESETS = {
  sunset: {
    kind: 'linear',
    angle: 135,
    stops: [
      { color: '#c84326', position: 0 },
      { color: '#f28c38', position: 52 },
      { color: '#f8d57e', position: 100 },
    ],
  },
  ocean: {
    kind: 'linear',
    angle: 160,
    stops: [
      { color: '#0f2b46', position: 0 },
      { color: '#1d5fa7', position: 55 },
      { color: '#56b4d3', position: 100 },
    ],
  },
  paper: {
    kind: 'radial',
    angle: 0,
    stops: [
      { color: '#fdfdfb', position: 0 },
      { color: '#efeee8', position: 65 },
      { color: '#dcdad2', position: 100 },
    ],
  },
  conic: {
    kind: 'conic',
    angle: 45,
    stops: [
      { color: '#c84326', position: 0 },
      { color: '#efc066', position: 33 },
      { color: '#1d5fa7', position: 66 },
      { color: '#c84326', position: 100 },
    ],
  },
};

function roundedRectPath(ctx, x, y, w, h, r) {
  const rad = Math.max(0, Math.min(r, w / 2, h / 2));
  ctx.beginPath();
  ctx.moveTo(x + rad, y);
  ctx.arcTo(x + w, y, x + w, y + h, rad);
  ctx.arcTo(x + w, y + h, x, y + h, rad);
  ctx.arcTo(x, y + h, x, y, rad);
  ctx.arcTo(x, y, x + w, y, rad);
  ctx.closePath();
}

function drawShadowPreview(canvas, layers, darkBackdrop) {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const { width, height } = canvas;
  ctx.clearRect(0, 0, width, height);

  ctx.fillStyle = darkBackdrop ? '#141619' : '#f2f1eb';
  ctx.fillRect(0, 0, width, height);

  const boxW = 240;
  const boxH = 128;
  const bx = Math.round((width - boxW) / 2);
  const by = Math.round((height - boxH) / 2);
  const radius = 12;

  // Draw outer shadows first (back to front = reverse CSS order).
  for (let i = layers.length - 1; i >= 0; i--) {
    const l = layers[i];
    if (l.inset) continue;
    let hex;
    try { hex = validateHex(l.color); } catch { continue; }
    const sx = bx - l.spread;
    const sy = by - l.spread;
    const sw = Math.max(1, boxW + l.spread * 2);
    const sh = Math.max(1, boxH + l.spread * 2);
    const sr = Math.max(0, radius + l.spread);

    ctx.save();
    // Cast the shadow from an offscreen-shifted silhouette so the fill itself
    // does not bleed through translucent cards.
    const far = 2000;
    ctx.shadowColor = `rgba(${hex.r}, ${hex.g}, ${hex.b}, ${l.opacity})`;
    ctx.shadowBlur = l.blur;
    ctx.shadowOffsetX = l.offsetX + far;
    ctx.shadowOffsetY = l.offsetY;
    ctx.fillStyle = '#000000';
    roundedRectPath(ctx, sx - far, sy, sw, sh, sr);
    ctx.fill();
    ctx.restore();
  }

  // Draw the card surface itself.
  ctx.save();
  ctx.fillStyle = darkBackdrop ? '#1e2126' : '#ffffff';
  ctx.strokeStyle = darkBackdrop ? '#343841' : '#dcdad2';
  ctx.lineWidth = 1;
  roundedRectPath(ctx, bx, by, boxW, boxH, radius);
  ctx.fill();
  ctx.stroke();
  ctx.restore();

  // Draw inset shadows clipped inside the card.
  for (let i = layers.length - 1; i >= 0; i--) {
    const l = layers[i];
    if (!l.inset) continue;
    let hex;
    try { hex = validateHex(l.color); } catch { continue; }
    ctx.save();
    roundedRectPath(ctx, bx, by, boxW, boxH, radius);
    ctx.clip();

    // Outer frame minus inner cutout cast with shadow creates an exact inset shadow.
    const pad = 160;
    const ix = bx + l.spread;
    const iy = by + l.spread;
    const iw = Math.max(0, boxW - l.spread * 2);
    const ih = Math.max(0, boxH - l.spread * 2);
    const ir = Math.max(0, radius - l.spread);

    ctx.shadowColor = `rgba(${hex.r}, ${hex.g}, ${hex.b}, ${l.opacity})`;
    ctx.shadowBlur = l.blur;
    ctx.shadowOffsetX = l.offsetX;
    ctx.shadowOffsetY = l.offsetY;
    ctx.fillStyle = '#000000';
    ctx.beginPath();
    ctx.rect(bx - pad, by - pad, boxW + pad * 2, boxH + pad * 2);
    // Cutout hole using evenodd fill rule.
    ctx.moveTo(ix + ir, iy);
    ctx.arcTo(ix + iw, iy, ix + iw, iy + ih, ir);
    ctx.arcTo(ix + iw, iy + ih, ix, iy + ih, ir);
    ctx.arcTo(ix, iy + ih, ix, iy, ir);
    ctx.arcTo(ix, iy, ix + iw, iy, ir);
    ctx.closePath();
    ctx.fill('evenodd');
    ctx.restore();
  }

  // Subtle card label
  ctx.fillStyle = darkBackdrop ? '#bdbbb4' : '#5c5e64';
  ctx.font = '500 13px ui-monospace, SFMono-Regular, Menlo, monospace';
  ctx.textAlign = 'center';
  ctx.textBaseline = 'middle';
  ctx.fillText(`${layers.length} shadow ${layers.length === 1 ? 'layer' : 'layers'}`, width / 2, height / 2);
}

function drawGradientPreview(canvas, g) {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const { width, height } = canvas;
  ctx.clearRect(0, 0, width, height);

  const sorted = g.stops
    .map((s) => ({ color: validateHex(s.color).normalized, pos: Math.max(0, Math.min(1, s.position / 100)) }))
    .sort((a, b) => a.pos - b.pos);

  let fill;
  if (g.kind === 'linear') {
    // CSS linear-gradient angle: 0deg points up, clockwise.
    const rad = ((g.angle - 90) * Math.PI) / 180;
    const dx = Math.cos(rad);
    const dy = Math.sin(rad);
    const halfLen = (Math.abs(width * dx) + Math.abs(height * dy)) / 2;
    const cx = width / 2;
    const cy = height / 2;
    fill = ctx.createLinearGradient(cx - dx * halfLen, cy - dy * halfLen, cx + dx * halfLen, cy + dy * halfLen);
  } else if (g.kind === 'radial') {
    const cx = width / 2;
    const cy = height / 2;
    const r = Math.hypot(cx, cy);
    fill = ctx.createRadialGradient(cx, cy, 0, cx, cy, r);
  } else {
    const startRad = ((g.angle - 90) * Math.PI) / 180;
    fill = ctx.createConicGradient(startRad, width / 2, height / 2);
  }

  for (const st of sorted) {
    fill.addColorStop(st.pos, st.color);
  }
  ctx.fillStyle = fill;
  ctx.fillRect(0, 0, width, height);
}

export function init(lu) {
  const { $, $$, el, setStatus, errorText, bindTabs } = lu;

  bindTabs($('.tab-group'));

  // --- Box Shadow state & UI ---
  const shadowCanvas = $('#fx-shadow-canvas');
  const shadowAddBtn = $('#fx-shadow-add');
  const shadowSurfaceBtn = $('#fx-shadow-surface');
  const shadowStatus = $('#fx-shadow-status');
  const shadowLayersBox = $('#fx-shadow-layers');
  const shadowCSS = $('#fx-shadow-css');

  let darkBackdrop = false;
  let layers = SHADOW_PRESETS.soft.map((l) => ({ ...l }));

  function updateShadowOutput() {
    try {
      const out = formatShadow(layers);
      shadowCSS.value = out.declaration;
      drawShadowPreview(shadowCanvas, layers, darkBackdrop);
      setStatus(shadowStatus, '', 'info');
    } catch (err) {
      shadowCSS.value = '';
      setStatus(shadowStatus, errorText(err), 'error');
    }
  }

  function numInput(label, value, min, max, step, onChange) {
    const input = el('input', {
      type: 'number',
      class: 'mono fx-num-input',
      value: String(value),
      min: String(min),
      max: String(max),
      step: String(step),
      'aria-label': label,
    });
    input.addEventListener('input', () => onChange(Number(input.value)));
    return el('label', { class: 'fx-mini-field' },
      el('span', { class: 'fx-mini-label', text: label }),
      input,
    );
  }

  function renderShadowLayers() {
    shadowLayersBox.replaceChildren(...layers.map((layer, idx) => {
      const colorPicker = el('input', {
        type: 'color',
        class: 'fx-picker',
        value: /^#[0-9a-f]{6}$/i.test(layer.color) ? layer.color : '#141517',
        'aria-label': `Layer ${idx + 1} color picker`,
      });
      const colorText = el('input', {
        type: 'text',
        class: 'mono fx-hex-input',
        value: layer.color,
        'aria-label': `Layer ${idx + 1} hex color`,
      });
      colorPicker.addEventListener('input', () => {
        layer.color = colorPicker.value;
        colorText.value = colorPicker.value;
        updateShadowOutput();
      });
      colorText.addEventListener('input', () => {
        layer.color = colorText.value;
        if (/^#[0-9a-f]{6}$/i.test(colorText.value.trim())) colorPicker.value = colorText.value.trim();
        updateShadowOutput();
      });

      const insetCheck = el('input', { type: 'checkbox', checked: layer.inset });
      insetCheck.addEventListener('change', () => {
        layer.inset = insetCheck.checked;
        updateShadowOutput();
      });

      const removeBtn = el('button', {
        type: 'button',
        class: 'btn btn-quiet fx-remove-btn',
        text: 'Remove',
        disabled: layers.length <= 1,
        on: {
          click: () => {
            if (layers.length <= 1) return;
            layers.splice(idx, 1);
            renderShadowLayers();
            updateShadowOutput();
          },
        },
      });

      return el('div', { class: 'fx-item-card' },
        el('div', { class: 'fx-item-head' },
          el('strong', { class: 'mono', text: `Layer ${idx + 1}` }),
          el('label', { class: 'checkbox-row fx-inset-toggle' }, insetCheck, el('span', { text: 'Inset' })),
          removeBtn,
        ),
        el('div', { class: 'fx-layer-grid' },
          numInput('X (px)', layer.offsetX, -200, 200, 1, (v) => { layer.offsetX = v; updateShadowOutput(); }),
          numInput('Y (px)', layer.offsetY, -200, 200, 1, (v) => { layer.offsetY = v; updateShadowOutput(); }),
          numInput('Blur (px)', layer.blur, 0, 300, 1, (v) => { layer.blur = v; updateShadowOutput(); }),
          numInput('Spread (px)', layer.spread, -100, 100, 1, (v) => { layer.spread = v; updateShadowOutput(); }),
          numInput('Opacity', layer.opacity, 0, 1, 0.05, (v) => { layer.opacity = v; updateShadowOutput(); }),
          el('div', { class: 'fx-mini-field' },
            el('span', { class: 'fx-mini-label', text: 'Color' }),
            el('div', { class: 'fx-color-pair' }, colorPicker, colorText),
          ),
        ),
      );
    }));
  }

  shadowAddBtn.addEventListener('click', () => {
    layers.push({ offsetX: 0, offsetY: 8, blur: 20, spread: 0, color: '#141517', opacity: 0.14, inset: false });
    renderShadowLayers();
    updateShadowOutput();
  });

  shadowSurfaceBtn.addEventListener('click', () => {
    darkBackdrop = !darkBackdrop;
    shadowSurfaceBtn.textContent = darkBackdrop ? 'Toggle light backdrop' : 'Toggle dark backdrop';
    updateShadowOutput();
  });

  for (const btn of $$('[data-fx-shadow-preset]')) {
    btn.addEventListener('click', () => {
      const preset = SHADOW_PRESETS[btn.dataset.fxShadowPreset];
      if (!preset) return;
      layers = preset.map((l) => ({ ...l }));
      renderShadowLayers();
      updateShadowOutput();
    });
  }

  // --- CSS Gradient state & UI ---
  const gradCanvas = $('#fx-grad-canvas');
  const gradKind = $('#fx-grad-kind');
  const gradAngleWrap = $('#fx-grad-angle-wrap');
  const gradAngle = $('#fx-grad-angle');
  const gradAngleVal = $('#fx-grad-angle-val');
  const gradAddBtn = $('#fx-grad-add');
  const gradReverseBtn = $('#fx-grad-reverse');
  const gradStatus = $('#fx-grad-status');
  const gradStopsBox = $('#fx-grad-stops');
  const gradCSS = $('#fx-grad-css');

  let gradient = {
    kind: GRADIENT_PRESETS.sunset.kind,
    angle: GRADIENT_PRESETS.sunset.angle,
    stops: GRADIENT_PRESETS.sunset.stops.map((s) => ({ ...s })),
  };

  function updateGradientOutput() {
    gradAngleWrap.hidden = gradient.kind === 'radial';
    gradAngleVal.textContent = `${gradient.angle}deg`;
    try {
      const out = formatGradient(gradient);
      gradCSS.value = out.declaration;
      drawGradientPreview(gradCanvas, gradient);
      setStatus(gradStatus, '', 'info');
    } catch (err) {
      gradCSS.value = '';
      setStatus(gradStatus, errorText(err), 'error');
    }
  }

  function renderGradientStops() {
    gradKind.value = gradient.kind;
    gradAngle.value = String(gradient.angle);
    gradStopsBox.replaceChildren(...gradient.stops.map((stop, idx) => {
      const picker = el('input', {
        type: 'color',
        class: 'fx-picker',
        value: /^#[0-9a-f]{6}$/i.test(stop.color) ? stop.color : '#c84326',
        'aria-label': `Stop ${idx + 1} color picker`,
      });
      const hexInput = el('input', {
        type: 'text',
        class: 'mono fx-hex-input',
        value: stop.color,
        'aria-label': `Stop ${idx + 1} hex color`,
      });
      const posInput = el('input', {
        type: 'number',
        class: 'mono fx-num-input',
        value: String(stop.position),
        min: '0',
        max: '100',
        step: '1',
        'aria-label': `Stop ${idx + 1} position percent`,
      });
      picker.addEventListener('input', () => {
        stop.color = picker.value;
        hexInput.value = picker.value;
        updateGradientOutput();
      });
      hexInput.addEventListener('input', () => {
        stop.color = hexInput.value;
        if (/^#[0-9a-f]{6}$/i.test(hexInput.value.trim())) picker.value = hexInput.value.trim();
        updateGradientOutput();
      });
      posInput.addEventListener('input', () => {
        stop.position = Number(posInput.value);
        updateGradientOutput();
      });
      const removeBtn = el('button', {
        type: 'button',
        class: 'btn btn-quiet fx-remove-btn',
        text: 'Remove',
        disabled: gradient.stops.length <= 2,
        on: {
          click: () => {
            if (gradient.stops.length <= 2) return;
            gradient.stops.splice(idx, 1);
            renderGradientStops();
            updateGradientOutput();
          },
        },
      });
      return el('div', { class: 'fx-stop-row' },
        el('span', { class: 'mono fx-stop-idx', text: `#${idx + 1}` }),
        picker,
        hexInput,
        el('label', { class: 'fx-stop-pos' }, posInput, el('span', { class: 'mono', text: '%' })),
        removeBtn,
      );
    }));
  }

  gradKind.addEventListener('change', () => {
    gradient.kind = gradKind.value;
    updateGradientOutput();
  });
  gradAngle.addEventListener('input', () => {
    gradient.angle = Number(gradAngle.value);
    updateGradientOutput();
  });
  gradAddBtn.addEventListener('click', () => {
    gradient.stops.push({ color: '#1d5fa7', position: 50 });
    renderGradientStops();
    updateGradientOutput();
  });
  gradReverseBtn.addEventListener('click', () => {
    gradient = reverseGradient(gradient);
    renderGradientStops();
    updateGradientOutput();
  });
  for (const btn of $$('[data-fx-grad-preset]')) {
    btn.addEventListener('click', () => {
      const preset = GRADIENT_PRESETS[btn.dataset.fxGradPreset];
      if (!preset) return;
      gradient = {
        kind: preset.kind,
        angle: preset.angle,
        stops: preset.stops.map((s) => ({ ...s })),
      };
      renderGradientStops();
      updateGradientOutput();
    });
  }

  renderShadowLayers();
  updateShadowOutput();
  renderGradientStops();
  updateGradientOutput();
}

export const mcp = {
  shadow: ({ layers } = {}) => formatShadow(layers),
  gradient: ({ kind, angle = 0, stops = [], reverse = false } = {}) => {
    const g = reverse ? reverseGradient({ kind, angle, stops }) : { kind, angle, stops };
    return formatGradient(g);
  },
};
