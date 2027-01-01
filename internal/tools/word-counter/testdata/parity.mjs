// Test harness: answers the questions of tool_test.go about ../tool.js.
// Started under Node.js; the answers are compared with the Go engine.
import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const tool = await import('data:text/javascript;base64,' + readFileSync(new URL('../tool.js', here)).toString('base64'));
const request = JSON.parse(readFileSync(0, 'utf8'));

const out = {};
out.sample = tool.SAMPLE_TEXT;
out.limits = tool.LIMITS;
out.wpm = [tool.READING_WPM, tool.SPEAKING_WPM];
out.analyses = request.texts.map((text) => tool.analyze(text));
out.summaries = request.texts.map((text) => tool.summary(tool.analyze(text)));
out.keywords = request.texts.map((text) => [tool.topWords(text, false, 7), tool.topWords(text, true, 3)]);
out.syllables = request.words.map((word) => tool.syllables(word));
out.usage = request.usage.map(([count, limit]) => tool.usageState(count, limit));

process.stdout.write(JSON.stringify(out));
