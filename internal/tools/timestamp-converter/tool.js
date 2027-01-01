// Unix Timestamp and Time Zone Converter.
//
// This is the browser twin of the Go package pkg/tools/timestamp. A test
// feeds both the same timestamps, date strings, zones and wall-clock times,
// and requires the same answers, so every rule here has a counterpart there:
// how a number's unit is guessed, which date spellings are read, how a time
// that repeats or never happens is resolved, and how each result is spelled.
//
// The one deliberate difference is where time zone rules come from. Go reads
// them from its own copy of the IANA database; this script asks the browser
// (Intl.DateTimeFormat), so no zone data ships with the page and the zones
// are the ones the browser itself knows.
//
// An instant is { sec, nsec }: whole seconds since 1970-01-01T00:00:00Z, and
// 0 to 999,999,999 nanoseconds counted forwards, limited to the years 1 to 9999.

export const MIN_SECONDS = -62135596800;
export const MAX_SECONDS = 253402300799;

export const MESSAGES = {
  empty: 'Enter a Unix timestamp or a date.',
  unreadable: 'This is not a Unix timestamp or a date I can read. Try 1767225600, 2026-01-01T00:00:00Z or Thu, 01 Jan 2026 00:00:00 +0000.',
  tooLong: 'This number has too many digits.',
  range: 'This moment is outside the years 1 to 9999.',
  noSuchDate: 'This date or time does not exist.',
};

export class TimestampError extends Error {
  constructor(message) {
    super(message);
    this.name = 'TimestampError';
  }
}

const fail = (message) => { throw new TimestampError(message); };

export const UNITS = [
  { id: 'auto', label: 'Auto-detect', nanos: 0 },
  { id: 's', label: 'Seconds', nanos: 1_000_000_000 },
  { id: 'ms', label: 'Milliseconds', nanos: 1_000_000 },
  { id: 'us', label: 'Microseconds', nanos: 1_000 },
  { id: 'ns', label: 'Nanoseconds', nanos: 1 },
];

export const DEFAULT_ZONES = ['Local', 'UTC', 'America/New_York', 'America/Los_Angeles', 'Europe/London', 'Europe/Madrid', 'Asia/Tokyo', 'Australia/Sydney'];
export const PRESET_ZONES = ['Local', 'UTC', 'America/New_York', 'America/Los_Angeles', 'Europe/London', 'Europe/Berlin', 'Asia/Kolkata', 'Asia/Tokyo', 'Australia/Sydney'];

const MAX_DIGITS = 40;

const WEEKDAYS = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];
const MONTHS = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
const RFC_ZONES = {
  ut: 0, utc: 0, gmt: 0, z: 0,
  est: -5 * 3600, edt: -4 * 3600, cst: -6 * 3600, cdt: -5 * 3600,
  mst: -7 * 3600, mdt: -6 * 3600, pst: -8 * 3600, pdt: -7 * 3600,
};

// The same expressions as the Go package, character for character.
const NUMBER_RE = /^([+-]?)([0-9]+)(?:\.([0-9]+))?$/;
const ISO_RE = /^([0-9]{4})-([0-9]{2})-([0-9]{2})(?:[Tt ]([0-9]{2}):([0-9]{2})(?::([0-9]{2})(?:[.,]([0-9]{1,9}))?)?[ ]?(Z|z|UTC|utc|GMT|gmt|[+-][0-9]{2}(?::?[0-9]{2})?)?)?$/;
const COMPACT_RE = /^([0-9]{4})([0-9]{2})([0-9]{2})[Tt]([0-9]{2})([0-9]{2})(?:([0-9]{2})(?:[.,]([0-9]{1,9}))?)?(Z|z|[+-][0-9]{2}(?::?[0-9]{2})?)?$/;
const RFC_RE = /^(?:([A-Za-z]{3,9}),[ \t]*)?([0-9]{1,2})[ \t]+([A-Za-z]{3,9})[ \t]+([0-9]{2,4})[ \t]+([0-9]{1,2}):([0-9]{2})(?::([0-9]{2}))?[ \t]+(Z|z|[A-Za-z]{2,4}|[+-][0-9]{4})(?:[ \t]*\([^()]*\))?$/;
const FIXED_ZONE_RE = /^(?:UTC|GMT|utc|gmt)?([+-])([0-9]{1,2})(?::?([0-9]{2}))?$/;

const pad = (n, width = 2) => String(n).padStart(width, '0');
const floorDiv = (a, b) => Math.floor(a / b);

// --- Calendar arithmetic ----------------------------------------------------------

// daysFromCivil counts the days from 1970-01-01 to a date of the proleptic
// Gregorian calendar.
export function daysFromCivil(year, month, day) {
  const y = month <= 2 ? year - 1 : year;
  const era = floorDiv(y, 400);
  const yoe = y - era * 400;
  const mp = (month + 9) % 12;
  const doy = floorDiv(153 * mp + 2, 5) + day - 1;
  const doe = yoe * 365 + floorDiv(yoe, 4) - floorDiv(yoe, 100) + doy;
  return era * 146097 + doe - 719468;
}

