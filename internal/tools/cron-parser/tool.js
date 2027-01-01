// Cron Expression and Crontab Validator.
//
// This is the browser twin of the Go package pkg/tools/crontool: the same
// reading of cron expressions and crontab files, the same diagnosis of the
// field and value that are wrong, the same plain English and the same next
// runs. The tests hold the two to each other.

export const MINUTE = 0;
export const HOUR = 1;
export const DAY_OF_MONTH = 2;
export const MONTH = 3;
export const DAY_OF_WEEK = 4;

const SPECS = [
  { name: 'minute', min: 0, max: 59, names: null },
  { name: 'hour', min: 0, max: 23, names: null },
  { name: 'day of month', min: 1, max: 31, names: null },
  { name: 'month', min: 1, max: 12, names: ['JAN', 'FEB', 'MAR', 'APR', 'MAY', 'JUN', 'JUL', 'AUG', 'SEP', 'OCT', 'NOV', 'DEC'] },
  { name: 'day of week', min: 0, max: 7, names: ['SUN', 'MON', 'TUE', 'WED', 'THU', 'FRI', 'SAT'] },
];

const MONTH_NAMES = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December'];
const WEEKDAY_NAMES = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday'];

const MACROS = {
  '@yearly': '0 0 1 1 *',
  '@annually': '0 0 1 1 *',
  '@monthly': '0 0 1 * *',
  '@weekly': '0 0 * * 0',
  '@daily': '0 0 * * *',
  '@midnight': '0 0 * * *',
  '@hourly': '0 * * * *',
};

export const MACRO_NAMES = ['@yearly', '@annually', '@monthly', '@weekly', '@daily', '@midnight', '@hourly'];

export const MAX_DAYS = 36600;

export function expand(macro) {
  const key = macro.toLowerCase();
  return Object.hasOwn(MACROS, key) ? MACROS[key] : null;
}

// fail throws an error that says which field (0 to 4, or -1 for the whole
// expression) is wrong.
function fail(index, message) {
  const err = new Error(message);
  err.index = index;
  throw err;
}

const failField = (index, message) => fail(index, `${SPECS[index].name}: ${message}`);

const isDigits = (s) => s !== '' && !/[^0-9]/.test(s);
const asciiUpper = (s) => s.replace(/[a-z]/g, (c) => String.fromCharCode(c.charCodeAt(0) - 32));

