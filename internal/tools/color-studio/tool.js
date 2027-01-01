// Color Studio: bidirectional HEX/RGB/HSL/HSV/CMYK/OKLCH conversion,
// WCAG 2.1 contrast checking with accessible suggestions, and Canvas2D
// median-cut image palette extraction. Browser twin of pkg/tools/colortool.

function clampByte(v) {
  if (v <= 0) return 0;
  if (v >= 255) return 255;
  return v | 0;
}

function clamp01(v) {
  if (v < 0) return 0;
  if (v > 1) return 1;
  return v;
}

function normHue(h) {
  let r = h % 360;
  if (r < 0) r += 360;
  if (r >= 360 || r === 0) return 0;
  return r;
}

function isHexDigit(code) {
  return (code >= 48 && code <= 57) || (code >= 97 && code <= 102) || (code >= 65 && code <= 70);
}

function hexNib(code) {
  if (code >= 48 && code <= 57) return code - 48;
  if (code >= 97 && code <= 102) return code - 87;
  return code - 55;
}

function parseHex(s) {
  const h = s.slice(1);
  for (let i = 0; i < h.length; i++) {
    if (!isHexDigit(h.charCodeAt(i))) throw new Error('hex color contains non-hexadecimal characters');
  }
  if (h.length === 3) {
    return { r: hexNib(h.charCodeAt(0)) * 17, g: hexNib(h.charCodeAt(1)) * 17, b: hexNib(h.charCodeAt(2)) * 17, a: 255 };
  }
  if (h.length === 4) {
    return { r: hexNib(h.charCodeAt(0)) * 17, g: hexNib(h.charCodeAt(1)) * 17, b: hexNib(h.charCodeAt(2)) * 17, a: hexNib(h.charCodeAt(3)) * 17 };
  }
  if (h.length === 6) {
    return {
      r: (hexNib(h.charCodeAt(0)) << 4) | hexNib(h.charCodeAt(1)),
      g: (hexNib(h.charCodeAt(2)) << 4) | hexNib(h.charCodeAt(3)),
      b: (hexNib(h.charCodeAt(4)) << 4) | hexNib(h.charCodeAt(5)),
      a: 255,
    };
  }
  if (h.length === 8) {
    return {
      r: (hexNib(h.charCodeAt(0)) << 4) | hexNib(h.charCodeAt(1)),
      g: (hexNib(h.charCodeAt(2)) << 4) | hexNib(h.charCodeAt(3)),
      b: (hexNib(h.charCodeAt(4)) << 4) | hexNib(h.charCodeAt(5)),
      a: (hexNib(h.charCodeAt(6)) << 4) | hexNib(h.charCodeAt(7)),
    };
  }
  throw new Error('hex color must have 3, 4, 6, or 8 digits');
}

function splitFuncArgs(body) {
  if (!body.trim()) throw new Error('color arguments are empty');
  if (body.includes(',')) {
    if (body.includes('/')) throw new Error("cannot mix commas and '/' in color syntax");
    const parts = body.split(',');
    const main = [];
    for (let i = 0; i < parts.length; i++) {
      const t = parts[i].trim();
      if (!t) throw new Error(`empty argument at position ${i + 1}`);
      main.push(t);
    }
    return { main, alpha: '' };
  }
  const slashIdx = body.indexOf('/');
  if (slashIdx >= 0) {
    const left = body.slice(0, slashIdx);
    const right = body.slice(slashIdx + 1);
    if (right.includes('/')) throw new Error("multiple '/' separators in color syntax");
    const main = left.trim() ? left.trim().split(/\s+/) : [];
    const alpha = right.trim();
    if (!alpha || alpha.split(/\s+/).length !== 1) throw new Error("invalid alpha value after '/'");
    return { main, alpha };
  }
  return { main: body.trim().split(/\s+/), alpha: '' };
}

function parseFloatStrict(tok) {
  if (!/^[+-]?(?:\d+\.?\d*|\.\d+)(?:e[+-]?\d+)?$/i.test(tok)) {
    throw new Error(`invalid number "${tok}"`);
  }
  const v = Number(tok);
  if (!Number.isFinite(v)) throw new Error(`invalid number "${tok}"`);
  return v;
}

function parseAlpha(tok) {
  if (tok.endsWith('%')) {
    const v = parseFloatStrict(tok.slice(0, -1));
    if (v < 0 || v > 100) throw new Error('alpha percentage must be between 0% and 100%');
    return clampByte(Math.round((v / 100) * 255));
  }
  const v = parseFloatStrict(tok);
  if (v < 0 || v > 1) throw new Error('alpha must be between 0 and 1');
  return clampByte(Math.round(v * 255));
}

function parsePercentOrRange(tok, maxVal) {
  if (tok.endsWith('%')) {
    const v = parseFloatStrict(tok.slice(0, -1));
    return (v / 100) * maxVal;
  }
  return parseFloatStrict(tok);
}

function parseAngle(tok) {
  if (tok.endsWith('deg')) return parseFloatStrict(tok.slice(0, -3));
  if (tok.endsWith('turn')) return parseFloatStrict(tok.slice(0, -4)) * 360;
  if (tok.endsWith('rad')) return (parseFloatStrict(tok.slice(0, -3)) * 180) / Math.PI;
  if (tok.endsWith('grad')) return parseFloatStrict(tok.slice(0, -4)) * 0.9;
  return parseFloatStrict(tok);
}