export function civilFromDays(days) {
  const z = days + 719468;
  const era = floorDiv(z, 146097);
  const doe = z - era * 146097;
  const yoe = floorDiv(doe - floorDiv(doe, 1460) + floorDiv(doe, 36524) - floorDiv(doe, 146096), 365);
  const doy = doe - (365 * yoe + floorDiv(yoe, 4) - floorDiv(yoe, 100));
  const mp = floorDiv(5 * doy + 2, 153);
  const day = doy - floorDiv(153 * mp + 2, 5) + 1;
  const month = mp < 10 ? mp + 3 : mp - 9;
  return { year: yoe + era * 400 + (month <= 2 ? 1 : 0), month, day };
}

const isLeap = (year) => year % 4 === 0 && (year % 100 !== 0 || year % 400 === 0);

function daysIn(year, month) {
  if (month === 2) return isLeap(year) ? 29 : 28;
  return [4, 6, 9, 11].includes(month) ? 30 : 31;
}

function validWall(year, month, day, hour, minute, second) {
  return year >= 1 && year <= 9999 && month >= 1 && month <= 12 && day >= 1 && day <= daysIn(year, month)
    && hour >= 0 && hour <= 23 && minute >= 0 && minute <= 59 && second >= 0 && second <= 59;
}

const wallSeconds = (year, month, day, hour, minute, second) => daysFromCivil(year, month, day) * 86400 + hour * 3600 + minute * 60 + second;

const validInstant = (at) => at.nsec >= 0 && at.nsec < 1_000_000_000 && at.sec >= MIN_SECONDS && at.sec <= MAX_SECONDS;

const weekdayOfDays = (days) => (((days + 4) % 7) + 7) % 7;

// --- Units and numbers -------------------------------------------------------------

// detectUnit guesses the unit of a timestamp from the digits of its whole part.
export function detectUnit(digits) {
  const n = digits.replace(/^0+/, '').length;
  if (n <= 11) return 's';
  if (n <= 14) return 'ms';
  if (n <= 17) return 'us';
  return 'ns';
}

const unitNanos = (unit) => UNITS.find((entry) => entry.id === unit && entry.nanos > 0)?.nanos;

function parseNumber(negative, whole, fraction, unit) {
  if (whole.length + fraction.length > MAX_DIGITS) fail(MESSAGES.tooLong);
  const used = !unit || unit === 'auto' ? detectUnit(whole) : unit;
  const perUnit = unitNanos(used);
  if (!perUnit) fail(MESSAGES.unreadable);
  const scaled = BigInt(whole + fraction) * BigInt(perUnit);
  const scale = 10n ** BigInt(fraction.length);
  let nanos = scaled / scale;
  if (negative) {
    nanos = -nanos;
    if (scaled % scale !== 0n) nanos -= 1n;
  }
  let sec = nanos / 1_000_000_000n;
  let nsec = nanos % 1_000_000_000n;
  if (nsec < 0n) {
    sec -= 1n;
    nsec += 1_000_000_000n;
  }
  if (sec < BigInt(MIN_SECONDS) || sec > BigInt(MAX_SECONDS)) fail(MESSAGES.range);
  return { instant: { sec: Number(sec), nsec: Number(nsec) }, kind: 'epoch', unit: used, hasOffset: false, offsetSeconds: 0 };
}

// formatEpoch writes an instant as a decimal count of a unit.
export function formatEpoch(at, unit = 's') {
  const per = unitNanos(unit) ?? 1_000_000_000;
  let total = BigInt(at.sec) * 1_000_000_000n + BigInt(at.nsec);
  const sign = total < 0n ? '-' : '';
  if (total < 0n) total = -total;
  const whole = total / BigInt(per);
  const rest = total % BigInt(per);
  if (rest === 0n) return `${sign}${whole}`;
  const width = String(per).length - 1;
  return `${sign}${whole}.${String(rest).padStart(width, '0').replace(/0+$/, '')}`;
}

// --- Dates -------------------------------------------------------------------------

function offsetOf(text) {
  if (!text) return { has: false, seconds: 0 };
  if (['z', 'utc', 'gmt'].includes(text.toLowerCase())) return { has: true, seconds: 0 };
  const digits = text.slice(1).replace(/:/g, '');
  const hours = Number(digits.slice(0, 2));
  const minutes = digits.length > 2 ? Number(digits.slice(2)) : 0;
  if (hours > 23 || minutes > 59) fail(MESSAGES.noSuchDate);
  const seconds = hours * 3600 + minutes * 60;
  return { has: true, seconds: text[0] === '-' ? -seconds : seconds };
}

const fractionNanos = (digits) => Number(`${digits ?? ''}000000000`.slice(0, 9));

