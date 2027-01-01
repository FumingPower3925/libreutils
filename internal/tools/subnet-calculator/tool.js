// IP and Subnet CIDR Calculator.
//
// This is the browser twin of the Go package pkg/tools/netcalc: the same
// parsing of IPv4 and IPv6 addresses, the same text for the same mistakes, the
// same calculation of blocks, splits and containment. Addresses are BigInts,
// so IPv4 and IPv6 share one code path. The tests hold the two to each other.

export const MAX_SPLIT = 4096;

const isSpaceChar = (ch) => ch === ' ' || ch === '\t' || ch === '\n' || ch === '\r';
const trimSpace = (s) => s.replace(/^[ \t\n\r]+|[ \t\n\r]+$/g, '');
const fields = (s) => s.split(/[ \t\n\r]+/).filter((part) => part !== '');

const EMPTY = 'enter an IP address or a CIDR block such as 192.168.1.0/24';
const bitsOf = (version) => (version === 4 ? 32 : 128);
const fullMask = (bits) => (1n << BigInt(bits)) - 1n;
const netMask = (bits, prefix) => fullMask(bits - prefix) ^ fullMask(bits);

function fail(message) {
  throw new Error(message);
}

// --- Addresses ------------------------------------------------------------------

function stripZeros(s) {
  const stripped = s.replace(/^0+/, '');
  return stripped === '' ? '0' : stripped;
}

function parseV4(text) {
  const parts = text.split('.');
  if (parts.length !== 4) fail(`"${text}" is not an IPv4 address: it has ${parts.length} parts separated by dots, and needs 4`);
  let value = 0n;
  for (const part of parts) {
    if (part === '' || /[^0-9]/.test(part)) fail(`octet "${part}" is not a number from 0 to 255`);
    if (part.length > 1 && part[0] === '0') fail(`octet "${part}" has a leading zero, which some tools read as octal: write ${stripZeros(part)} instead`);
    if (part.length > 3 || (part.length === 3 && part > '255')) fail(`octet ${part} is out of range: use 0 to 255`);
    value = (value << 8n) | BigInt(part);
  }
  return value;
}

function parseGroup(group) {
  if (group.length === 0 || group.length > 4 || /[^0-9a-fA-F]/.test(group)) fail(`group "${group}" is not valid: use 1 to 4 hex digits`);
  return BigInt(`0x${group}`);
}

function parseGroups(text, last) {
  if (text === '') return [];
  const groups = [];
  const parts = text.split(':');
  parts.forEach((part, i) => {
    if (last && i === parts.length - 1 && part.includes('.')) {
      const v4 = parseV4(part);
      groups.push(v4 >> 16n, v4 & 0xffffn);
    } else {
      groups.push(parseGroup(part));
    }
  });
  return groups;
}

function parseV6(text) {
  if (text.includes('%')) fail('zone identifiers (%) are not supported');
  if (text.split('::').length - 1 > 1) fail('an IPv6 address can use the :: shorthand only once');
  let groups;
  const at = text.indexOf('::');
  if (at >= 0) {
    const first = parseGroups(text.slice(0, at), false);
    const second = parseGroups(text.slice(at + 2), true);
    if (first.length + second.length > 7) fail('the address has too many groups: an IPv6 address has 8, and :: stands for at least one');
    groups = [...first, ...new Array(8 - first.length - second.length).fill(0n), ...second];
  } else {
    groups = parseGroups(text, true);
    if (groups.length !== 8) fail(`an IPv6 address has 8 groups, found ${groups.length}`);
  }
  return groups.reduce((value, g) => (value << 16n) | g, 0n);
}

// parseAddr reads an IPv4 address in dotted form or an IPv6 address.
export function parseAddr(input) {
  const text = trimSpace(input);
  if (text === '') fail(EMPTY);
  if (text.includes(':')) return { version: 6, value: parseV6(text) };
  return { version: 4, value: parseV4(text) };
}