function parseRGB(body) {
  let { main, alpha } = splitFuncArgs(body);
  if (!alpha && main.length === 4) {
    alpha = main[3];
    main = main.slice(0, 3);
  }
  if (main.length !== 3) throw new Error('rgb() requires 3 color channels (and optional alpha)');
  const ch = [0, 0, 0];
  for (let i = 0; i < 3; i++) {
    let v;
    try {
      v = parsePercentOrRange(main[i], 255);
    } catch {
      throw new Error('RGB channels must be between 0 and 255');
    }
    if (v < 0 || v > 255) throw new Error('RGB channels must be between 0 and 255');
    ch[i] = clampByte(Math.round(v));
  }
  const a = alpha ? parseAlpha(alpha) : 255;
  return { r: ch[0], g: ch[1], b: ch[2], a };
}

function parseHSL(body) {
  let { main, alpha } = splitFuncArgs(body);
  if (!alpha && main.length === 4) {
    alpha = main[3];
    main = main.slice(0, 3);
  }
  if (main.length !== 3) throw new Error('hsl() requires hue, saturation, and lightness');
  let h, s, l;
  try { h = parseAngle(main[0]); } catch { throw new Error('invalid HSL hue'); }
  try { s = parsePercentOrRange(main[1], 100); } catch { throw new Error('HSL saturation must be between 0% and 100%'); }
  if (s < 0 || s > 100) throw new Error('HSL saturation must be between 0% and 100%');
  try { l = parsePercentOrRange(main[2], 100); } catch { throw new Error('HSL lightness must be between 0% and 100%'); }
  if (l < 0 || l > 100) throw new Error('HSL lightness must be between 0% and 100%');
  const a = alpha ? parseAlpha(alpha) : 255;
  const c = fromHSL({ h: normHue(h), s, l });
  return { ...c, a };
}

function parseHSV(body) {
  let { main, alpha } = splitFuncArgs(body);
  if (!alpha && main.length === 4) {
    alpha = main[3];
    main = main.slice(0, 3);
  }
  if (main.length !== 3) throw new Error('hsv() requires hue, saturation, and value');
  let h, s, v;
  try { h = parseAngle(main[0]); } catch { throw new Error('invalid HSV hue'); }
  try { s = parsePercentOrRange(main[1], 100); } catch { throw new Error('HSV saturation must be between 0% and 100%'); }
  if (s < 0 || s > 100) throw new Error('HSV saturation must be between 0% and 100%');
  try { v = parsePercentOrRange(main[2], 100); } catch { throw new Error('HSV value must be between 0% and 100%'); }
  if (v < 0 || v > 100) throw new Error('HSV value must be between 0% and 100%');
  const a = alpha ? parseAlpha(alpha) : 255;
  const c = fromHSV({ h: normHue(h), s, v });
  return { ...c, a };
}

function parseCMYK(body) {
  const { main, alpha } = splitFuncArgs(body);
  if (main.length !== 4) throw new Error('cmyk() requires cyan, magenta, yellow, and key values');
  const vals = [0, 0, 0, 0];
  for (let i = 0; i < 4; i++) {
    let v;
    try { v = parsePercentOrRange(main[i], 100); } catch { throw new Error('CMYK values must be between 0% and 100%'); }
    if (v < 0 || v > 100) throw new Error('CMYK values must be between 0% and 100%');
    vals[i] = v;
  }
  const a = alpha ? parseAlpha(alpha) : 255;
  const c = fromCMYK({ c: vals[0], m: vals[1], y: vals[2], k: vals[3] });
  return { ...c, a };
}

function parseOKLCH(body) {
  let { main, alpha } = splitFuncArgs(body);
  if (!alpha && main.length === 4) {
    alpha = main[3];
    main = main.slice(0, 3);
  }
  if (main.length !== 3) throw new Error('oklch() requires lightness, chroma, and hue');
  let l, ch, h;
  try { l = parsePercentOrRange(main[0], 1); } catch { throw new Error('OKLCH lightness must be between 0 and 1'); }
  if (l < 0 || l > 1) throw new Error('OKLCH lightness must be between 0 and 1');
  try { ch = parsePercentOrRange(main[1], 0.4); } catch { throw new Error('OKLCH chroma must be between 0 and 0.5'); }
  if (ch < 0 || ch > 0.5) throw new Error('OKLCH chroma must be between 0 and 0.5');
  try { h = parseAngle(main[2]); } catch { throw new Error('invalid OKLCH hue'); }
  const a = alpha ? parseAlpha(alpha) : 255;
  const c = fromOKLCH({ l, c: ch, h: normHue(h) });
  return { ...c, a };
}

export function parseColor(input) {
  const s = String(input ?? '').trim();
  if (!s) throw new Error('color value is empty');
  if (s.startsWith('#')) return parseHex(s);
  const lower = s.toLowerCase();
  const open = lower.indexOf('(');
  if (open > 0 && lower.endsWith(')')) {
    const fn = lower.slice(0, open).trim();
    const body = lower.slice(open + 1, -1).trim();
    if (fn === 'rgb' || fn === 'rgba') return parseRGB(body);
    if (fn === 'hsl' || fn === 'hsla') return parseHSL(body);
    if (fn === 'hsv' || fn === 'hsb') return parseHSV(body);
    if (fn === 'cmyk') return parseCMYK(body);
    if (fn === 'oklch') return parseOKLCH(body);
    throw new Error(`unsupported color function "${fn}"`);
  }
  throw new Error('invalid color format; use #hex, rgb(), hsl(), hsv(), cmyk(), or oklch()');
}