function parseISO(m, zone) {
  const [year, month, day, hour, minute, second] = [m[1], m[2], m[3], m[4] ?? '0', m[5] ?? '0', m[6] ?? '0'].map(Number);
  const nsec = fractionNanos(m[7]);
  if (year < 1 || !validWall(year, month, day, hour, minute, second)) fail(MESSAGES.noSuchDate);
  const offset = offsetOf(m[8]);
  let instant;
  if (offset.has) {
    instant = { sec: wallSeconds(year, month, day, hour, minute, second) - offset.seconds, nsec };
    if (!validInstant(instant)) fail(MESSAGES.range);
  } else {
    instant = fromLocal(zone, { year, month, day, hour, minute, second, nsec });
  }
  return { instant, kind: 'iso', unit: '', hasOffset: offset.has, offsetSeconds: offset.seconds };
}

const nameIndex = (names, word) => {
  const lower = word.toLowerCase();
  return names.findIndex((name) => lower === name.toLowerCase() || (lower.length === 3 && lower === name.slice(0, 3).toLowerCase()));
};

function parseRFC2822(m) {
  if (m[1] && nameIndex(WEEKDAYS, m[1]) < 0) fail(MESSAGES.unreadable);
  const month = nameIndex(MONTHS, m[3]) + 1;
  if (month === 0) fail(MESSAGES.unreadable);
  const day = Number(m[2]);
  let year = Number(m[4]);
  if (m[4].length === 2) {
    year += 1900;
    if (year < 1950) year += 100;
  } else if (m[4].length === 3) {
    year += 1900;
  }
  const hour = Number(m[5]);
  const minute = Number(m[6]);
  const second = Number(m[7] ?? '0');
  if (year < 1 || !validWall(year, month, day, hour, minute, second)) fail(MESSAGES.noSuchDate);
  let offset;
  if (m[8][0] === '+' || m[8][0] === '-') offset = offsetOf(m[8]).seconds;
  else if (Object.hasOwn(RFC_ZONES, m[8].toLowerCase())) offset = RFC_ZONES[m[8].toLowerCase()];
  else fail(MESSAGES.unreadable);
  const instant = { sec: wallSeconds(year, month, day, hour, minute, second) - offset, nsec: 0 };
  if (!validInstant(instant)) fail(MESSAGES.range);
  return { instant, kind: 'rfc2822', unit: '', hasOffset: true, offsetSeconds: offset };
}

// parse reads a Unix timestamp, an ISO 8601 or RFC 3339 date, an SQL date or
// an RFC 2822 date. It throws a TimestampError for anything else.
export function parse(input, { unit = 'auto', zone = UTC } = {}) {
  const text = input.replace(/^[ \t\r\n]+|[ \t\r\n]+$/g, '');
  if (text === '') fail(MESSAGES.empty);
  let m = NUMBER_RE.exec(text);
  if (m) return parseNumber(m[1] === '-', m[2], m[3] ?? '', unit);
  m = ISO_RE.exec(text);
  if (m) return parseISO(m, zone);
  m = COMPACT_RE.exec(text);
  if (m) return parseISO(m, zone);
  m = RFC_RE.exec(text);
  if (m) return parseRFC2822(m);
  return fail(MESSAGES.unreadable);
}

// --- Time zones --------------------------------------------------------------------

// offsetLabel spells an offset as "UTC+01:00".
export function offsetLabel(seconds) {
  const sign = seconds < 0 ? '-' : '+';
  const abs = Math.abs(seconds);
  const label = `UTC${sign}${pad(floorDiv(abs, 3600))}:${pad(floorDiv(abs % 3600, 60))}`;
  return abs % 60 === 0 ? label : `${label}:${pad(abs % 60)}`;
}

// offsetDifference spells how far ahead (+) or behind (-) an offset is of
// another, as "+9h" or "-5h 30m".
export function offsetDifference(offset, reference) {
  let diff = offset - reference;
  if (diff === 0) return 'same';
  const sign = diff < 0 ? '-' : '+';
  diff = Math.abs(diff);
  const parts = [];
  if (diff >= 3600) parts.push(`${floorDiv(diff, 3600)}h`);
  if (diff % 3600 >= 60) parts.push(`${floorDiv(diff % 3600, 60)}m`);
  if (diff % 60 !== 0) parts.push(`${diff % 60}s`);
  return sign + parts.join(' ');
}

export const UTC = { name: 'UTC', offsetAt: () => 0 };

const intlZones = new Map();

