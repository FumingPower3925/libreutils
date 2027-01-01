// Test harness: runs Go-driven parity checks against ../tool.js under Node.js.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));
const req = JSON.parse(readFileSync(0, 'utf8'));

const attempt = (fn) => {
  try {
    return { value: fn() };
  } catch (err) {
    return { error: String(err.message) };
  }
};

const banners = req.bannerCases.map((c) => attempt(() => tool.renderBanner(c.text, c.opts)));
const boxes = req.boxCases.map((c) => attempt(() => tool.renderBox(c.text, c.opts)));
const trees = req.treeCases.map((c) => attempt(() => tool.renderTree(c.text, c.opts)));

process.stdout.write(JSON.stringify({
  limits: tool.LIMITS,
  fonts: tool.FONTS,
  commentStyles: tool.COMMENT_STYLES,
  boxStyles: tool.BOX_STYLES,
  alignments: tool.ALIGNMENTS,
  treeStyles: tool.TREE_STYLES,
  banners,
  boxes,
  trees,
}));
