/// <reference lib="webworker" />
// Decode streamed dump chunks off the main thread. Parsing itself lives in
// parse-core.js so the Node tests exercise the exact same algorithm.
import { createDumpParser } from '../lib/parse-core.js';

const ctx = self as unknown as DedicatedWorkerGlobalScope;
const decoder = new TextDecoder();
const parser = createDumpParser();

function fail(message: string): void {
  ctx.postMessage({ type: 'error', message });
}

ctx.onmessage = (event: MessageEvent) => {
  const msg = event.data;
  if (!msg || typeof msg !== 'object') return;

  if (msg.type === 'chunk') {
    if (!(msg.chunk instanceof ArrayBuffer)) {
      fail('Invalid dump chunk.');
      return;
    }
    try {
      parser.push(decoder.decode(msg.chunk, { stream: true }));
    } catch (err) {
      fail(err instanceof Error ? err.message : String(err));
    }
    return;
  }

  if (msg.type === 'end') {
    try {
      parser.push(decoder.decode());
      ctx.postMessage({ type: 'done', data: parser.finish() });
    } catch (err) {
      fail(err instanceof Error ? err.message : String(err));
    }
  }
};