export function toHSL(c) {
  const r = c.r / 255;
  const g = c.g / 255;
  const b = c.b / 255;
  const mx = Math.max(r, g, b);
  const mn = Math.min(r, g, b);
  const d = mx - mn;
  const l = (mx + mn) / 2;
  let h = 0;
  let s = 0;
  if (d > 0) {
    s = l > 0.5 ? d / (2 - mx - mn) : d / (mx + mn);
    if (mx === r) {
      h = (g - b) / d + (g < b ? 6 : 0);
    } else if (mx === g) {
      h = (b - r) / d + 2;
    } else {
      h = (r - g) / d + 4;
    }
    h *= 60;
  }
  return { h: normHue(h), s: s * 100, l: l * 100 };
}

export function fromHSL(hsl) {
  const h = normHue(hsl.h) / 360;
  const s = clamp01(hsl.s / 100);
  const l = clamp01(hsl.l / 100);
  if (s === 0) {
    const v = clampByte(Math.round(l * 255));
    return { r: v, g: v, b: v, a: 255 };
  }
  const q = l < 0.5 ? l * (1 + s) : l + s - l * s;
  const p = 2 * l - q;
  const hue2rgb = (t) => {
    if (t < 0) t += 1;
    if (t > 1) t -= 1;
    if (t < 1 / 6) return p + (q - p) * 6 * t;
    if (t < 0.5) return q;
    if (t < 2 / 3) return p + (q - p) * (2 / 3 - t) * 6;
    return p;
  };
  return {
    r: clampByte(Math.round(hue2rgb(h + 1 / 3) * 255)),
    g: clampByte(Math.round(hue2rgb(h) * 255)),
    b: clampByte(Math.round(hue2rgb(h - 1 / 3) * 255)),
    a: 255,
  };
}

export function toHSV(c) {
  const r = c.r / 255;
  const g = c.g / 255;
  const b = c.b / 255;
  const mx = Math.max(r, g, b);
  const mn = Math.min(r, g, b);
  const d = mx - mn;
  const s = mx > 0 ? d / mx : 0;
  let h = 0;
  if (d > 0) {
    if (mx === r) h = (g - b) / d + (g < b ? 6 : 0);
    else if (mx === g) h = (b - r) / d + 2;
    else h = (r - g) / d + 4;
    h *= 60;
  }
  return { h: normHue(h), s: s * 100, v: mx * 100 };
}

export function fromHSV(hsv) {
  const h = normHue(hsv.h);
  const s = clamp01(hsv.s / 100);
  const v = clamp01(hsv.v / 100);
  const ch = v * s;
  const x = ch * (1 - Math.abs(((h / 60) % 2) - 1));
  const m = v - ch;
  let r = 0, g = 0, b = 0;
  if (h < 60) { r = ch; g = x; }
  else if (h < 120) { r = x; g = ch; }
  else if (h < 180) { g = ch; b = x; }
  else if (h < 240) { g = x; b = ch; }
  else if (h < 300) { r = x; b = ch; }
  else { r = ch; b = x; }
  return {
    r: clampByte(Math.round((r + m) * 255)),
    g: clampByte(Math.round((g + m) * 255)),
    b: clampByte(Math.round((b + m) * 255)),
    a: 255,
  };
}

export function toCMYK(c) {
  const r = c.r / 255;
  const g = c.g / 255;
  const b = c.b / 255;
  const k = 1 - Math.max(r, g, b);
  if (k >= 1) return { c: 0, m: 0, y: 0, k: 100 };
  const inv = 1 - k;
  return {
    c: ((1 - r - k) / inv) * 100,
    m: ((1 - g - k) / inv) * 100,
    y: ((1 - b - k) / inv) * 100,
    k: k * 100,
  };
}

export function fromCMYK(cmyk) {
  const c = clamp01(cmyk.c / 100);
  const m = clamp01(cmyk.m / 100);
  const y = clamp01(cmyk.y / 100);
  const k = clamp01(cmyk.k / 100);
  return {
    r: clampByte(Math.round(255 * (1 - c) * (1 - k))),
    g: clampByte(Math.round(255 * (1 - m) * (1 - k))),
    b: clampByte(Math.round(255 * (1 - y) * (1 - k))),
    a: 255,
  };
}

function srgbToLinear(u) {
  const c = u / 255;
  return c <= 0.04045 ? c / 12.92 : Math.pow((c + 0.055) / 1.055, 2.4);
}

function linearToSRGB(c) {
  const v = clamp01(c);
  const s = v <= 0.0031308 ? 12.92 * v : 1.055 * Math.pow(v, 1 / 2.4) - 0.055;
  return clampByte(Math.round(s * 255));
}

