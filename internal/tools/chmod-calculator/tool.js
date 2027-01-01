// Chmod Permissions Calculator.
//
// This is the browser twin of the Go package pkg/tools/chmodtool: the same
// reading and writing of octal and symbolic modes, the same text for the same
// mistakes, the same chmod commands and the same warnings. The tests hold the
// two to each other.

export const SETUID = 0o4000;
export const SETGID = 0o2000;
export const STICKY = 0o1000;
export const PERMS = 0o777;
export const ALL = 0o7777;
export const TYPES = '-dlcbps';

const trimSpace = (s) => s.replace(/^[ \t\n\r]+|[ \t\n\r]+$/g, '');

const pad = (n, width) => n.toString(8).padStart(width, '0');

// parseOctal reads a mode written as one to four octal digits.
export function parseOctal(raw) {
  const text = trimSpace(raw);
  if (text === '') throw new Error('enter an octal mode such as 755 or 4755');
  let mode = 0;
  const chars = Array.from(text);
  chars.forEach((ch, i) => {
    if (ch < '0' || ch > '7') throw new Error(`"${ch}" at position ${i + 1} is not an octal digit: use the digits 0 to 7`);
    mode = mode * 8 + Number(ch);
  });
  if (chars.length > 4) throw new Error(`"${text}" has ${chars.length} digits: a mode has 3 digits, or 4 when it sets special bits`);
  return mode;
}

export function octal(mode) {
  return pad(mode & ALL, (mode & ~PERMS & ALL) !== 0 ? 4 : 3);
}

export const octal4 = (mode) => pad(mode & ALL, 4);

export const umask = (mode) => pad(PERMS & ~(mode & PERMS), 3);

const SPECIALS = [SETUID, SETGID, STICKY];

// symbolic writes a mode in the form of ls -l.
export function symbolic(mode, kind = '') {
  let out = (kind === '' ? '-' : kind)[0];
  for (let i = 0; i < 3; i++) {
    const bits = (mode >> (6 - 3 * i)) & 7;
    const x = (bits & 1) !== 0;
    const special = (mode & SPECIALS[i]) !== 0;
    let exec = '-';
    if (special && x) exec = 'sst'[i];
    else if (special) exec = 'SST'[i];
    else if (x) exec = 'x';
    out += (bits & 4 ? 'r' : '-') + (bits & 2 ? 'w' : '-') + exec;
  }
  return out;
}

const SLOT_NAMES = ['owner read', 'owner write', 'owner execute', 'group read', 'group write', 'group execute', 'others read', 'others write', 'others execute'];
const SLOT_CHARS = ['r-', 'w-', 'xsS-', 'r-', 'w-', 'xsS-', 'r-', 'w-', 'xtT-'];

function slotHelp(chars) {
  const parts = Array.from(chars);
  if (parts.length === 2) return `${parts[0]} or ${parts[1]}`;
  return `${parts.slice(0, -1).join(', ')} or ${parts[parts.length - 1]}`;
}

// parseSymbolic reads nine permission characters, or ten with a file type in
// front, and returns the mode and the file type ('' if none was given).
export function parseSymbolic(raw) {
  const text = trimSpace(raw);
  const chars = Array.from(text);
  let kind = '';
  let offset = 0;
  if (chars.length === 10) {
    if (!TYPES.includes(chars[0])) {
      throw new Error(`the file type "${chars[0]}" at position 1 is not valid: use - (file), d (directory), l (link), c, b, p or s`);
    }
    kind = chars[0];
    offset = 1;
  } else if (chars.length !== 9) {
    throw new Error(`"${text}" has ${chars.length} characters: write 9 permission characters like rwxr-xr-x, or 10 with a file type in front like drwxr-xr-x`);
  }
  let mode = 0;
  for (let slot = 0; slot < 9; slot++) {
    const ch = chars[offset + slot];
    if (!SLOT_CHARS[slot].includes(ch)) {
      throw new Error(`"${ch}" at position ${offset + slot + 1} is not valid for ${SLOT_NAMES[slot]}: use ${slotHelp(SLOT_CHARS[slot])}`);
    }
    const bit = 1 << (8 - slot);
    if ('rwx'.includes(ch)) mode |= bit;
    else if ('sStT'.includes(ch)) {
      mode |= SPECIALS[Math.floor(slot / 3)];
      if (ch === 's' || ch === 't') mode |= bit;
    }
  }
  return [mode, kind];
}

function list(items, empty) {
  if (items.length === 0) return empty;
  if (items.length === 1) return items[0];
  return `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`;
}

export function describe(mode) {
  return ['Owner', 'Group', 'Public'].map((cls, i) => {
    const bits = (mode >> (6 - 3 * i)) & 7;
    const items = ['read', 'write', 'execute'].filter((_, j) => ((bits >> (2 - j)) & 1) !== 0);
    return { class: cls, text: list(items, 'no permissions') };
  });
}

