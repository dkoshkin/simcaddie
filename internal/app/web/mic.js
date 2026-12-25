// The browser's microphone. Used on a Mac, and on Windows when the built-in reader
// does not suit a microphone. It only works while this page is open.
let live = null; // {ctx, stream, session, queue, busy}

export const isLive = () => !!live;

/** Names are hidden until permission is given, so list again after starting. */
export async function list() {
  if (!navigator.mediaDevices) return [];
  return (await navigator.mediaDevices.enumerateDevices())
    .filter((d) => d.kind === 'audioinput' && d.deviceId && d.deviceId !== 'default')
    .map((d, i) => ({ id: d.deviceId, name: d.label || `Microphone ${i + 1}` }));
}

export async function start(id, onStop) {
  stop();
  let stream, ctx;
  try {
    stream = await navigator.mediaDevices.getUserMedia({
      audio: {
        deviceId: id ? { exact: id } : undefined,
        echoCancellation: false, noiseSuppression: false, autoGainControl: false, voiceIsolation: false,
        channelCount: 1,
      },
    });
    ctx = new AudioContext({ sampleRate: 48000 });
    await ctx.audioWorklet.addModule('worklet.js');
    await ctx.resume();
  } catch (err) {
    stream?.getTracks().forEach((t) => t.stop());
    ctx?.close();
    throw Object.assign(new Error({
      NotAllowedError: 'The browser blocked the microphone. Allow it for this page, then start again.',
      NotFoundError: 'No microphone was found.',
      OverconstrainedError: 'That microphone is unplugged. Choose another one.',
      NotReadableError: 'Another app is using that microphone, or the system blocked it.',
    }[err.name] ?? `The microphone could not start: ${err.message}`), { missing: err.name === 'OverconstrainedError' });
  }
  const me = { ctx, stream, session: crypto.randomUUID(), queue: [], busy: false, onStop };
  live = me;
  const node = new AudioWorkletNode(ctx, 'capture', { numberOfOutputs: 0 });
  ctx.createMediaStreamSource(stream).connect(node);
  node.port.onmessage = ({ data }) => { me.queue.push(data); pump(me); };
  stream.getAudioTracks()[0].onended = () => { if (live === me) { stop(); onStop('The microphone was unplugged.'); } };
}

export function stop() {
  live?.stream.getTracks().forEach((t) => t.stop());
  live?.ctx.close();
  live = null;
}

/** Send audio in order, one request at a time; anything that piles up goes in the next one. */
async function pump(me) {
  if (me.busy) return;
  me.busy = true;
  try {
    while (me === live && me.queue.length) {
      const res = await fetch(`/api/audio?session=${me.session}&rate=${me.ctx.sampleRate}`, {
        method: 'POST', body: new Blob(me.queue.splice(0, 100)),
      });
      if (!res.ok) throw new Error((await res.text()).trim());
    }
  } catch (err) {
    if (me === live) { stop(); me.onStop(`The microphone stopped: ${err.message}`); }
  }
  me.busy = false;
}