export function toOKLCH(c) {
  const lr = srgbToLinear(c.r);
  const lg = srgbToLinear(c.g);
  const lb = srgbToLinear(c.b);

  const l = 0.4122214708 * lr + 0.5363325363 * lg + 0.0514459929 * lb;
  const m = 0.2119034982 * lr + 0.6806995451 * lg + 0.1073969566 * lb;
  const s = 0.0883024619 * lr + 0.2817188376 * lg + 0.6299787005 * lb;

  const l_ = Math.cbrt(l);
  const m_ = Math.cbrt(m);
  const s_ = Math.cbrt(s);

  const L = 0.2104542553 * l_ + 0.7936177850 * m_ - 0.0040720468 * s_;
  const a = 1.9779984951 * l_ - 2.4285922050 * m_ + 0.4505937099 * s_;
  const b = 0.0259040371 * l_ + 0.7827717662 * m_ - 0.8086757660 * s_;

  let C = Math.hypot(a, b);
  let H = 0;
  if (C >= 1e-6) {
    H = normHue((Math.atan2(b, a) * 180) / Math.PI);
  } else {
    C = 0;
  }
  return { l: clamp01(L), c: C, h: H };
}

export function fromOKLCH(ok) {
  const rad = (ok.h * Math.PI) / 180;
  const a = ok.c * Math.cos(rad);
  const b = ok.c * Math.sin(rad);

  const l_ = ok.l + 0.3963377774 * a + 0.2158037573 * b;
  const m_ = ok.l - 0.1055613458 * a - 0.0638541728 * b;
  const s_ = ok.l - 0.0894841775 * a - 1.2914855480 * b;

  const l = l_ * l_ * l_;
  const m = m_ * m_ * m_;
  const s = s_ * s_ * s_;

  const lr = +4.0767416621 * l - 3.3077115913 * m + 0.2309699292 * s;
  const lg = -1.2684380046 * l + 2.6097574011 * m - 0.3413193965 * s;
  const lb = -0.0041960863 * l - 0.7034186147 * m + 1.7076147010 * s;

  return {
    r: linearToSRGB(lr),
    g: linearToSRGB(lg),
    b: linearToSRGB(lb),
    a: 255,
  };
}

function hex2(n) {
  return n.toString(16).padStart(2, '0');
}

export function toHex(c) {
  return `#${hex2(c.r)}${hex2(c.g)}${hex2(c.b)}`;
}

export function toHex8(c) {
  return `#${hex2(c.r)}${hex2(c.g)}${hex2(c.b)}${hex2(c.a)}`;
}

function formatAlphaStr(a) {
  const v = Math.round((a / 255) * 100) / 100;
  return String(v);
}

export function formatAll(c) {
  const hsl = toHSL(c);
  const hsv = toHSV(c);
  const cmyk = toCMYK(c);
  const ok = toOKLCH(c);

  let rgb = `rgb(${c.r}, ${c.g}, ${c.b})`;
  let hslStr = `hsl(${Math.round(hsl.h)}, ${Math.round(hsl.s)}%, ${Math.round(hsl.l)}%)`;
  let oklch = `oklch(${ok.l.toFixed(4)} ${ok.c.toFixed(4)} ${ok.h.toFixed(2)})`;
  if (c.a < 255) {
    const aStr = formatAlphaStr(c.a);
    rgb = `rgba(${c.r}, ${c.g}, ${c.b}, ${aStr})`;
    hslStr = `hsla(${Math.round(hsl.h)}, ${Math.round(hsl.s)}%, ${Math.round(hsl.l)}%, ${aStr})`;
    oklch = `oklch(${ok.l.toFixed(4)} ${ok.c.toFixed(4)} ${ok.h.toFixed(2)} / ${aStr})`;
  }
  const hsvStr = `hsv(${Math.round(hsv.h)}, ${Math.round(hsv.s)}%, ${Math.round(hsv.v)}%)`;
  const cmykStr = `cmyk(${Math.round(cmyk.c)}%, ${Math.round(cmyk.m)}%, ${Math.round(cmyk.y)}%, ${Math.round(cmyk.k)}%)`;

  return {
    rgba: c,
    hex: toHex(c),
    hex8: toHex8(c),
    rgb,
    hsl: hslStr,
    hsv: hsvStr,
    cmyk: cmykStr,
    oklch,
  };
}

export function relativeLuminance(c) {
  return 0.2126 * srgbToLinear(c.r) + 0.7152 * srgbToLinear(c.g) + 0.0722 * srgbToLinear(c.b);
}

export function compositeOver(fg, bg) {
  if (fg.a === 255) return fg;
  const a = fg.a / 255;
  const inv = 1 - a;
  return {
    r: clampByte(Math.round(fg.r * a + bg.r * inv)),
    g: clampByte(Math.round(fg.g * a + bg.g * inv)),
    b: clampByte(Math.round(fg.b * a + bg.b * inv)),
    a: 255,
  };
}

export function contrastRatio(fg, bg) {
  const eff = compositeOver(fg, bg);
  let l1 = relativeLuminance(eff);
  let l2 = relativeLuminance(bg);
  if (l1 < l2) [l1, l2] = [l2, l1];
  return (l1 + 0.05) / (l2 + 0.05);
}

