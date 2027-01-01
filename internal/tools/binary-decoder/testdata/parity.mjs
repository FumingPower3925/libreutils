import { readFileSync } from 'node:fs';

const here = new URL('.', import.meta.url);
const source = readFileSync(new URL('../tool.js', here));
const tool = await import('data:text/javascript;base64,' + source.toString('base64'));

function wrap(fn) {
  try {
    return { ok: fn() };
  } catch (err) {
    if (err instanceof tool.BinaryDecodeError) {
      return { error: { message: err.detail, offset: err.offset } };
    }
    return { error: { message: String(err.message), offset: -1 } };
  }
}

const req = JSON.parse(readFileSync(0, 'utf8'));
const protoResults = req.proto.map(({ input, encoding, fieldMap }) => wrap(() => {
  const bytes = tool.decodeInputBytes(input, encoding);
  const fmap = tool.parseFieldMap(fieldMap || '');
  return tool.decodeProtobuf(bytes, fmap);
}));
const mpDecodeResults = req.mpDecode.map(({ input, encoding }) => wrap(() => {
  const bytes = tool.decodeInputBytes(input, encoding);
  return tool.decodeMsgPack(bytes);
}));
const mpEncodeResults = req.mpEncode.map((jsonText) => wrap(() => {
  const res = tool.encodeJSONToMsgPack(jsonText);
  return { byteLength: res.byteLength, hex: res.hex, base64: res.base64 };
}));

globalThis.process.stdout.write(JSON.stringify({ protoResults, mpDecodeResults, mpEncodeResults }));