function intlZone(name) {
  let zone = intlZones.get(name);
  if (zone) return zone;
  const format = new Intl.DateTimeFormat('en-US', {
    timeZone: name, hourCycle: 'h23', era: 'short', year: 'numeric', month: 'numeric', day: 'numeric', hour: 'numeric', minute: 'numeric', second: 'numeric',
  });
  zone = {
    name,
    offsetAt(sec) {
      const parts = {};
      for (const part of format.formatToParts(new Date(sec * 1000))) parts[part.type] = part.value;
      const year = /^b/i.test(parts.era) ? 1 - Number(parts.year) : Number(parts.year);
      const local = wallSeconds(year, Number(parts.month), Number(parts.day), Number(parts.hour) % 24, Number(parts.minute), Number(parts.second));
      return local - sec;
    },
  };
  intlZones.set(name, zone);
  return zone;
}

// zoneNames lists the IANA zones the browser knows.
export function zoneNames() {
  let names = [];
  try {
    names = Intl.supportedValuesOf('timeZone');
  } catch {
    // An older browser: it still accepts any zone typed in by name.
  }
  return names.includes('UTC') ? names : ['UTC', ...names];
}

// makeZone finds a zone by IANA name, by "UTC", or by a fixed offset such as
// "UTC+05:30". It throws a TimestampError for a name the browser does not know.
export function makeZone(name) {
  const text = String(name).trim();
  if (text === '') fail('Enter a time zone.');
  if (['utc', 'gmt', 'z', 'etc/utc'].includes(text.toLowerCase())) return UTC;
  const m = FIXED_ZONE_RE.exec(text);
  if (m) {
    const hours = Number(m[2]);
    const minutes = Number(m[3] ?? '0');
    if (hours > 23 || minutes > 59) fail(`"${text}" is not a time zone offset.`);
    const seconds = (hours * 3600 + minutes * 60) * (m[1] === '-' ? -1 : 1);
    return { name: offsetLabel(seconds), offsetAt: () => seconds };
  }
  try {
    new Intl.DateTimeFormat('en-US', { timeZone: text });
  } catch {
    fail(`The time zone "${text}" is not known to this browser.`);
  }
  return intlZone(text);
}

// localZoneName is the IANA name of the browser's own time zone.
export function localZoneName() {
  return new Intl.DateTimeFormat().resolvedOptions().timeZone || 'UTC';
}

// --- Wall clocks -------------------------------------------------------------------

// fromLocal finds the instant at which a clock in the zone shows the wall
// time. Where the time occurs twice it is the first; where it never occurs
// it is read with the offset from before the gap, which lands after the gap.
export function fromLocal(zone, wall) {
  const { year, month, day, hour = 0, minute = 0, second = 0, nsec = 0 } = wall;
  if (!validWall(year, month, day, hour, minute, second) || nsec < 0 || nsec >= 1_000_000_000) fail(MESSAGES.noSuchDate);
  const local = wallSeconds(year, month, day, hour, minute, second);
  const before = zone.offsetAt(local - 86400);
  const after = zone.offsetAt(local + 86400);
  let sec = local - before;
  const [earlier, later] = after > before ? [after, before] : [before, after];
  if (zone.offsetAt(local - earlier) === earlier) sec = local - earlier;
  else if (zone.offsetAt(local - later) === later) sec = local - later;
  const at = { sec, nsec };
  if (!validInstant(at)) fail(MESSAGES.range);
  return at;
}

// localWall is the wall time an instant has in the zone.
export function localWall(at, zone) {
  const local = at.sec + zone.offsetAt(at.sec);
  const days = floorDiv(local, 86400);
  const rest = local - days * 86400;
  const { year, month, day } = civilFromDays(days);
  return { year, month, day, hour: floorDiv(rest, 3600), minute: floorDiv(rest % 3600, 60), second: rest % 60, nsec: at.nsec, days };
}

// addDays moves an instant by calendar days of the zone, keeping the time of
// day on the clock.
export function addDays(at, zone, days) {
  const wall = localWall(at, zone);
  return fromLocal(zone, { ...wall, ...civilFromDays(wall.days + days) });
}

export const startOfDay = (at, zone) => {
  const { year, month, day } = localWall(at, zone);
  return fromLocal(zone, { year, month, day });
};

export const startOfMonth = (at, zone) => {
  const { year, month } = localWall(at, zone);
  return fromLocal(zone, { year, month, day: 1 });
};

export function addSeconds(at, seconds) {
  const next = { sec: at.sec + seconds, nsec: at.nsec };
  if (!validInstant(next)) fail(MESSAGES.range);
  return next;
}

// --- Results -----------------------------------------------------------------------

function weeksIn(year) {
  const p = (y) => (y + floorDiv(y, 4) - floorDiv(y, 100) + floorDiv(y, 400)) % 7;
  return p(year) === 4 || p(year - 1) === 3 ? 53 : 52;
}

// isoWeek is the ISO 8601 week-numbering year and week of a local date.
function isoWeek({ year, days }) {
  const weekday = weekdayOfDays(days) || 7;
  const dayOfYear = days - daysFromCivil(year, 1, 1) + 1;
  const week = floorDiv(dayOfYear - weekday + 10, 7);
  if (week < 1) return { year: year - 1, week: weeksIn(year - 1) };
  if (week > weeksIn(year)) return { year: year + 1, week: 1 };
  return { year, week };
}

