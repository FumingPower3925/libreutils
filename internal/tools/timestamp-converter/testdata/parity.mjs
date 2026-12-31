// Test harness: runs cases from standard input through ../tool.js and prints
// what the script made of each. Started by tool_test.go under Node.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const attempt = (work) => {
  try {
    return { ok: work() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const zones = new Map();
const zoneOf = (name) => {
  if (!zones.has(name)) zones.set(name, tool.makeZone(name));
  return zones.get(name);
};

const input = JSON.parse(readFileSync(0, 'utf8'));

const parsed = input.parse.map(({ input: text, unit, zone }) => attempt(() => tool.parse(text, { unit, zone: zoneOf(zone) })));
const detected = input.digits.map((digits) => tool.detectUnit(digits));
const described = input.describe.map(({ at, zone, now }) => attempt(() => tool.describe(at, zoneOf(zone), now)));
const rows = input.rows.map(({ at, zone, reference }) => attempt(() => tool.row(at, zoneOf(zone), zoneOf(reference))));
const locals = input.local.map(({ zone, wall }) => attempt(() => tool.fromLocal(zoneOf(zone), wall)));
const shifts = input.shift.map(({ at, zone, op, days }) => attempt(() => {
  const z = zoneOf(zone);
  if (op === 'days') return tool.addDays(at, z, days);
  if (op === 'day') return tool.startOfDay(at, z);
  return tool.startOfMonth(at, z);
}));
const epochs = input.epoch.map(({ at, unit }) => tool.formatEpoch(at, unit));
const relatives = input.relative.map(({ at, now }) => tool.relative(at, now));
const offsets = input.offsets.map(({ offset, reference }) => ({ label: tool.offsetLabel(offset), difference: tool.offsetDifference(offset, reference) }));
const dayparts = input.dayparts.map(({ weekday, hour }) => tool.daypart(weekday, hour));
const names = input.names.map((name) => attempt(() => tool.makeZone(name).name));

globalThis.process.stdout.write(JSON.stringify({
  units: tool.UNITS,
  defaultZones: tool.DEFAULT_ZONES,
  presetZones: tool.PRESET_ZONES,
  bounds: [tool.MIN_SECONDS, tool.MAX_SECONDS],
  messages: tool.MESSAGES,
  parsed, detected, described, rows, locals, shifts, epochs, relatives, offsets, dayparts, names,
}));
