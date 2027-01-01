// Test harness: runs the search of the command palette over a list of tools
// and reports the slugs it finds, best first.
import { readFileSync } from 'node:fs';

const request = JSON.parse(readFileSync(0, 'utf8'));
const source = readFileSync(new URL('../assets/palette.js', import.meta.url), 'utf8');
const { search } = await import(`data:text/javascript;base64,${Buffer.from(source).toString('base64')}`);

process.stdout.write(JSON.stringify(request.queries.map((query) => search(request.tools, query).map((tool) => tool.slug))));