function units(at, perSecond) {
  return (BigInt(at.sec) * BigInt(perSecond) + (BigInt(at.nsec) * BigInt(perSecond)) / 1_000_000_000n).toString();
}

function fraction(nsec) {
  if (nsec === 0) return '';
  if (nsec % 1_000_000 === 0) return `.${pad(nsec / 1_000_000, 3)}`;
  if (nsec % 1_000 === 0) return `.${pad(nsec / 1_000, 6)}`;
  return `.${pad(nsec, 9)}`;
}

function iso(w, offset, utc) {
  const text = `${pad(w.year, 4)}-${pad(w.month)}-${pad(w.day)}T${pad(w.hour)}:${pad(w.minute)}:${pad(w.second)}${fraction(w.nsec)}`;
  return utc ? `${text}Z` : text + offsetLabel(offset).slice(3);
}

const human = (w, weekday, suffix) => `${WEEKDAYS[weekday]}, ${w.day} ${MONTHS[w.month - 1]} ${w.year}, ${pad(w.hour)}:${pad(w.minute)}:${pad(w.second)} ${suffix}`;

function rfcOffset(seconds) {
  const abs = Math.abs(seconds);
  return `${seconds < 0 ? '-' : '+'}${pad(floorDiv(abs, 3600))}${pad(floorDiv(abs % 3600, 60))}`;
}

// relative says how far an instant is from a reference, as "3 hours ago" or
// "in 2 days". It counts whole units and rounds towards zero.
export function relative(at, now) {
  let delta = at.sec - now.sec;
  const nanos = at.nsec - now.nsec;
  if (delta > 0 && nanos < 0) delta--;
  else if (delta < 0 && nanos > 0) delta++;
  const future = delta > 0;
  delta = Math.abs(delta);
  if (delta < 1) return 'just now';
  let count;
  let unit;
  if (delta < 60) [count, unit] = [delta, 'second'];
  else if (delta < 3600) [count, unit] = [floorDiv(delta, 60), 'minute'];
  else if (delta < 86400) [count, unit] = [floorDiv(delta, 3600), 'hour'];
  else if (delta < 2629800) [count, unit] = [floorDiv(delta, 86400), 'day'];
  else if (delta < 31557600) [count, unit] = [floorDiv(delta, 2629800), 'month'];
  else [count, unit] = [floorDiv(delta, 31557600), 'year'];
  if (count !== 1) unit += 's';
  return future ? `in ${count} ${unit}` : `${count} ${unit} ago`;
}

// describe spells an instant out in a zone. now is where "relative" counts from.
export function describe(at, zone, now) {
  const offset = zone.offsetAt(at.sec);
  const local = localWall(at, zone);
  const utc = localWall(at, UTC);
  const weekday = weekdayOfDays(local.days);
  const week = isoWeek(local);
  return {
    seconds: units(at, 1),
    milliseconds: units(at, 1_000),
    microseconds: units(at, 1_000_000),
    nanoseconds: units(at, 1_000_000_000),
    isoUTC: iso(utc, 0, true),
    isoLocal: iso(local, offset, false),
    rfc2822: `${WEEKDAYS[weekday].slice(0, 3)}, ${pad(local.day)} ${MONTHS[local.month - 1].slice(0, 3)} ${pad(local.year, 4)} ${pad(local.hour)}:${pad(local.minute)}:${pad(local.second)} ${rfcOffset(offset)}`,
    humanLocal: human(local, weekday, offsetLabel(offset)),
    humanUTC: human(utc, weekdayOfDays(utc.days), 'UTC'),
    relative: relative(at, now),
    weekday: WEEKDAYS[weekday],
    dayOfYear: local.days - daysFromCivil(local.year, 1, 1) + 1,
    isoWeek: `${pad(week.year, 4)}-W${pad(week.week)}`,
    leapYear: isLeap(local.year),
    offset: offsetLabel(offset),
  };
}

// daypart classifies a moment of the week by the clock of a place.
export function daypart(weekday, hour) {
  if (weekday === 0 || weekday === 6) return 'weekend';
  return hour >= 9 && hour < 17 ? 'business' : 'off';
}

// row is the instant as one line of the world table, measured against the
// offset of a reference zone.
export function row(at, zone, reference) {
  const offset = zone.offsetAt(at.sec);
  const w = localWall(at, zone);
  const weekday = weekdayOfDays(w.days);
  return {
    zone: zone.name,
    date: `${pad(w.year, 4)}-${pad(w.month)}-${pad(w.day)}`,
    time: `${pad(w.hour)}:${pad(w.minute)}:${pad(w.second)}`,
    weekday: WEEKDAYS[weekday].slice(0, 3),
    offset: offsetLabel(offset),
    offsetSeconds: offset,
    difference: offsetDifference(offset, reference.offsetAt(at.sec)),
    daypart: daypart(weekday, w.hour),
  };
}