export function suggestAccessible(fg, bg, target = 4.5) {
  const eff = compositeOver(fg, bg);
  if (contrastRatio(eff, bg) >= target) return eff;
  const base = toOKLCH(eff);
  const search = (towardLight) => {
    let lo = towardLight ? base.l : 0;
    let hi = towardLight ? 1 : base.l;
    let best = null;
    for (let i = 0; i < 24; i++) {
      const mid = (lo + hi) / 2;
      const cand = fromOKLCH({ l: mid, c: base.c, h: base.h });
      if (contrastRatio(cand, bg) >= target) {
        best = cand;
        if (towardLight) hi = mid;
        else lo = mid;
      } else if (towardLight) {
        lo = mid;
      } else {
        hi = mid;
      }
    }
    if (!best) {
      const endL = towardLight ? 1 : 0;
      const endC = fromOKLCH({ l: endL, c: 0, h: 0 });
      if (contrastRatio(endC, bg) >= target) {
        return { color: endC, dist: Math.abs(endL - base.l) };
      }
      return null;
    }
    return { color: best, dist: Math.abs(toOKLCH(best).l - base.l) };
  };

  const lightC = search(true);
  const darkC = search(false);
  if (lightC && darkC) return lightC.dist <= darkC.dist ? lightC.color : darkC.color;
  if (lightC) return lightC.color;
  if (darkC) return darkC.color;
  const white = { r: 255, g: 255, b: 255, a: 255 };
  const black = { r: 0, g: 0, b: 0, a: 255 };
  return contrastRatio(white, bg) >= contrastRatio(black, bg) ? white : black;
}

export function contrast(fg, bg) {
  const ratio = contrastRatio(fg, bg);
  const rounded = Math.round(ratio * 100) / 100;
  const aaNormal = ratio >= 4.5;
  return {
    ratio: rounded,
    formatted: `${rounded.toFixed(2)}:1`,
    aaNormal,
    aaLarge: ratio >= 3.0,
    aaaNormal: ratio >= 7.0,
    aaaLarge: ratio >= 4.5,
    suggestion: aaNormal ? '' : toHex(suggestAccessible(fg, bg, 4.5)),
  };
}

export function tintShadeRamp(c) {
  const mix = (target, t) => toHex({
    r: clampByte(Math.round(c.r + (target - c.r) * t)),
    g: clampByte(Math.round(c.g + (target - c.g) * t)),
    b: clampByte(Math.round(c.b + (target - c.b) * t)),
    a: 255,
  });
  return [
    mix(255, 0.8),
    mix(255, 0.6),
    mix(255, 0.4),
    mix(255, 0.2),
    toHex(c),
    mix(0, 0.2),
    mix(0, 0.4),
    mix(0, 0.6),
    mix(0, 0.8),
  ];
}

export function harmonies(c) {
  const base = toHSL(c);
  const shift = (deg) => toHex(fromHSL({ h: normHue(base.h + deg), s: base.s, l: base.l }));
  return [
    { name: 'Complementary', colors: [toHex(c), shift(180)] },
    { name: 'Analogous', colors: [shift(-30), toHex(c), shift(30)] },
    { name: 'Triadic', colors: [toHex(c), shift(120), shift(240)] },
    { name: 'Split-Complementary', colors: [toHex(c), shift(150), shift(210)] },
  ];
}

export function quantizeMedianCut(pixels, count = 8) {
  const limit = Math.max(1, Math.min(16, count | 0));
  const opaque = [];
  for (let i = 0; i < pixels.length; i++) {
    const p = pixels[i];
    if (p.a >= 128) opaque.push({ r: p.r, g: p.g, b: p.b, a: 255 });
  }
  if (opaque.length === 0) return [];

  const boxBounds = (box) => {
    let rMin = 255, rMax = 0, gMin = 255, gMax = 0, bMin = 255, bMax = 0;
    for (let i = 0; i < box.length; i++) {
      const p = box[i];
      if (p.r < rMin) rMin = p.r;
      if (p.r > rMax) rMax = p.r;
      if (p.g < gMin) gMin = p.g;
      if (p.g > gMax) gMax = p.g;
      if (p.b < bMin) bMin = p.b;
      if (p.b > bMax) bMax = p.b;
    }
    const dr = rMax - rMin;
    const dg = gMax - gMin;
    const db = bMax - bMin;
    if (dr >= dg && dr >= db) return { ch: 0, span: dr, mid: (rMin + rMax) >> 1 };
    if (dg >= db) return { ch: 1, span: dg, mid: (gMin + gMax) >> 1 };
    return { ch: 2, span: db, mid: (bMin + bMax) >> 1 };
  };

  const boxes = [opaque];
  while (boxes.length < limit) {
    let bestIdx = -1;
    let bestSpan = 0;
    let bestCh = 0;
    let bestMid = 0;
    for (let i = 0; i < boxes.length; i++) {
      if (boxes[i].length < 2) continue;
      const b = boxBounds(boxes[i]);
      if (b.span > bestSpan) {
        bestSpan = b.span;
        bestIdx = i;
        bestCh = b.ch;
        bestMid = b.mid;
      }
    }
    if (bestIdx < 0 || bestSpan === 0) break;
    const target = boxes[bestIdx];
    const left = [];
    const right = [];
    for (let i = 0; i < target.length; i++) {
      const p = target[i];
      const v = bestCh === 0 ? p.r : bestCh === 1 ? p.g : p.b;
      if (v <= bestMid) left.push(p);
      else right.push(p);
    }
    if (left.length === 0 || right.length === 0) break;
    boxes[bestIdx] = left;
    boxes.push(right);
  }

  const total = opaque.length;
  const entries = [];
  for (let i = 0; i < boxes.length; i++) {
    const box = boxes[i];
    if (box.length === 0) continue;
    let sr = 0, sg = 0, sb = 0;
    for (let j = 0; j < box.length; j++) {
      sr += box[j].r;
      sg += box[j].g;
      sb += box[j].b;
    }
    const n = box.length;
    const avg = {
      r: clampByte(Math.round(sr / n)),
      g: clampByte(Math.round(sg / n)),
      b: clampByte(Math.round(sb / n)),
      a: 255,
    };
    const f = formatAll(avg);
    entries.push({
      hex: f.hex,
      rgb: f.rgb,
      oklch: f.oklch,
      count: n,
      share: Math.round((n / total) * 1000) / 10,
    });
  }
  entries.sort((a, b) => (b.count !== a.count ? b.count - a.count : a.hex < b.hex ? -1 : a.hex > b.hex ? 1 : 0));
  return entries;
}