// formatAddr writes IPv4 in dotted form and IPv6 in the shortest form of RFC 5952.
export function formatAddr(version, value) {
  if (version === 4) {
    const n = Number(value);
    return [n >>> 24, (n >>> 16) & 255, (n >>> 8) & 255, n & 255].join('.');
  }
  const groups = Array.from({ length: 8 }, (_, i) => Number((value >> BigInt(112 - 16 * i)) & 0xffffn));
  let bestStart = -1;
  let bestLen = 1;
  for (let i = 0; i < 8;) {
    if (groups[i] !== 0) {
      i++;
      continue;
    }
    let j = i;
    while (j < 8 && groups[j] === 0) j++;
    if (j - i > bestLen) {
      bestStart = i;
      bestLen = j - i;
    }
    i = j;
  }
  let out = '';
  for (let i = 0; i < 8; i++) {
    if (i === bestStart) {
      out += '::';
      i += bestLen - 1;
      continue;
    }
    if (i > 0 && i !== bestStart + bestLen) out += ':';
    out += groups[i].toString(16);
  }
  return out;
}

// --- Blocks ---------------------------------------------------------------------

const network = (b) => b.value & netMask(bitsOf(b.version), b.prefix);
const lastOf = (b) => network(b) | fullMask(bitsOf(b.version) - b.prefix);
const cidrOf = (b) => `${formatAddr(b.version, network(b))}/${b.prefix}`;

function maskPrefix(text) {
  const value = parseV4(text);
  const inverted = value ^ fullMask(32);
  if ((inverted & (inverted + 1n)) !== 0n) {
    if ((value & (value + 1n)) === 0n) fail(`${text} is a wildcard mask, not a subnet mask: write the mask as ${formatAddr(4, inverted)}`);
    fail(`the mask ${text} is not contiguous: a subnet mask is a run of 1 bits followed by 0 bits`);
  }
  return 32 - (inverted === 0n ? 0 : inverted.toString(2).length);
}

function parsePrefix(text, version) {
  if (text === '') fail('the prefix length is missing after the /');
  if (/[^0-9]/.test(text)) fail(`the prefix "${text}" is not a number`);
  const n = text.length <= 6 ? Number(text) : 1 << 20;
  const limit = bitsOf(version);
  if (n > limit) fail(`the prefix /${text} is out of range: IPv${version} prefixes go from /0 to /${limit}`);
  return n;
}

// parse reads a block: an address with a prefix length or a subnet mask, or an
// address alone, which is a single host.
export function parse(input) {
  const text = trimSpace(input);
  if (text === '') fail(EMPTY);
  let addrText = text;
  let rest = '';
  let explicit = false;
  const parts = fields(text);
  if (parts.length > 1) {
    if (parts.length !== 2) fail('write the address and the mask separated by one space, such as 192.168.1.0 255.255.255.0');
    [addrText, rest] = parts;
    explicit = true;
  } else if (text.includes('/')) {
    const slash = text.indexOf('/');
    addrText = text.slice(0, slash);
    rest = text.slice(slash + 1);
    explicit = true;
    if (rest.includes('/')) fail('only one / is allowed, between the address and the prefix');
  }
  const addr = parseAddr(addrText);
  const block = { version: addr.version, value: addr.value, prefix: bitsOf(addr.version), explicit };
  if (!explicit) return block;
  if (rest.includes('.')) {
    if (addr.version !== 4) fail('a subnet mask in dotted form only works with IPv4: write the prefix length, such as /64');
    block.prefix = maskPrefix(rest);
  } else {
    block.prefix = parsePrefix(rest, addr.version);
  }
  return block;
}

// --- Calculation ----------------------------------------------------------------

function binary(value, version) {
  const bits = bitsOf(version);
  const group = version === 4 ? 8 : 16;
  const text = value.toString(2).padStart(bits, '0');
  const parts = [];
  for (let i = 0; i < bits; i += group) parts.push(text.slice(i, i + group));
  return parts.join(version === 4 ? '.' : ':');
}