// --- The page -----------------------------------------------------------------------

// What each line of the results table shows, by the name of its cell.
const RESULTS = [
  ['seconds', (d) => d.seconds],
  ['milliseconds', (d) => d.milliseconds],
  ['microseconds', (d) => d.microseconds],
  ['nanoseconds', (d) => d.nanoseconds],
  ['iso-utc', (d) => d.isoUTC],
  ['iso-local', (d) => d.isoLocal],
  ['rfc2822', (d) => d.rfc2822],
  ['human-local', (d) => d.humanLocal],
  ['human-utc', (d) => d.humanUTC],
  ['relative', (d) => d.relative],
  ['day-of-year', (d) => String(d.dayOfYear)],
  ['iso-week', (d) => d.isoWeek],
  ['leap-year', (d) => (d.leapYear ? 'Yes' : 'No')],
];

const DASH = '–';
const TICK_MS = 100;
const DATE_TIME = /^([0-9]{4,6})-([0-9]{2})-([0-9]{2})T([0-9]{2}):([0-9]{2})(?::([0-9]{2})(?:\.([0-9]{1,3}))?)?$/;

const nowInstant = () => {
  const ms = Date.now();
  return { sec: Math.floor(ms / 1000), nsec: (ms - Math.floor(ms / 1000) * 1000) * 1_000_000 };
};

// dateTimeValue is the value of a datetime-local field for a wall time.
const dateTimeValue = (w) => `${pad(w.year, 4)}-${pad(w.month)}-${pad(w.day)}T${pad(w.hour)}:${pad(w.minute)}:${pad(w.second)}.${pad(Math.floor(w.nsec / 1_000_000), 3)}`;