function isQuartz(item) {
  if (/[?#]/.test(item) || item === 'L' || item === 'LW') return true;
  return item.length > 1 && (item.endsWith('L') || item.endsWith('W')) && isDigits(item.slice(0, -1));
}

function rangeHelp(index) {
  if (index === MONTH) return '1-12 or JAN-DEC';
  if (index === DAY_OF_WEEK) return '0-7 (0 and 7 are both Sunday) or SUN-SAT';
  return `${SPECS[index].min}-${SPECS[index].max}`;
}

function parseValue(index, token) {
  const spec = SPECS[index];
  if (isDigits(token)) {
    if (token.length > 6) failField(index, `${token} is out of range: use ${rangeHelp(index)}`);
    const n = Number(token);
    if (n < spec.min || n > spec.max) failField(index, `${token} is out of range: use ${rangeHelp(index)}`);
    return n;
  }
  if (spec.names) {
    const i = spec.names.indexOf(asciiUpper(token));
    if (i >= 0) return i + spec.min;
    if (index === MONTH) failField(index, `"${token}" is not a month name or number (use JAN, FEB ... DEC or 1-12)`);
    failField(index, `"${token}" is not a weekday name or number (use SUN, MON, TUE, WED, THU, FRI, SAT or 0-7)`);
  }
  return failField(index, `"${token}" is not a number (use ${rangeHelp(index)})`);
}

const sizeOf = (spec) => (spec.max === 7 ? 7 : spec.max - spec.min + 1);

const PLURALS = ['minutes', 'hours', 'days of the month', 'months', 'days of the week'];
const EVERY = ['every minute', 'every hour', 'every day of the month', 'every month', 'every day of the week'];

function valueName(index, v) {
  if (index === MONTH) return MONTH_NAMES[v - 1];
  if (index === DAY_OF_WEEK) return WEEKDAY_NAMES[v];
  return String(v);
}

function joinAnd(items) {
  if (items.length === 1) return items[0];
  return `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`;
}

// valueList writes values as a list in which runs of three or more in a row
// are collapsed.
function valueList(index, values) {
  let display = [...values];
  if (index === DAY_OF_WEEK) display = display.map((v) => (v === 0 ? 7 : v)).sort((a, b) => a - b);
  const name = (v) => (index === DAY_OF_WEEK ? WEEKDAY_NAMES[v % 7] : valueName(index, v));
  const items = [];
  for (let i = 0; i < display.length;) {
    let j = i;
    while (j + 1 < display.length && display[j + 1] === display[j] + 1) j++;
    if (j - i >= 2) items.push(`${name(display[i])} through ${name(display[j])}`);
    else for (let k = i; k <= j; k++) items.push(name(display[k]));
    i = j + 1;
  }
  return joinAnd(items);
}

function label(index, f) {
  if (f.any) return EVERY[index];
  if (f.step > 1 && f.values.length > 1) return `every ${f.step} ${PLURALS[index]}`;
  return valueList(index, f.values);
}

function parseField(index, raw) {
  const spec = SPECS[index];
  const f = { name: spec.name, raw, values: [], star: raw.startsWith('*'), any: false, step: 0, label: '' };
  const allowed = new Array(spec.max + 1).fill(false);
  for (const item of raw.split(',')) {
    if (item === '') failField(index, `the list "${raw}" has an empty item`);
    if (isQuartz(item)) failField(index, `"${item}" uses Quartz syntax (?, L, W, #), which standard cron does not support`);
    const slash = item.indexOf('/');
    const hasStep = slash >= 0;
    const rangePart = hasStep ? item.slice(0, slash) : item;
    const stepPart = hasStep ? item.slice(slash + 1) : '';
    let step = 1;
    if (hasStep) {
      if (stepPart === '') failField(index, `the step is missing after the / in "${item}"`);
      if (!isDigits(stepPart)) failField(index, `the step "${stepPart}" is not a number`);
      if (stepPart.length > 6) failField(index, `the step /${stepPart} is too large`);
      step = Number(stepPart);
      if (step === 0) failField(index, 'the step /0 is not allowed: a step must be 1 or more');
    }
    let lo = spec.min;
    let hi = spec.max;
    if (rangePart === '*') {
      // the whole range
    } else if (rangePart.includes('-')) {
      const dash = rangePart.indexOf('-');
      const from = rangePart.slice(0, dash);
      const to = rangePart.slice(dash + 1);
      if (from === '' || to === '' || to.includes('-')) failField(index, `the range "${rangePart}" is incomplete: write it as start-end`);
      lo = parseValue(index, from);
      hi = parseValue(index, to);
      if (lo > hi) failField(index, `the range ${rangePart} runs backwards: the start must not be greater than the end`);
    } else {
      const v = parseValue(index, rangePart);
      lo = v;
      hi = hasStep ? spec.max : v;
    }
    for (let v = lo; v <= hi; v += step) allowed[v] = true;
  }
  if (index === DAY_OF_WEEK && allowed[7]) {
    allowed[0] = true;
    allowed[7] = false;
  }
  allowed.forEach((ok, v) => {
    if (ok) f.values.push(v);
  });
  f.any = f.values.length === sizeOf(spec);
  if (raw.startsWith('*/') && isDigits(raw.slice(2))) f.step = Number(raw.slice(2));
  f.label = label(index, f);
  return f;
}

const tokens = (s) => s.split(/[ \t\n\r]+/).filter((token) => token !== '');

// parse reads a cron expression: five fields, or a macro such as @daily.
export function parse(input) {
  let parts = tokens(input);
  if (parts.length === 0) fail(-1, 'enter a cron expression such as */15 9-17 * * 1-5, or a macro like @daily');
  const s = { input: parts.join(' '), macro: '', expression: '', fields: [] };
  if (parts[0].startsWith('@')) {
    if (parts.length > 1) fail(-1, `the macro ${parts[0]} stands alone: it takes no other fields`);
    if (parts[0].toLowerCase() === '@reboot') fail(-1, '@reboot runs once when the system starts, so it has no schedule of times');
    const expanded = expand(parts[0]);
    if (expanded === null) fail(-1, `unknown macro "${parts[0]}": use @yearly, @annually, @monthly, @weekly, @daily, @midnight or @hourly`);
    s.macro = parts[0].toLowerCase();
    parts = tokens(expanded);
  }
  if (parts.length !== 5) {
    const extra = parts.length > 5 ? '; a seconds or year field belongs to Quartz and other schedulers, not to standard cron' : '';
    fail(-1, `a cron expression has 5 fields (minute hour day-of-month month day-of-week), found ${parts.length}${extra}`);
  }
  s.expression = parts.join(' ');
  s.fields = parts.map((token, i) => parseField(i, token));
  return s;
}

// --- Describing -----------------------------------------------------------------

const pad2 = (n) => String(n).padStart(2, '0');

function contiguous(values) {
  if (values.length < 2) return false;
  for (let i = 1; i < values.length; i++) if (values[i] !== values[i - 1] + 1) return false;
  return true;
}

function timeClause(s) {
  const m = s.fields[MINUTE];
  const h = s.fields[HOUR];
  const mStep = m.step > 1 && m.values.length > 1;
  const hStep = h.step > 1 && h.values.length > 1;
  const mList = () => valueList(MINUTE, m.values);
  if (m.any && h.any) return 'Every minute';
  if (h.any) {
    if (mStep) return `Every ${m.step} minutes`;
    if (m.values.length === 1 && m.values[0] === 0) return 'At the start of every hour';
    if (m.values.length === 1) return `At minute ${m.values[0]} of every hour`;
    return `At minutes ${mList()} of every hour`;
  }
  if (m.values.length === 1) {
    const minute = m.values[0];
    if (hStep && minute === 0) return `At the start of every ${h.step} hours`;
    if (hStep) return `At minute ${minute} of every ${h.step} hours`;
    if (h.values.length <= 6) return `At ${joinAnd(h.values.map((hour) => `${pad2(hour)}:${pad2(minute)}`))}`;
    return `At minute ${minute}, during hours ${valueList(HOUR, h.values)}`;
  }
  let first;
  if (m.any) first = 'Every minute';
  else if (mStep) first = `Every ${m.step} minutes`;
  else first = `At minutes ${mList()}`;
  if (h.values.length === 1) return `${first}, between ${pad2(h.values[0])}:00 and ${pad2(h.values[0])}:59`;
  if (contiguous(h.values)) return `${first}, between ${pad2(h.values[0])}:00 and ${pad2(h.values[h.values.length - 1])}:59`;
  if (hStep) return `${first}, of every ${h.step} hours`;
  return `${first}, during hours ${valueList(HOUR, h.values)}`;
}

function dayClause(s) {
  const dom = s.fields[DAY_OF_MONTH];
  const dow = s.fields[DAY_OF_WEEK];
  const domText = () => {
    if (dom.step > 1 && dom.values.length > 1) return `every ${dom.step} days of the month`;
    if (dom.values.length === 1) return `day ${dom.values[0]} of the month`;
    return `days ${valueList(DAY_OF_MONTH, dom.values)} of the month`;
  };
  if (dom.any && dow.any) return '';
  if (dow.any) return `on ${domText()}`;
  if (dom.any) return `on ${valueList(DAY_OF_WEEK, dow.values)}`;
  const joiner = dom.star || dow.star ? ' and on ' : ' or on ';
  return `on ${domText()}${joiner}${valueList(DAY_OF_WEEK, dow.values)}`;
}

// describe explains the schedule in a sentence.
export function describe(s) {
  let text = timeClause(s);
  const day = dayClause(s);
  if (day !== '') text += `, ${day}`;
  const month = s.fields[MONTH];
  if (!month.any) text += `, in ${valueList(MONTH, month.values)}`;
  return text;
}

// --- Next runs ------------------------------------------------------------------

function dayMatches(s, dayOfMonth, weekday) {
  const dom = s.fields[DAY_OF_MONTH];
  const dow = s.fields[DAY_OF_WEEK];
  const inDom = dom.values.includes(dayOfMonth);
  const inDow = dow.values.includes(weekday);
  if (dom.star || dow.star) return inDom && inDow;
  return inDom || inDow;
}

// The two ways to read the wall clock: in UTC, or in the time zone of the
// browser.
const ZONES = {
  utc: {
    parts: (d) => [d.getUTCFullYear(), d.getUTCMonth(), d.getUTCDate(), d.getUTCHours(), d.getUTCMinutes()],
    weekday: (d) => d.getUTCDay(),
    make: (y, mo, d, h, m) => new Date(Date.UTC(y, mo, d, h, m)),
  },
  local: {
    parts: (d) => [d.getFullYear(), d.getMonth(), d.getDate(), d.getHours(), d.getMinutes()],
    weekday: (d) => d.getDay(),
    make: (y, mo, d, h, m) => new Date(y, mo, d, h, m),
  },
};

// next lists the next count times, as milliseconds since 1970, that the
// schedule runs after fromMs, with the schedule read in the zone ('utc' or
// 'local'). A time that does not exist in the zone does not run.
export function next(s, fromMs, count, zone = 'utc') {
  const z = ZONES[zone];
  const start = (Math.floor(fromMs / 60000) + 1) * 60000;
  const [year, month, day] = z.parts(new Date(start));
  const out = [];
  for (let i = 0; i <= MAX_DAYS && out.length < count; i++) {
    const noon = z.make(year, month, day + i, 12, 0);
    const [y, mo, d] = z.parts(noon);
    if (!s.fields[MONTH].values.includes(mo + 1) || !dayMatches(s, d, z.weekday(noon))) continue;
    for (const h of s.fields[HOUR].values) {
      for (const m of s.fields[MINUTE].values) {
        const at = z.make(y, mo, d, h, m);
        const [, , , gotH, gotM] = z.parts(at);
        if (gotH !== h || gotM !== m || at.getTime() < start) continue;
        if (out.length > 0 && at.getTime() <= out[out.length - 1]) continue;
        out.push(at.getTime());
        if (out.length === count) return out;
      }
    }
  }
  return out;
}

// --- Crontab files --------------------------------------------------------------

function isEnv(line) {
  const eq = line.indexOf('=');
  if (eq < 0) return false;
  const name = line.slice(0, eq).replace(/[ \t]+$/, '');
  if (name === '' || (name[0] >= '0' && name[0] <= '9')) return false;
  return !/[^A-Za-z0-9_]/.test(name);
}

function splitTokens(line, n) {
  const found = [];
  let rest = line;
  while (found.length < n) {
    rest = rest.replace(/^[ \t]+/, '');
    if (rest === '') break;
    const end = rest.search(/[ \t]/);
    const stop = end < 0 ? rest.length : end;
    found.push(rest.slice(0, stop));
    rest = rest.slice(stop);
  }
  return [found, rest.replace(/^[ \t]+/, '')];
}

// parseCrontab reads a crontab file line by line.
export function parseCrontab(text) {
  return text.split('\n').map((rawLine, i) => {
    const raw = rawLine.endsWith('\r') ? rawLine.slice(0, -1) : rawLine;
    const line = { number: i + 1, kind: '', expression: '', command: '', description: '', error: '', index: -1, text: raw };
    const trimmed = raw.replace(/^[ \t]+|[ \t]+$/g, '');
    if (trimmed === '') line.kind = 'blank';
    else if (trimmed[0] === '#') line.kind = 'comment';
    else if (isEnv(trimmed)) line.kind = 'env';
    else {
      line.kind = 'job';
      const [found, command] = splitTokens(trimmed, trimmed[0] === '@' ? 1 : 5);
      line.expression = found.join(' ');
      line.command = command;
      try {
        const schedule = parse(line.expression);
        if (command === '') {
          line.kind = 'error';
          line.error = 'the schedule has no command after it';
        } else {
          line.description = describe(schedule);
        }
      } catch (err) {
        line.kind = 'error';
        line.error = err.message;
        line.index = typeof err.index === 'number' ? err.index : -1;
      }
    }
    return line;
  });
}

export const PRESETS = [
  { key: 'minute', label: 'Every minute', expression: '* * * * *' },
  { key: 'five', label: 'Every 5 minutes', expression: '*/5 * * * *' },
  { key: 'quarter', label: 'Every 15 minutes', expression: '*/15 * * * *' },
  { key: 'hourly', label: 'Hourly', expression: '@hourly' },
  { key: 'daily', label: 'Daily at midnight', expression: '@daily' },
  { key: 'weekdays', label: 'Weekdays at 9:00', expression: '0 9 * * 1-5' },
  { key: 'office', label: 'Every 30 minutes in office hours', expression: '*/30 9-17 * * MON-FRI' },
  { key: 'weekly', label: 'Weekly on Sunday', expression: '@weekly' },
  { key: 'monthly', label: 'Monthly on the 1st', expression: '@monthly' },
  { key: 'yearly', label: 'Yearly on 1 January', expression: '@yearly' },
];

// --- The page ---------------------------------------------------------------------

const FIELD_KEYS = ['minute', 'hour', 'dom', 'month', 'dow'];
const WEEKDAY_SHORT = ['Sun', 'Mon', 'Tue', 'Wed', 'Thu', 'Fri', 'Sat'];

const CRONTAB_SAMPLE = [
  '# Example crontab',
  'MAILTO=admin@example.com',
  '*/15 * * * * /usr/local/bin/sync --quiet',
  '0 2 * * 1-5 /opt/backup/run.sh > /dev/null 2>&1',
  '@daily /usr/local/bin/rotate-logs',
  '60 * * * * /bin/broken',
  '0 0 * * FUNDAY /bin/typo',
].join('\n');

const pad = (n) => String(n).padStart(2, '0');

export function formatUTC(ms) {
  const d = new Date(ms);
  return `${WEEKDAY_SHORT[d.getUTCDay()]} ${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())} ${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`;
}

export function formatLocal(ms) {
  const d = new Date(ms);
  const offset = -d.getTimezoneOffset();
  const sign = offset < 0 ? '-' : '+';
  const abs = Math.abs(offset);
  return `${WEEKDAY_SHORT[d.getDay()]} ${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())} ${pad(d.getHours())}:${pad(d.getMinutes())} (UTC${sign}${pad(Math.floor(abs / 60))}:${pad(abs % 60)})`;
}

// parseStart reads the time to start from, written 2027-01-01 10:00 in UTC.
export function parseStart(text) {
  const match = /^(\d{4})-(\d{2})-(\d{2})[ T](\d{2}):(\d{2})$/.exec(text.trim());
  if (!match) throw new Error('write the start as 2027-01-01 10:00, in UTC');
  const [y, mo, d, h, m] = match.slice(1).map(Number);
  const at = new Date(Date.UTC(y, mo - 1, d, h, m));
  if (at.getUTCFullYear() !== y || at.getUTCMonth() !== mo - 1 || at.getUTCDate() !== d || at.getUTCHours() !== h || at.getUTCMinutes() !== m) {
    throw new Error('that date or time does not exist');
  }
  return at.getTime();
}

export function init(lu) {
  const { $, el } = lu;

  const exprInput = $('#cr-expr');
  const verdict = $('#cr-verdict');
  const status = $('#cr-status');
  const description = $('#cr-description');
  const fieldInputs = FIELD_KEYS.map((key) => $(`#cr-f-${key}`));
  const meanings = FIELD_KEYS.map((key) => $(`#cr-m-${key}`));
  const zoneSelect = $('#cr-zone');
  const startInput = $('#cr-from');
  const runsBody = $('#cr-runs-body');
  const runsWrap = runsBody.closest('.table-wrap');
  const runsNote = $('#cr-runs-note');
  const copyRuns = $('#cr-copy-runs');
  const crontabInput = $('#cr-crontab');
  const crontabBody = $('#cr-cron-body');
  const crontabWrap = crontabBody.closest('.table-wrap');
  const crontabSummary = $('#cr-cron-summary');

  const localName = (() => {
    try {
      return Intl.DateTimeFormat().resolvedOptions().timeZone || 'local time';
    } catch {
      return 'local time';
    }
  })();
  zoneSelect.options[1].textContent = `My time zone (${localName})`;

  let schedule = null;
  let runs = [];

  const setVerdict = (state, text) => {
    verdict.dataset.state = state;
    verdict.textContent = text;
  };

  const clearFlags = () => {
    for (const input of [exprInput, ...fieldInputs]) input.removeAttribute('aria-invalid');
  };

  const renderFields = () => {
    fieldInputs.forEach((input, i) => {
      if (schedule && input !== document.activeElement) input.value = schedule.fields[i].raw;
      meanings[i].textContent = schedule ? schedule.fields[i].label : '';
    });
  };

  const renderRuns = () => {
    runsBody.replaceChildren();
    runsWrap.hidden = true;
    runsNote.textContent = '';
    runs = [];
    copyRuns.disabled = true;
    if (!schedule) return;
    let from;
    try {
      from = startInput.value.trim() === '' ? Date.now() : parseStart(startInput.value);
      startInput.removeAttribute('aria-invalid');
    } catch (err) {
      startInput.setAttribute('aria-invalid', 'true');
      runsNote.textContent = lu.errorText(err);
      return;
    }
    runs = next(schedule, from, 10, zoneSelect.value);
    if (runs.length === 0) {
      runsNote.textContent = 'This schedule does not run in the next 100 years: no day matches the day of the month and the month together.';
      return;
    }
    runsBody.replaceChildren(...runs.map((at, i) => el('tr', {},
      el('td', { text: String(i + 1) }),
      el('td', { class: 'mono', text: formatUTC(at) }),
      el('td', { class: 'mono', text: formatLocal(at) }),
    )));
    runsWrap.hidden = false;
    copyRuns.disabled = false;
    runsNote.textContent = `Read in ${zoneSelect.value === 'utc' ? 'UTC' : localName}. Times in the other columns are the same moments.`;
  };

  const show = (result, fieldIndex) => {
    clearFlags();
    if (result.error) {
      schedule = null;
      setVerdict('error', 'Invalid');
      description.textContent = '';
      lu.setStatus(status, lu.errorText(result.error), 'error');
      if (fieldIndex >= 0 && fieldIndex <= 4) fieldInputs[fieldIndex].setAttribute('aria-invalid', 'true');
      else exprInput.setAttribute('aria-invalid', 'true');
      meanings.forEach((m) => {
        m.textContent = '';
      });
      renderRuns();
      return;
    }
    schedule = result.schedule;
    setVerdict('ok', schedule.macro ? `Valid schedule (${schedule.macro})` : 'Valid schedule');
    description.textContent = describe(schedule);
    lu.setStatus(status);
    renderFields();
    renderRuns();
  };

  const readExpression = () => {
    if (exprInput.value.trim() === '') {
      schedule = null;
      clearFlags();
      setVerdict('empty', 'Empty');
      description.textContent = '';
      lu.setStatus(status);
      fieldInputs.forEach((input) => {
        input.value = '';
      });
      meanings.forEach((m) => {
        m.textContent = '';
      });
      renderRuns();
      return;
    }
    try {
      show({ schedule: parse(exprInput.value) });
    } catch (err) {
      // Show the fields as written, so that the one that is wrong can be seen.
      const written = tokens(exprInput.value);
      if (written.length === 5) fieldInputs.forEach((input, i) => {
        input.value = written[i];
      });
      show({ error: err }, err.index ?? -1);
    }
  };

  // A field edit rewrites the expression from the five fields.
  const readFields = () => {
    const text = fieldInputs.map((input) => input.value.trim() || '*').join(' ');
    exprInput.value = text;
    try {
      show({ schedule: parse(text) });
    } catch (err) {
      show({ error: err }, err.index ?? -1);
    }
  };

  exprInput.addEventListener('input', readExpression);
  for (const input of fieldInputs) input.addEventListener('input', readFields);
  zoneSelect.addEventListener('change', renderRuns);
  startInput.addEventListener('input', renderRuns);
  $('#cr-now').addEventListener('click', () => {
    const d = new Date();
    startInput.value = `${d.getUTCFullYear()}-${pad(d.getUTCMonth() + 1)}-${pad(d.getUTCDate())} ${pad(d.getUTCHours())}:${pad(d.getUTCMinutes())}`;
    renderRuns();
  });
  $('#cr-clear').addEventListener('click', () => {
    exprInput.value = '';
    readExpression();
    exprInput.focus();
  });
  for (const button of lu.$$('[data-preset]')) {
    button.addEventListener('click', () => {
      exprInput.value = PRESETS.find((p) => p.key === button.dataset.preset).expression;
      readExpression();
    });
  }
  copyRuns.addEventListener('click', (event) => {
    lu.copyText(runs.map((at) => new Date(at).toISOString()).join('\n'), event.currentTarget);
  });

  // --- Crontab file ---
  const renderCrontab = () => {
    if (crontabInput.value.trim() === '') {
      crontabBody.replaceChildren();
      crontabWrap.hidden = true;
      crontabSummary.textContent = '';
      return;
    }
    const lines = parseCrontab(crontabInput.value);
    const shown = lines.filter((line) => line.kind !== 'blank');
    const jobs = lines.filter((line) => line.kind === 'job').length;
    const errors = lines.filter((line) => line.kind === 'error').length;
    crontabBody.replaceChildren(...shown.map((line) => {
      let result = '';
      let state = line.kind;
      if (line.kind === 'job') result = line.description;
      else if (line.kind === 'error') result = line.error;
      else if (line.kind === 'env') result = 'Environment variable';
      else result = 'Comment';
      if (line.kind === 'comment' || line.kind === 'env') state = 'note';
      return el('tr', { data: { kind: line.kind } },
        el('td', { text: String(line.number) }),
        el('td', { class: 'cr-state', data: { state }, text: { job: 'Valid', error: 'Error', note: 'Ignored' }[state] }),
        el('td', { class: 'mono', text: line.kind === 'comment' || line.kind === 'env' ? line.text.trim() : line.expression }),
        el('td', { text: result }),
        el('td', { class: 'mono', text: line.command }),
      );
    }));
    crontabWrap.hidden = false;
    crontabSummary.textContent = errors === 0 ? `${jobs} ${jobs === 1 ? 'job' : 'jobs'}, no errors.` : `${jobs} valid ${jobs === 1 ? 'job' : 'jobs'} and ${errors} ${errors === 1 ? 'error' : 'errors'}.`;
  };
  crontabInput.addEventListener('input', renderCrontab);
  $('#cr-cron-sample').addEventListener('click', () => {
    crontabInput.value = CRONTAB_SAMPLE;
    renderCrontab();
  });
  $('#cr-cron-clear').addEventListener('click', () => {
    crontabInput.value = '';
    renderCrontab();
    crontabInput.focus();
  });

  lu.bindTabs($('.tab-group'));
  readExpression();
  renderCrontab();
}

export const mcp = {
  parse: ({ expression, count = 10, zone = 'utc', from = '' } = {}) => {
    if (typeof expression !== 'string' || !expression.trim()) throw new Error('expression is required');
    const sched = parse(expression);
    const startMs = from ? Date.parse(from) : Date.now();
    if (Number.isNaN(startMs)) throw new Error('invalid from timestamp');
    const n = Math.min(Math.max(Number(count) || 10, 1), 100);
    const z = String(zone || 'utc').toLowerCase() === 'local' ? 'local' : 'utc';
    const runs = next(sched, startMs, n, z).map((ms) => new Date(ms).toISOString());
    const out = { expression, description: describe(sched), zone: z, next_runs: runs };
    const expanded = expand(expression.trim());
    if (expanded) out.expanded = expanded;
    return out;
  },
  parse_crontab: ({ text = '' } = {}) => ({ lines: parseCrontab(String(text)) }),
};