const V4_SCOPES = [
  ['0.0.0.0/8', 'Current network (RFC 1122)'],
  ['10.0.0.0/8', 'RFC 1918 Private'],
  ['100.64.0.0/10', 'CGNAT Shared Address Space (RFC 6598)'],
  ['127.0.0.0/8', 'Loopback'],
  ['169.254.0.0/16', 'Link-Local'],
  ['172.16.0.0/12', 'RFC 1918 Private'],
  ['192.0.0.0/24', 'IETF Protocol Assignments (RFC 6890)'],
  ['192.0.2.0/24', 'Documentation (TEST-NET-1, RFC 5737)'],
  ['192.88.99.0/24', '6to4 Relay Anycast (deprecated)'],
  ['192.168.0.0/16', 'RFC 1918 Private'],
  ['198.18.0.0/15', 'Benchmarking (RFC 2544)'],
  ['198.51.100.0/24', 'Documentation (TEST-NET-2, RFC 5737)'],
  ['203.0.113.0/24', 'Documentation (TEST-NET-3, RFC 5737)'],
  ['224.0.0.0/4', 'Multicast'],
  ['240.0.0.0/4', 'Reserved (Class E)'],
  ['255.255.255.255/32', 'Limited Broadcast'],
];

const V6_SCOPES = [
  ['::/128', 'Unspecified'],
  ['::1/128', 'Loopback'],
  ['::ffff:0:0/96', 'IPv4-mapped'],
  ['64:ff9b::/96', 'NAT64 (IPv4 and IPv6 translation)'],
  ['100::/64', 'Discard-Only (RFC 6666)'],
  ['2001::/32', 'Teredo tunneling'],
  ['2001:db8::/32', 'Documentation (RFC 3849)'],
  ['2002::/16', '6to4'],
  ['fc00::/7', 'Unique Local (RFC 4193, private)'],
  ['fe80::/10', 'Link-Local'],
  ['ff00::/8', 'Multicast'],
  ['2000::/3', 'Global Unicast'],
];

const compile = (table) => table.map(([cidr, label]) => ({ block: parse(cidr), label }));
const COMPILED = { 4: compile(V4_SCOPES), 6: compile(V6_SCOPES) };

function scope(a) {
  let best = -1;
  let label = a.version === 4 ? 'Global Unicast (public)' : 'Reserved';
  for (const s of COMPILED[a.version]) {
    if (s.block.prefix > best && network(s.block) === (a.value & netMask(bitsOf(a.version), s.block.prefix))) {
      best = s.block.prefix;
      label = s.label;
    }
  }
  return label;
}

function classOf(a) {
  if (a.version !== 4) return '';
  const first = Number(a.value >> 24n);
  if (first < 128) return 'A';
  if (first < 192) return 'B';
  if (first < 224) return 'C';
  if (first < 240) return 'D';
  return 'E';
}

function describeBlock(b) {
  const bits = bitsOf(b.version);
  const host = bits - b.prefix;
  const mask = netMask(bits, b.prefix);
  const wild = fullMask(host);
  const net = network(b);
  const last = lastOf(b);
  const total = 1n << BigInt(host);
  const at = (v) => formatAddr(b.version, v);
  const result = {
    version: b.version, address: at(b.value), prefix: b.prefix, cidr: cidrOf(b), network: at(net), broadcast: '', mask: at(mask), wildcard: at(wild),
    firstHost: '', lastHost: '', last: at(last), total: total.toString(), usable: '', class: classOf(b), scope: scope(b),
    binaryAddress: binary(b.value, b.version), binaryMask: binary(mask, b.version), binaryNetwork: binary(net, b.version),
  };
  let first = net;
  let end = last;
  let usable = total;
  if (b.prefix === bits) {
    first = b.value;
    end = b.value;
  } else if (b.version === 4 && b.prefix === 31) {
    // Two hosts and no broadcast address (RFC 3021).
  } else if (b.version === 4) {
    first += 1n;
    end -= 1n;
    usable -= 2n;
    result.broadcast = at(last);
  } else if (b.prefix !== 127) {
    first += 1n;
    usable -= 1n;
  }
  result.firstHost = at(first);
  result.lastHost = at(end);
  result.usable = usable.toString();
  return result;
}