export function init(lu) {
  const { $, $$, el } = lu;
  const nowSec = $('#tc-now-sec');
  const nowMs = $('#tc-now-ms');
  const nowIso = $('#tc-now-iso');
  const nowState = $('#tc-now-state');
  const pauseButton = $('#tc-pause');
  const useNow = $('#tc-use-now');
  const zoneInput = $('#tc-zone');
  const zoneList = $('#tc-zone-list');
  const zoneStatus = $('#tc-zone-status');
  const input = $('#tc-input');
  const unitSelect = $('#tc-unit');
  const status = $('#tc-status');
  const dateTime = $('#tc-datetime');
  const quickButtons = $$('[data-shift]');
  const presets = $$('[data-zone]');
  const cells = new Map(RESULTS.map(([key]) => [key, $(`#tc-out-${key}`)]));
  const addInput = $('#tc-add-zone');
  const addButton = $('#tc-add');
  const resetButton = $('#tc-reset-zones');
  const worldStatus = $('#tc-world-status');
  const world = $('#tc-world');

  const localName = localZoneName();
  const names = zoneNames();
  const known = new Map(names.map((name) => [name.toLowerCase(), name]));
  zoneList.replaceChildren(...['Local', ...names].map((name) => el('option', { value: name })));

  // resolve finds a zone by what was typed. "Local" is the browser's own.
  function resolve(text) {
    const typed = text.trim();
    if (typed.toLowerCase() === 'local') return { label: 'Local', zone: makeZone(localName) };
    const zone = makeZone(known.get(typed.toLowerCase()) ?? typed);
    return { label: zone.name, zone };
  }

  const local = resolve('Local');
  let chosen = local;
  let worldZones = DEFAULT_ZONES.map(resolve);
  let instant = null;
  let source = 'text';
  let paused = false;

  // --- The clock ---

  let shownMs = -1;
  function tick() {
    if (paused) return;
    const ms = Date.now();
    if (ms === shownMs) return;
    shownMs = ms;
    const at = nowInstant();
    nowSec.textContent = String(at.sec);
    nowMs.textContent = String(ms);
    nowIso.textContent = describe(at, UTC, at).isoUTC;
    if (instant && at.nsec < TICK_MS * 1_000_000) cells.get('relative').textContent = relative(instant, at);
  }

  function setPaused(value) {
    paused = value;
    pauseButton.textContent = paused ? 'Resume' : 'Pause';
    pauseButton.setAttribute('aria-pressed', String(paused));
    nowState.dataset.state = paused ? 'paused' : 'live';
    nowState.textContent = paused ? 'Paused' : 'Live';
    if (!paused) tick();
  }

  // --- Showing the moment ---

  function badge(daypart, label) {
    if (daypart === 'business') return el('span', { class: 'tc-badge tc-business', text: label });
    if (daypart === 'weekend') return el('span', { class: 'tc-badge tc-weekend', text: label });
    return el('span', { class: 'tc-badge tc-off', text: label });
  }

  const DAYPART_LABELS = { business: 'Business hours', weekend: 'Weekend', off: 'Off hours' };

  function renderWorld() {
    if (!instant) {
      world.replaceChildren(el('tr', {}, el('td', { class: 'tc-empty', colspan: '6', text: 'Convert a moment to compare it across time zones.' })));
      return;
    }
    if (worldZones.length === 0) {
      world.replaceChildren(el('tr', {}, el('td', { class: 'tc-empty', colspan: '6', text: 'No time zones. Add one above, or reset the list.' })));
      return;
    }
    world.replaceChildren(...worldZones.map((entry) => {
      const r = row(instant, entry.zone, local.zone);
      const name = [el('span', { class: 'tc-zone-name', text: entry.label })];
      if (entry.label === 'Local') name.push(el('span', { class: 'tc-zone-sub', text: entry.zone.name }));
      return el('tr', {},
        el('th', { scope: 'row' }, ...name),
        el('td', { class: 'mono' }, el('span', { class: 'tc-date', text: r.date }), ' ', el('span', { class: 'tc-time', text: r.time })),
        el('td', { class: 'mono', text: r.offset }),
        el('td', { class: 'mono', text: entry.label === 'Local' ? 'you' : r.difference }),
        el('td', {}, badge(r.daypart, `${r.weekday} · ${DAYPART_LABELS[r.daypart]}`)),
        el('td', { class: 'cell-action' }, el('button', { type: 'button', class: 'btn btn-quiet tc-remove', 'aria-label': `Remove ${entry.label}`, data: { remove: entry.label }, text: 'Remove' })));
    }));
  }

  function render() {
    for (const button of quickButtons) button.disabled = !instant;
    if (!instant) {
      for (const cell of cells.values()) cell.textContent = DASH;
      renderWorld();
      return;
    }
    const d = describe(instant, chosen.zone, nowInstant());
    for (const [key, pick] of RESULTS) cells.get(key).textContent = pick(d);
    renderWorld();
  }

  // writeText puts the moment in the text field, in the unit it is read in.
  function writeText() {
    let unit = unitSelect.value;
    if (unit === 'auto' && Math.abs(instant.sec) >= 100_000_000_000) {
      // Too big for the guess to read as seconds.
      unitSelect.value = 's';
      unit = 's';
    }
    input.value = formatEpoch(instant, unit === 'auto' ? 's' : unit);
  }

  const writeDate = () => { dateTime.value = dateTimeValue(localWall(instant, chosen.zone)); };

  // apply takes a new moment, from the text field, the date field or a
  // button, and brings everything else in line with it.
  function apply(next, from) {
    instant = next;
    if (from !== 'text') writeText();
    if (from !== 'date') writeDate();
    render();
  }

  function showFailure(err) {
    instant = null;
    // The field that was not typed in still shows the moment from before:
    // next to dashes and an error it would look like a valid answer.
    if (source === 'text') dateTime.value = '';
    else input.value = '';
    render();
    lu.setStatus(status, lu.errorText(err), 'error');
  }

  // --- Reading the fields ---

  function describeParsed(parsed) {
    if (parsed.kind === 'epoch') {
      const unit = UNITS.find((entry) => entry.id === parsed.unit).label.toLowerCase();
      return `Read as Unix ${unit}${unitSelect.value === 'auto' ? ' (detected from its length)' : ''}.`;
    }
    const spelling = parsed.kind === 'rfc2822' ? 'an RFC 2822 date' : 'an ISO 8601 or RFC 3339 date';
    if (parsed.hasOffset) return `Read as ${spelling} at ${offsetLabel(parsed.offsetSeconds)}.`;
    return `Read as ${spelling} without an offset, so in ${chosen.label === 'Local' ? `your local zone (${chosen.zone.name})` : chosen.label}.`;
  }

  function readText() {
    source = 'text';
    if (input.value.trim() === '') {
      instant = null;
      dateTime.value = '';
      render();
      lu.setStatus(status, '');
      return;
    }
    try {
      const parsed = parse(input.value, { unit: unitSelect.value, zone: chosen.zone });
      lu.setStatus(status, describeParsed(parsed), 'ok');
      apply(parsed.instant, 'text');
    } catch (err) {
      showFailure(err);
    }
  }

  function readDate() {
    const m = DATE_TIME.exec(dateTime.value);
    if (!m) return; // the field is not complete yet
    source = 'date';
    try {
      if (Number(m[1]) > 9999) throw new TimestampError(MESSAGES.range);
      const next = fromLocal(chosen.zone, {
        year: Number(m[1]), month: Number(m[2]), day: Number(m[3]), hour: Number(m[4]), minute: Number(m[5]), second: Number(m[6] ?? 0),
        nsec: Number(`${m[7] ?? ''}000`.slice(0, 3)) * 1_000_000,
      });
      lu.setStatus(status, '');
      apply(next, 'date');
    } catch (err) {
      showFailure(err);
    }
  }

  // --- The time zone ---

  function markPresets() {
    for (const button of presets) button.setAttribute('aria-pressed', String(button.dataset.zone === chosen.label));
  }

  function chooseZone(report) {
    let next;
    try {
      next = resolve(zoneInput.value);
    } catch (err) {
      if (report) lu.setStatus(zoneStatus, lu.errorText(err), 'error');
      return;
    }
    lu.setStatus(zoneStatus, '');
    chosen = next;
    markPresets();
    if (source === 'date') readDate();
    else readText();
  }

  // --- The world clock ---

  function addZone() {
    let entry;
    try {
      entry = resolve(addInput.value);
    } catch (err) {
      lu.setStatus(worldStatus, lu.errorText(err), 'error');
      return;
    }
    if (worldZones.some((other) => other.label === entry.label)) {
      lu.setStatus(worldStatus, `${entry.label} is already in the list.`, 'warn');
      return;
    }
    worldZones = [...worldZones, entry];
    addInput.value = '';
    lu.setStatus(worldStatus, `Added ${entry.label}.`, 'ok');
    renderWorld();
  }

  // --- Wiring ---

  const shifts = {
    '-1d': () => addDays(instant, chosen.zone, -1),
    '-1h': () => addSeconds(instant, -3600),
    '+1h': () => addSeconds(instant, 3600),
    '+1d': () => addDays(instant, chosen.zone, 1),
    '+7d': () => addDays(instant, chosen.zone, 7),
    day: () => startOfDay(instant, chosen.zone),
    month: () => startOfMonth(instant, chosen.zone),
  };

  for (const button of quickButtons) {
    button.addEventListener('click', () => {
      if (!instant) return;
      try {
        lu.setStatus(status, '');
        apply(shifts[button.dataset.shift](), 'shift');
      } catch (err) {
        showFailure(err);
      }
    });
  }
  for (const button of presets) {
    button.addEventListener('click', () => {
      zoneInput.value = button.dataset.zone;
      chooseZone(true);
    });
  }
  pauseButton.addEventListener('click', () => setPaused(!paused));
  useNow.addEventListener('click', () => {
    const at = nowInstant();
    unitSelect.value = 'auto';
    input.value = String(at.sec);
    readText();
  });
  input.addEventListener('input', readText);
  unitSelect.addEventListener('change', readText);
  dateTime.addEventListener('input', readDate);
  zoneInput.addEventListener('input', () => chooseZone(false));
  zoneInput.addEventListener('change', () => chooseZone(true));
  addButton.addEventListener('click', addZone);
  addInput.addEventListener('keydown', (event) => {
    if (event.key !== 'Enter') return;
    event.preventDefault();
    addZone();
  });
  resetButton.addEventListener('click', () => {
    worldZones = DEFAULT_ZONES.map(resolve);
    lu.setStatus(worldStatus, 'The list is back to its default zones.', 'ok');
    renderWorld();
  });
  world.addEventListener('click', (event) => {
    const button = event.target.closest?.('[data-remove]');
    if (!button) return;
    worldZones = worldZones.filter((entry) => entry.label !== button.dataset.remove);
    lu.setStatus(worldStatus, `Removed ${button.dataset.remove}.`, 'ok');
    renderWorld();
  });

  markPresets();
  tick();
  setInterval(tick, TICK_MS);
  useNow.click();
}