export function paletteCSSVariables(entries) {
  let out = ':root {\n';
  for (let i = 0; i < entries.length; i++) {
    out += `  --palette-${i + 1}: ${entries[i].hex};\n`;
  }
  out += '}\n';
  return out;
}

// --- Canvas drawing helpers (zero inline styles, strict CSP safe) -------------

function drawCheckerboard(ctx, w, h, size = 10) {
  ctx.fillStyle = '#e6e6e6';
  ctx.fillRect(0, 0, w, h);
  ctx.fillStyle = '#cccccc';
  for (let y = 0; y < h; y += size) {
    for (let x = 0; x < w; x += size) {
      if (((x / size) + (y / size)) % 2 === 0) ctx.fillRect(x, y, size, size);
    }
  }
}

function drawSwatchCanvas(canvas, color) {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const { width, height } = canvas;
  drawCheckerboard(ctx, width, height, 12);
  ctx.fillStyle = `rgba(${color.r}, ${color.g}, ${color.b}, ${color.a / 255})`;
  ctx.fillRect(0, 0, width, height);
}

function makeMiniSwatchCanvas(lu, hex) {
  const canvas = lu.el('canvas', { class: 'clr-mini-canvas', width: '64', height: '40', 'aria-hidden': 'true' });
  const ctx = canvas.getContext('2d');
  if (ctx) {
    ctx.fillStyle = hex;
    ctx.fillRect(0, 0, 64, 40);
  }
  return canvas;
}

function drawContrastCanvas(canvas, fg, bg, result) {
  const ctx = canvas.getContext('2d');
  if (!ctx) return;
  const { width, height } = canvas;
  ctx.fillStyle = toHex(bg);
  ctx.fillRect(0, 0, width, height);
  const eff = compositeOver(fg, bg);
  ctx.fillStyle = toHex(eff);
  ctx.textBaseline = 'top';
  ctx.font = '600 28px Inter, -apple-system, BlinkMacSystemFont, sans-serif';
  ctx.fillText('Large Display Heading (18pt+)', 24, 24);
  ctx.font = '400 16px Inter, -apple-system, BlinkMacSystemFont, sans-serif';
  ctx.fillText('Normal body copy: The quick brown fox jumps over the lazy dog.', 24, 72);
  ctx.fillText('WCAG 2.1 AA requires 4.5:1 for normal text and 3.0:1 for large text.', 24, 98);
  ctx.font = '600 15px ui-monospace, SFMono-Regular, Menlo, monospace';
  ctx.fillText(`Ratio ${result.formatted}  |  FG ${toHex(eff)}  on  BG ${toHex(bg)}`, 24, 144);
}

