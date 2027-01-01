import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

const input = JSON.parse(readFileSync(0, 'utf8'));
const pdfA = new Uint8Array(Buffer.from(input.pdfA, 'base64'));
const pdfB = new Uint8Array(Buffer.from(input.pdfB, 'base64'));
const pdf15 = new Uint8Array(Buffer.from(input.pdf15, 'base64'));

const merged = tool.mergePDFs([pdfA, pdfB]);
const extracted = tool.extractAndRotatePDF(merged, '2, 4-5', { 2: 90, 4: 180, 5: 270 });
const doc15 = tool.parsePDF(pdf15);

let badRangeErr = '';
try { tool.parsePageRanges('99', 3); } catch (e) { badRangeErr = e.message; }

let notPDFErr = '';
try { tool.parsePDF(new TextEncoder().encode('hello world')); } catch (e) { notPDFErr = e.message; }

let encryptedErr = '';
const encStr = Buffer.from(pdfA).toString('latin1').replace('/Root 1 0 R >>', '/Root 1 0 R /Encrypt << /V 2 /R 3 >> >>');
try { tool.parsePDF(new Uint8Array(Buffer.from(encStr, 'latin1'))); } catch (e) { encryptedErr = e.message; }

process.stdout.write(JSON.stringify({
  mergedB64: Buffer.from(merged).toString('base64'),
  extractedB64: Buffer.from(extracted).toString('base64'),
  pdf15Pages: doc15.pages.length,
  pdf15Rot: doc15.pages[0].rotation,
  badRangeErr,
  notPDFErr,
  encryptedErr,
}));