export const mcp = {
  convert: ({ input, unit = 'auto', zone = 'UTC', zones = [] } = {}) => {
    if (typeof input !== 'string' || !input.trim()) throw new Error('input is required');
    const refZone = zone ? makeZone(zone) : UTC;
    const parsed = parse(input, { unit: unit || 'auto', zone: refZone });
    const nowMs = Date.now();
    const now = { sec: Math.floor(nowMs / 1000), nsec: (nowMs % 1000) * 1e6 };
    const out = {
      description: describe(parsed.instant, refZone, now),
      epoch_s: formatEpoch(parsed.instant, 's'),
      epoch_ms: formatEpoch(parsed.instant, 'ms'),
      relative: relative(parsed.instant, now),
      parsed,
    };
    if (Array.isArray(zones) && zones.length) out.zones = zones.map((z) => row(parsed.instant, makeZone(z), refZone));
    return out;
  },
  now: ({ zone = 'UTC', zones = [] } = {}) => {
    const refZone = zone ? makeZone(zone) : UTC;
    const nowMs = Date.now();
    const at = { sec: Math.floor(nowMs / 1000), nsec: (nowMs % 1000) * 1e6 };
    const out = {
      description: describe(at, refZone, at),
      epoch_s: formatEpoch(at, 's'),
      epoch_ms: formatEpoch(at, 'ms'),
      relative: relative(at, at),
    };
    if (Array.isArray(zones) && zones.length) out.zones = zones.map((z) => row(at, makeZone(z), refZone));
    return out;
  },
};