// calculate describes the block an input names.
export function calculate(input) {
  return describeBlock(parse(input));
}

export function maskOf(version, prefix) {
  if (version !== 4 && version !== 6) fail('the version must be 4 or 6');
  if (!Number.isInteger(prefix) || prefix < 0 || prefix > bitsOf(version)) {
    fail(`the prefix /${prefix} is out of range: IPv${version} prefixes go from /0 to /${bitsOf(version)}`);
  }
  return formatAddr(version, netMask(bitsOf(version), prefix));
}

// --- Splitting and containment --------------------------------------------------

// splitBlock cuts the block an input names into count equal subnets.
export function splitBlock(input, count) {
  const b = parse(input);
  if (count < 2) fail('split into at least 2 subnets');
  if ((count & (count - 1)) !== 0) fail(`${count} is not a power of two: a block can only be split into 2, 4, 8, 16 ... equal subnets`);
  if (count > MAX_SPLIT) fail(`too many subnets to list: the limit is ${MAX_SPLIT}`);
  let extra = 0;
  while (1 << extra < count) extra++;
  const bits = bitsOf(b.version);
  if (b.prefix + extra > bits) {
    fail(`a /${b.prefix} block cannot be split into ${count} subnets: that would need a /${b.prefix + extra}, and the longest prefix is /${bits}`);
  }
  const prefix = b.prefix + extra;
  const step = 1n << BigInt(bits - prefix);
  const subnets = [];
  let at = network(b);
  for (let i = 0; i < count; i++) {
    subnets.push(describeBlock({ version: b.version, value: at, prefix, explicit: true }));
    at += step;
  }
  return { prefix, subnets };
}

// compare says whether other, an address or a block, lies inside block.
export function compare(blockText, otherText) {
  const b = parse(blockText);
  const o = parse(otherText);
  if (b.version !== o.version) fail(`${formatAddr(o.version, o.value)} is IPv${o.version} but the block is IPv${b.version}`);
  const name = o.explicit ? cidrOf(o) : formatAddr(o.version, o.value);
  const blockName = cidrOf(b);
  const bits = bitsOf(b.version);
  const inside = (inner, outer) => inner.prefix >= outer.prefix && (inner.value & netMask(bits, outer.prefix)) === network(outer);
  const single = !o.explicit || o.prefix === bits;
  if (o.prefix === b.prefix && network(o) === network(b) && o.explicit) {
    return { kind: 'equal', offset: '', message: `${name} is the same block as ${blockName}` };
  }
  if (inside(o, b)) {
    if (single) {
      const offset = (o.value - network(b)).toString();
      return { kind: 'inside', offset, message: `${name} is inside ${blockName}, ${offset} addresses after the network address` };
    }
    return { kind: 'inside', offset: '', message: `${name} is inside ${blockName}` };
  }
  if (inside(b, o)) return { kind: 'contains', offset: '', message: `${name} is larger than ${blockName} and contains it` };
  if (single) return { kind: 'outside', offset: '', message: `${name} is not inside ${blockName}` };
  return { kind: 'outside', offset: '', message: `${name} does not overlap ${blockName}` };
}

// --- The page ---------------------------------------------------------------------

const SAMPLES = {
  home: '192.168.1.42/24',
  classA: '10.0.0.0/8',
  private12: '172.16.5.4/12',
  cgnat: '100.64.0.1/10',
  ipv6: '2001:db8::1/64',
  p2p: '192.168.1.5/31',
};

