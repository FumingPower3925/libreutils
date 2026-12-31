// Test harness: runs explain, match, and replace cases from stdin through
// ../tool.js and prints JSON results for tool_test.go parity verification.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

function failure(err) {
  if (err instanceof tool.RegexSyntaxError) {
    return { error: { offset: err.offset, message: err.detail } };
  }
  return { error: { offset: -1, message: String(err?.message ?? err) } };
}

function stripMatchExtras(res) {
  return {
    flags: res.flags,
    totalCount: res.totalCount,
    truncated: res.truncated,
    groupCount: res.groupCount,
    matches: res.matches.map((m) => ({
      index: m.index,
      start: m.start,
      end: m.end,
      value: m.value,
      groups: m.groups.map((g) => {
        const out = {
          index: g.index,
          matched: g.matched,
          value: g.value,
          start: g.start,
          end: g.end,
        };
        if (g.name) out.name = g.name;
        return out;
      }),
    })),
  };
}

const { explain: explainCases, test: testCases, replace: replaceCases } = JSON.parse(readFileSync(0, 'utf8'));

const explained = explainCases.map(({ pattern, flags }) => {
  try {
    return { ok: tool.explain(pattern, flags) };
  } catch (err) {
    return failure(err);
  }
});

const tested = testCases.map(({ pattern, flags, input }) => {
  try {
    return { ok: stripMatchExtras(tool.testRegex(pattern, flags, input)) };
  } catch (err) {
    return failure(err);
  }
});

const replaced = replaceCases.map(({ pattern, flags, input, replacement }) => {
  try {
    return { ok: tool.replaceRegex(pattern, flags, input, replacement) };
  } catch (err) {
    return failure(err);
  }
});

globalThis.process.stdout.write(JSON.stringify({
  flags: tool.SUPPORTED_FLAGS,
  samples: tool.SAMPLES,
  limits: {
    maxPatternLength: tool.MAX_PATTERN_LENGTH,
    maxDepth: tool.MAX_DEPTH,
    maxMatches: tool.MAX_MATCHES,
    maxQuantifier: tool.MAX_QUANTIFIER,
  },
  explained,
  tested,
  replaced,
}));
