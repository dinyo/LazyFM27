/// <reference lib="webworker" />
// Parse the prepared snapshot off the UI thread. On a cold cache miss the JSON
// can be hundreds of MB; keeping response.json() here prevents the renderer
// from freezing while it decodes.

const ctx = self as unknown as DedicatedWorkerGlobalScope;

ctx.onmessage = async (event: MessageEvent) => {
  const msg = event.data;
  if (!msg || typeof msg !== 'object' || msg.type !== 'load') return;
  try {
    const response = await fetch('/snapshot', {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify(msg.preset || {}),
    });
    if (!response.ok) throw new Error(await response.text());
    const data = await response.json();
    ctx.postMessage({ type: 'done', data });
  } catch (err) {
    ctx.postMessage({
      type: 'error',
      message: err instanceof Error ? err.message : String(err),
    });
  }
};