// Where the network bits of a grouped binary string end and the host bits begin.
export function splitBits(text, prefix) {
  let count = 0;
  let at = 0;
  while (at < text.length && count < prefix) {
    if (text[at] !== '.' && text[at] !== ':') count++;
    at++;
  }
  return [text.slice(0, at), text.slice(at)];
}

const ROWS = [
  ['Address', (r) => r.address],
  ['Network (CIDR)', (r) => r.cidr],
  ['Network address', (r) => r.network],
  ['Broadcast address', (r) => r.broadcast || (r.version === 6 ? 'none in IPv6' : 'none for this prefix')],
  ['Subnet mask', (r) => r.mask],
  ['Wildcard mask', (r) => r.wildcard],
  ['First usable host', (r) => r.firstHost],
  ['Last usable host', (r) => r.lastHost],
  ['Total addresses', (r) => r.total],
  ['Usable hosts', (r) => r.usable],
  ['Address class', (r) => (r.class ? `Class ${r.class}` : 'none in IPv6')],
  ['Scope', (r) => r.scope],
];

export function init(lu) {
  const { $, el } = lu;

  const input = $('#sn-input');
  const verdict = $('#sn-verdict');
  const status = $('#sn-status');
  const slider = $('#sn-prefix');
  const sliderOut = $('#sn-prefix-out');
  const maskInput = $('#sn-mask');
  const results = $('#sn-results');
  const binaryBox = $('#sn-binary');
  const splitCount = $('#sn-split-count');
  const splitNote = $('#sn-split-note');
  const splitStatus = $('#sn-split-status');
  const splitBody = $('#sn-split-body');
  const splitWrap = splitBody.closest('.table-wrap');
  const splitCopy = $('#sn-split-copy');
  const containsInput = $('#sn-contains');
  const containsResult = $('#sn-contains-result');
  const copyAll = $('#sn-copy-all');

  // current is the block being shown, or null.
  let current = null;

  const setVerdict = (state, text) => {
    verdict.dataset.state = state;
    verdict.textContent = text;
  };

  const renderBinary = (r) => {
    if (!r) {
      binaryBox.replaceChildren();
      return;
    }
    const line = (label, text) => {
      const [net, host] = splitBits(text, r.prefix);
      return el('div', { class: 'sn-bits-row' },
        el('span', { class: 'sn-bits-label', text: label }),
        el('code', { class: 'mono sn-bits' }, el('span', { class: 'sn-net', text: net }), el('span', { class: 'sn-host', text: host })),
      );
    };
    binaryBox.replaceChildren(line('Address', r.binaryAddress), line('Mask', r.binaryMask), line('Network', r.binaryNetwork));
  };

  const renderResults = (r) => {
    if (!r) {
      results.replaceChildren();
      return;
    }
    results.replaceChildren(...ROWS.map(([term, value]) => el('div', {}, el('dt', { text: term }), el('dd', { class: 'mono', text: value(r) }))));
  };

  const renderControls = (r) => {
    slider.disabled = !r;
    copyAll.disabled = !r;
    if (r) {
      slider.max = String(bitsOf(r.version));
      slider.value = String(r.prefix);
      sliderOut.textContent = `/${r.prefix}`;
      maskInput.value = r.mask;
      maskInput.readOnly = r.version === 6;
      maskInput.removeAttribute('aria-invalid');
    } else {
      sliderOut.textContent = '';
      maskInput.value = '';
    }
  };

  const renderSplit = () => {
    splitBody.replaceChildren();
    splitWrap.hidden = true;
    splitCopy.disabled = true;
    splitNote.textContent = '';
    if (!current) {
      lu.setStatus(splitStatus);
      return;
    }
    const text = splitCount.value.trim();
    if (!/^[0-9]+$/.test(text)) {
      lu.setStatus(splitStatus, 'Enter the number of subnets as a whole number, such as 4.', 'error');
      return;
    }
    try {
      const split = splitBlock(input.value, Number(text));
      splitBody.replaceChildren(...split.subnets.map((s, i) => el('tr', {},
        el('td', { text: String(i + 1) }),
        el('td', { class: 'mono', text: s.cidr }),
        el('td', { class: 'mono', text: s.firstHost }),
        el('td', { class: 'mono', text: s.lastHost }),
        el('td', { class: 'mono', text: s.broadcast || '–' }),
        el('td', { class: 'mono', text: s.usable }),
      )));
      splitWrap.hidden = false;
      splitCopy.disabled = false;
      splitNote.textContent = `${split.subnets.length} subnets of /${split.prefix}, each with ${split.subnets[0].total} addresses.`;
      lu.setStatus(splitStatus);
    } catch (err) {
      lu.setStatus(splitStatus, lu.errorText(err), 'error');
    }
  };

  const renderContains = () => {
    const text = containsInput.value.trim();
    containsResult.dataset.state = 'empty';
    containsResult.textContent = '';
    if (text === '' || !current) return;
    try {
      const relation = compare(input.value, text);
      containsResult.dataset.state = relation.kind === 'outside' ? 'outside' : 'inside';
      containsResult.textContent = relation.message;
    } catch (err) {
      containsResult.dataset.state = 'error';
      containsResult.textContent = lu.errorText(err);
    }
  };

  const read = () => {
    if (input.value.trim() === '') {
      current = null;
      setVerdict('empty', 'Empty');
      lu.setStatus(status);
    } else {
      try {
        current = calculate(input.value);
        setVerdict('ok', `Valid IPv${current.version} ${current.prefix === bitsOf(current.version) && !/[/ ]/.test(input.value.trim()) ? 'address' : 'block'}`);
        lu.setStatus(status);
      } catch (err) {
        current = null;
        setVerdict('error', 'Invalid');
        lu.setStatus(status, lu.errorText(err), 'error');
      }
    }
    renderResults(current);
    renderBinary(current);
    renderControls(current);
    renderSplit();
    renderContains();
  };

  // setPrefix writes a new prefix length into the input, keeping the address.
  const setPrefix = (prefix) => {
    if (!current) return;
    input.value = `${current.address}/${prefix}`;
    read();
  };

  input.addEventListener('input', read);
  slider.addEventListener('input', () => setPrefix(Number(slider.value)));
  maskInput.addEventListener('input', () => {
    if (!current || current.version !== 4) return;
    try {
      const prefix = maskPrefix(trimSpace(maskInput.value));
      maskInput.removeAttribute('aria-invalid');
      lu.setStatus(status);
      input.value = `${current.address}/${prefix}`;
      const keep = maskInput.value;
      read();
      maskInput.value = keep;
    } catch (err) {
      maskInput.setAttribute('aria-invalid', 'true');
      lu.setStatus(status, lu.errorText(err), 'error');
    }
  });
  splitCount.addEventListener('input', renderSplit);
  containsInput.addEventListener('input', renderContains);
  for (const button of lu.$$('[data-sample]')) {
    button.addEventListener('click', () => {
      input.value = SAMPLES[button.dataset.sample];
      read();
    });
  }
  $('#sn-clear').addEventListener('click', () => {
    input.value = '';
    read();
    input.focus();
  });
  copyAll.addEventListener('click', (event) => {
    if (current) lu.copyText(ROWS.map(([term, value]) => `${term}: ${value(current)}`).join('\n'), event.currentTarget);
  });
  splitCopy.addEventListener('click', (event) => {
    try {
      lu.copyText(splitBlock(input.value, Number(splitCount.value.trim())).subnets.map((s) => s.cidr).join('\n'), event.currentTarget);
    } catch (err) {
      lu.setStatus(splitStatus, lu.errorText(err), 'error');
    }
  });

  read();
}

export const mcp = {
  calculate: ({ cidr } = {}) => calculate(cidr),
  split: ({ cidr, count } = {}) => splitBlock(cidr, count),
  compare: ({ block, other } = {}) => compare(block, other),
};