export function specials(mode) {
  const out = [];
  if (mode & SETUID) out.push('Setuid');
  if (mode & SETGID) out.push('Setgid');
  if (mode & STICKY) out.push('Sticky');
  return out;
}

export function warnings(mode) {
  const out = [];
  const add = (code, level, message) => out.push({ code, level, message });
  if ((mode & PERMS) === PERMS && !(mode & STICKY)) {
    add('777', 'danger', 'Anyone on the system can read, change and run this. It is almost never needed: give only the access that is required.');
  } else if ((mode & 0o002) !== 0 && !(mode & STICKY)) {
    add('world-writable', 'danger', 'Every user on the system can modify this. Remove write access for others (chmod o-w) unless that is the point.');
  }
  if (mode & SETUID) {
    add('setuid', 'warn', "Setuid: the program runs with its owner's privileges whoever starts it, so a flaw in it can hand over that account, often root.");
  }
  if (mode & SETGID) {
    add('setgid', 'info', "Setgid: a program runs with its group's privileges; in a directory, new files take the directory's group.");
  }
  if ((mode & STICKY) && (mode & 0o002)) {
    add('sticky', 'info', "Sticky: in a shared directory, only a file's owner (or root) can delete or rename it, as in /tmp.");
  }
  const owner = (mode >> 6) & 7;
  const group = (mode >> 3) & 7;
  const others = mode & 7;
  if (((group & ~owner) | (others & ~owner)) !== 0) {
    add('owner-less', 'warn', 'Group or others have a permission the owner lacks. The owner can change the mode, so this is usually a mistake.');
  }
  if ((mode & PERMS) === 0) add('no-access', 'info', 'Nobody but root can read, change or run this.');
  return out;
}

// shellQuote writes a path so that a shell reads it as one word.
export function shellQuote(path) {
  if (path === '') return 'file';
  if (!/^[A-Za-z0-9_./+=,:@%-]+$/.test(path)) return `'${path.replaceAll("'", "'\\''")}'`;
  return path;
}

export function symbolicClauses(mode) {
  return Array.from('ugo', (cls, i) => {
    const bits = (mode >> (6 - 3 * i)) & 7;
    let letters = '';
    if (bits & 4) letters += 'r';
    if (bits & 2) letters += 'w';
    if (bits & 1) letters += 'x';
    if (mode & SPECIALS[i]) letters += 'sst'[i];
    return `${cls}=${letters}`;
  }).join(',');
}

export function commands(mode, path, recursive) {
  const flag = recursive ? '-R ' : '';
  let target = shellQuote(path);
  if (target.startsWith('-')) target = `-- ${target}`;
  return [
    { label: 'Octal', text: `chmod ${flag}${octal(mode)} ${target}` },
    { label: 'Symbolic', text: `chmod ${flag}${symbolicClauses(mode)} ${target}` },
  ];
}

export const PRESETS = [
  { key: 'ssh-key', octal: '600', kind: '-', description: 'Only the owner can read and write. SSH refuses a private key that others can read.' },
  { key: 'file', octal: '644', kind: '-', description: 'The owner reads and writes; everyone else reads. Documents, web pages and most config files.' },
  { key: 'private-dir', octal: '700', kind: 'd', description: 'Only the owner can list, enter or change it.' },
  { key: 'dir', octal: '755', kind: 'd', description: 'The owner has full access; everyone else can list, enter and run. The usual mode for directories, scripts and binaries.' },
  { key: 'shared-dir', octal: '2775', kind: 'd', description: 'The group can work in it, and new files take its group.' },
  { key: 'tmp', octal: '1777', kind: 'd', description: "Everyone can create files, but only a file's owner can delete it." },
  { key: 'setuid', octal: '4755', kind: '-', description: "Runs with its owner's privileges, as sudo and passwd do." },
  { key: 'open', octal: '777', kind: '-', description: 'Anyone can read, change and run it. Almost never the right answer.' },
];

// --- The page ---------------------------------------------------------------------

const CLASSES = ['u', 'g', 'o'];
const PERMISSIONS = ['r', 'w', 'x'];