export function init(lu) {
  const { $, $$, el, setStatus, copyText, bindTabs, bindDropzone, errorText } = lu;

  bindTabs($('.tab-group'));

  // --- Convert tab ---
  const swatchCanvas = $('#clr-swatch-canvas');
  const swatchCaption = $('#clr-swatch-caption');
  const picker = $('#clr-picker');
  const mainInput = $('#clr-input');
  const convertStatus = $('#clr-convert-status');
  const rampBox = $('#clr-ramp');
  const harmoniesBox = $('#clr-harmonies');

  const fmtFields = {
    hex: $('#clr-fmt-hex'),
    hex8: $('#clr-fmt-hex8'),
    rgb: $('#clr-fmt-rgb'),
    hsl: $('#clr-fmt-hsl'),
    hsv: $('#clr-fmt-hsv'),
    cmyk: $('#clr-fmt-cmyk'),
    oklch: $('#clr-fmt-oklch'),
  };

  function applyColor(color, sourceField = null) {
    const f = formatAll(color);
    drawSwatchCanvas(swatchCanvas, color);
    swatchCaption.textContent = color.a < 255 ? `${f.hex8} (${f.oklch})` : `${f.hex} (${f.oklch})`;
    if (sourceField !== 'picker') picker.value = f.hex;
    if (sourceField !== 'main') mainInput.value = color.a < 255 ? f.hex8 : f.hex;
    for (const [key, input] of Object.entries(fmtFields)) {
      if (sourceField !== key) input.value = f[key];
    }

    // Shades & tints ramp
    const ramp = tintShadeRamp(color);
    rampBox.replaceChildren(...ramp.map((hex) => el('button', {
      type: 'button',
      class: 'clr-swatch-btn',
      title: `Use ${hex}`,
      on: {
        click: () => {
          applyColor(parseColor(hex));
          setStatus(convertStatus, `Selected ${hex}.`, 'ok');
        },
      },
    }, makeMiniSwatchCanvas(lu, hex), el('span', { class: 'clr-swatch-code mono', text: hex }))));

    // Harmonies
    const harms = harmonies(color);
    harmoniesBox.replaceChildren(...harms.map((h) => el('div', { class: 'clr-harmony-card' },
      el('h3', { class: 'clr-harmony-title', text: h.name }),
      el('div', { class: 'clr-harmony-row' }, ...h.colors.map((hex) => el('button', {
        type: 'button',
        class: 'clr-swatch-btn',
        title: `Use ${hex}`,
        on: {
          click: () => {
            applyColor(parseColor(hex));
            setStatus(convertStatus, `Selected ${hex} from ${h.name}.`, 'ok');
          },
        },
      }, makeMiniSwatchCanvas(lu, hex), el('span', { class: 'clr-swatch-code mono', text: hex })))),
    )));
  }

  function handleParse(text, sourceKey) {
    try {
      const c = parseColor(text);
      applyColor(c, sourceKey);
      setStatus(convertStatus, '', 'info');
    } catch (err) {
      setStatus(convertStatus, errorText(err), 'error');
    }
  }

  mainInput.addEventListener('input', () => handleParse(mainInput.value, 'main'));
  picker.addEventListener('input', () => handleParse(picker.value, 'picker'));
  for (const [key, input] of Object.entries(fmtFields)) {
    input.addEventListener('input', () => handleParse(input.value, key));
  }
  for (const btn of $$('[data-clr-sample]')) {
    btn.addEventListener('click', () => {
      handleParse(btn.dataset.clrSample, null);
    });
  }

  // --- WCAG Contrast tab ---
  const fgInput = $('#clr-fg');
  const bgInput = $('#clr-bg');
  const fgPicker = $('#clr-fg-picker');
  const bgPicker = $('#clr-bg-picker');
  const swapBtn = $('#clr-swap');
  const suggestBtn = $('#clr-apply-suggest');
  const suggestNote = $('#clr-suggest-note');
  const contrastStatus = $('#clr-contrast-status');
  const contrastCanvas = $('#clr-contrast-canvas');
  const ratioEl = $('#clr-ratio');
  const aaNormalEl = $('#clr-aa-normal');
  const aaLargeEl = $('#clr-aa-large');
  const aaaNormalEl = $('#clr-aaa-normal');
  const aaaLargeEl = $('#clr-aaa-large');

  let currentSuggestion = '';

  function setBadge(node, pass) {
    node.textContent = pass ? 'Pass' : 'Fail';
    node.dataset.state = pass ? 'pass' : 'fail';
  }

  function updateContrast(source = null) {
    try {
      const fg = parseColor(fgInput.value);
      const bg = parseColor(bgInput.value);
      if (source !== 'fgPicker') fgPicker.value = toHex(fg);
      if (source !== 'bgPicker') bgPicker.value = toHex(bg);
      const res = contrast(fg, bg);
      ratioEl.textContent = res.formatted;
      setBadge(aaNormalEl, res.aaNormal);
      setBadge(aaLargeEl, res.aaLarge);
      setBadge(aaaNormalEl, res.aaaNormal);
      setBadge(aaaLargeEl, res.aaaLarge);
      drawContrastCanvas(contrastCanvas, fg, bg, res);

      currentSuggestion = res.suggestion;
      if (res.suggestion) {
        suggestBtn.hidden = false;
        suggestBtn.textContent = `Use ${res.suggestion}`;
        suggestNote.textContent = `Nearest accessible foreground for AA Normal (4.5:1): ${res.suggestion}.`;
        suggestNote.hidden = false;
      } else {
        suggestBtn.hidden = true;
        suggestNote.hidden = true;
      }
      setStatus(contrastStatus, '', 'info');
    } catch (err) {
      setStatus(contrastStatus, errorText(err), 'error');
    }
  }

  fgInput.addEventListener('input', () => updateContrast('fg'));
  bgInput.addEventListener('input', () => updateContrast('bg'));
  fgPicker.addEventListener('input', () => { fgInput.value = fgPicker.value; updateContrast('fgPicker'); });
  bgPicker.addEventListener('input', () => { bgInput.value = bgPicker.value; updateContrast('bgPicker'); });
  swapBtn.addEventListener('click', () => {
    const tmp = fgInput.value;
    fgInput.value = bgInput.value;
    bgInput.value = tmp;
    updateContrast();
  });
  suggestBtn.addEventListener('click', () => {
    if (!currentSuggestion) return;
    fgInput.value = currentSuggestion;
    updateContrast();
    setStatus(contrastStatus, `Applied accessible foreground ${currentSuggestion}.`, 'ok');
  });

  // --- Image Palette tab ---
  const dropzone = $('#clr-dropzone');
  const fileInput = $('#clr-file');
  const countSelect = $('#clr-palette-count');
  const paletteClear = $('#clr-palette-clear');
  const paletteStatus = $('#clr-palette-status');
  const previewWrap = $('#clr-palette-preview-wrap');
  const paletteCanvas = $('#clr-palette-canvas');
  const paletteGrid = $('#clr-palette-grid');
  const paletteCSS = $('#clr-palette-css');

  let sampledPixels = null;

  function renderPalette() {
    if (!sampledPixels) return;
    const count = Number(countSelect.value) || 8;
    const entries = quantizeMedianCut(sampledPixels, count);
    if (entries.length === 0) {
      paletteGrid.replaceChildren();
      paletteCSS.value = '';
      setStatus(paletteStatus, 'Image contains no opaque pixels to extract.', 'error');
      return;
    }
    paletteGrid.replaceChildren(...entries.map((entry, idx) => {
      const swatch = lu.el('canvas', { class: 'clr-pal-swatch', width: '96', height: '56', 'aria-hidden': 'true' });
      const ctx = swatch.getContext('2d');
      if (ctx) {
        ctx.fillStyle = entry.hex;
        ctx.fillRect(0, 0, 96, 56);
      }
      const copyBtn = el('button', {
        type: 'button',
        class: 'btn btn-secondary clr-pal-copy',
        text: 'Copy HEX',
        on: { click: (e) => copyText(entry.hex, e.currentTarget) },
      });
      return el('div', { class: 'clr-pal-card' },
        swatch,
        el('div', { class: 'clr-pal-info' },
          el('strong', { class: 'mono', text: `${entry.hex} (${entry.share.toFixed(1)}%)` }),
          el('span', { class: 'clr-pal-meta mono', text: entry.rgb }),
          el('span', { class: 'clr-pal-meta mono', text: entry.oklch }),
        ),
        copyBtn,
      );
    }));
    paletteCSS.value = paletteCSSVariables(entries);
    setStatus(paletteStatus, `Extracted ${entries.length} dominant colors.`, 'ok');
  }

  async function loadImageFile(file) {
    if (!file.type.startsWith('image/')) {
      setStatus(paletteStatus, `${file.name} is not a supported image file.`, 'error');
      return;
    }
    const url = URL.createObjectURL(file);
    try {
      const img = await new Promise((resolve, reject) => {
        const image = new Image();
        image.onload = () => resolve(image);
        image.onerror = () => reject(new Error(`Could not decode ${file.name} as an image.`));
        image.src = url;
      });
      const maxDim = 160;
      const scale = Math.min(1, maxDim / Math.max(img.naturalWidth || 1, img.naturalHeight || 1));
      const sw = Math.max(1, Math.round((img.naturalWidth || 1) * scale));
      const sh = Math.max(1, Math.round((img.naturalHeight || 1) * scale));

      const off = document.createElement('canvas');
      off.width = sw;
      off.height = sh;
      const offCtx = off.getContext('2d', { willReadFrequently: true });
      offCtx.drawImage(img, 0, 0, sw, sh);
      const data = offCtx.getImageData(0, 0, sw, sh).data;
      const pixels = [];
      for (let i = 0; i < data.length; i += 4) {
        pixels.push({ r: data[i], g: data[i + 1], b: data[i + 2], a: data[i + 3] });
      }
      sampledPixels = pixels;

      // Draw thumbnail on visible canvas
      const pw = paletteCanvas.width;
      const ph = paletteCanvas.height;
      const pctx = paletteCanvas.getContext('2d');
      pctx.clearRect(0, 0, pw, ph);
      const fit = Math.min(pw / img.naturalWidth, ph / img.naturalHeight);
      const dw = Math.round(img.naturalWidth * fit);
      const dh = Math.round(img.naturalHeight * fit);
      pctx.drawImage(img, Math.round((pw - dw) / 2), Math.round((ph - dh) / 2), dw, dh);
      previewWrap.hidden = false;

      renderPalette();
    } catch (err) {
      sampledPixels = null;
      previewWrap.hidden = true;
      paletteGrid.replaceChildren();
      paletteCSS.value = '';
      setStatus(paletteStatus, errorText(err), 'error');
    } finally {
      URL.revokeObjectURL(url);
    }
  }

  bindDropzone(dropzone, fileInput, (files) => {
    if (files.length) loadImageFile(files[0]);
  });
  countSelect.addEventListener('change', renderPalette);
  paletteClear.addEventListener('click', () => {
    sampledPixels = null;
    previewWrap.hidden = true;
    paletteGrid.replaceChildren();
    paletteCSS.value = '';
    const strip = $('.dropzone-file', dropzone);
    if (strip) strip.hidden = true;
    setStatus(paletteStatus, '', 'info');
  });

  // Initial render
  applyColor(parseColor('#c84326'));
  updateContrast();
}

export const mcp = {
  convert: ({ color } = {}) => {
    const c = parseColor(color);
    return {
      hex: toHex(c), hex8: toHex8(c), formats: formatAll(c),
      hsl: toHSL(c), hsv: toHSV(c), cmyk: toCMYK(c), oklch: toOKLCH(c),
      luminance: relativeLuminance(c), ramp: tintShadeRamp(c), harmonies: harmonies(c),
    };
  },
  contrast: ({ foreground, background, target_ratio = 4.5 } = {}) => {
    const fg = parseColor(foreground);
    const bg = parseColor(background);
    const suggested = suggestAccessible(fg, bg, Number(target_ratio) || 4.5);
    return { contrast: contrast(fg, bg), suggested_foreground: toHex(suggested), suggested_ratio: contrastRatio(suggested, bg) };
  },
};