export function init(lu) {
  const { $, el } = lu;

  const octalInput = $('#cm-octal');
  const symbolicInput = $('#cm-symbolic');
  const typeSelect = $('#cm-type');
  const pathInput = $('#cm-path');
  const recursiveBox = $('#cm-recursive');
  const status = $('#cm-status');
  const commandList = $('#cm-commands');
  const describeList = $('#cm-describe');
  const warningList = $('#cm-warnings');
  const presetNote = $('#cm-preset-note');
  const boxes = CLASSES.map((cls) => PERMISSIONS.map((perm) => $(`#cm-${cls}-${perm}`)));
  const specialBoxes = [$('#cm-setuid'), $('#cm-setgid'), $('#cm-sticky')];

  let mode = 0o644;
  let kind = '-';

  const renderCommands = () => {
    commandList.replaceChildren(...commands(mode, pathInput.value, recursiveBox.checked).map((command) => {
      const copy = el('button', { type: 'button', class: 'btn btn-secondary btn-small', text: 'Copy', 'aria-label': `Copy the ${command.label.toLowerCase()} command` });
      copy.addEventListener('click', () => lu.copyText(command.text, copy));
      return el('li', { class: 'cm-command' },
        el('span', { class: 'cm-command-label', text: command.label }),
        el('code', { class: 'mono cm-command-text', text: command.text }),
        copy,
      );
    }));
  };

  const renderMeaning = () => {
    const rows = describe(mode).map((row) => el('div', {}, el('dt', { text: row.class }), el('dd', { text: row.text })));
    const found = specials(mode);
    rows.push(el('div', {}, el('dt', { text: 'Special bits' }), el('dd', { text: found.length ? found.join(', ') : 'none' })));
    rows.push(el('div', {}, el('dt', { text: 'Umask' }), el('dd', { class: 'mono', text: umask(mode) })));
    describeList.replaceChildren(...rows);
    const notes = warnings(mode);
    warningList.replaceChildren(...notes.map((note) => el('li', { class: 'cm-warning', data: { level: note.level, code: note.code } }, note.message)));
    warningList.hidden = notes.length === 0;
  };

  // While an entry cannot be read, the warnings would describe the mode that was
  // typed before it, so the box is emptied until the next valid entry.
  const clearWarnings = () => {
    warningList.replaceChildren();
    warningList.hidden = true;
  };

  // render writes the mode everywhere except the field being typed in.
  const render = (except = null) => {
    CLASSES.forEach((_, i) => PERMISSIONS.forEach((_perm, j) => {
      boxes[i][j].checked = ((mode >> (8 - 3 * i - j)) & 1) !== 0;
    }));
    SPECIALS.forEach((bit, i) => {
      specialBoxes[i].checked = (mode & bit) !== 0;
    });
    if (except !== octalInput) octalInput.value = octal(mode);
    if (except !== symbolicInput) symbolicInput.value = symbolic(mode, kind);
    typeSelect.value = kind;
    for (const field of [octalInput, symbolicInput]) if (field !== except) field.removeAttribute('aria-invalid');
    renderCommands();
    renderMeaning();
  };

  octalInput.addEventListener('input', () => {
    try {
      mode = parseOctal(octalInput.value);
    } catch (err) {
      octalInput.setAttribute('aria-invalid', 'true');
      lu.setStatus(status, lu.errorText(err), 'error');
      clearWarnings();
      return;
    }
    octalInput.removeAttribute('aria-invalid');
    lu.setStatus(status);
    presetNote.textContent = '';
    render(octalInput);
  });
  symbolicInput.addEventListener('input', () => {
    try {
      const [parsed, type] = parseSymbolic(symbolicInput.value);
      mode = parsed;
      if (type !== '') kind = type;
    } catch (err) {
      symbolicInput.setAttribute('aria-invalid', 'true');
      lu.setStatus(status, lu.errorText(err), 'error');
      clearWarnings();
      return;
    }
    symbolicInput.removeAttribute('aria-invalid');
    lu.setStatus(status);
    presetNote.textContent = '';
    render(symbolicInput);
  });

  // A checkbox changes one bit.
  const toggle = (bit, box) => {
    mode = box.checked ? mode | bit : mode & ~bit;
    lu.setStatus(status);
    presetNote.textContent = '';
    render();
  };
  CLASSES.forEach((_, i) => PERMISSIONS.forEach((_perm, j) => {
    boxes[i][j].addEventListener('change', () => toggle(1 << (8 - 3 * i - j), boxes[i][j]));
  }));
  SPECIALS.forEach((bit, i) => specialBoxes[i].addEventListener('change', () => toggle(bit, specialBoxes[i])));

  typeSelect.addEventListener('change', () => {
    kind = typeSelect.value;
    render();
  });
  pathInput.addEventListener('input', renderCommands);
  recursiveBox.addEventListener('change', renderCommands);

  for (const button of lu.$$('[data-preset]')) {
    button.addEventListener('click', () => {
      const preset = PRESETS.find((p) => p.key === button.dataset.preset);
      mode = parseOctal(preset.octal);
      kind = preset.kind;
      lu.setStatus(status);
      render();
      presetNote.textContent = preset.description;
    });
  }

  render();
}

export const mcp = {
  parse: ({ mode, path = 'file', recursive = false } = {}) => {
    if (typeof mode !== 'string' || !mode.trim()) throw new Error('mode is required');
    const trimmed = mode.trim();
    let num;
    let kind = '-';
    try {
      num = parseOctal(trimmed);
    } catch {
      const parsed = parseSymbolic(trimmed);
      num = parsed.mode;
      if (parsed.type) kind = parsed.type;
    }
    return {
      octal: octal(num), octal4: octal4(num), symbolic: symbolic(num, kind),
      clauses: symbolicClauses(num), umask: umask(num), specials: specials(num),
      description: describe(num), commands: commands(num, path || 'file', Boolean(recursive)), warnings: warnings(num),
    };
  },
};
