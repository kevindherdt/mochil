// Speaking for the Hermes chat. Replies are cut into sentences as they stream and each sentence is made into speech by
// Pocket TTS on this server (/api/narration/speak), then played in order. The next sentences are requested while the
// current one plays, so speech starts after the first sentence and keeps up (the voice makes speech a little faster
// than real time once it is loaded).

const EMOJI = /[\p{Extended_Pictographic}‍️]/gu;

/** What is worth hearing: no code, links, markdown marks, emoji, or stage directions such as *smiles softly*. */
export function speechText(raw) {
  return String(raw ?? "")
    .replace(/```[\s\S]*?```/g, " ")
    .replace(/`([^`]*)`/g, "$1")
    .replace(/\[([^\]]*)\]\([^)]*\)/g, "$1")
    .replace(/https?:\/\/\S+/g, "")
    .replace(/\*\*([^*]+)\*\*/g, "$1")
    .replace(/\*([^*]+)\*/g, (all, inner) => (inner.trim().split(/\s+/).length >= 2 ? " " : inner))
    .replace(/^\s{0,3}#{1,6}\s+/gm, "")
    .replace(/^\s*[-*•]\s+/gm, "")
    .replace(/^\s*\d+[.)]\s+/gm, "")
    .replace(EMOJI, "")
    .replace(/[_~>|]/g, " ")
    .replace(/\s+/g, " ")
    .trim();
}

/** Takes complete sentences off the front of a growing text. A sentence is complete once its end mark is followed by a
 *  space or a new line; short ones wait and join the next, so nothing tiny is spoken alone. With final, the rest is flushed. */
export function takeSentences(buffer, { final = false, minimum = 24 } = {}) {
  const sentences = [];
  const boundary = /[.!?…]+["'”)\]]*\s+|\n+/g;
  let current = "";
  let last = 0;
  let match;
  while ((match = boundary.exec(buffer))) {
    const end = match.index + match[0].length;
    current += buffer.slice(last, end);
    last = end;
    if (speechText(current).length >= minimum) { sentences.push(current); current = ""; }
  }
  let rest = current + buffer.slice(last);
  if (final) { if (speechText(rest)) sentences.push(rest); rest = ""; }
  return { sentences: sentences.map(speechText).filter(Boolean), rest };
}

// A tiny silent clip. Playing it from a tap unlocks sound on phones, which refuse sound that starts without one.
const SILENCE = "data:audio/wav;base64,UklGRiQAAABXQVZFZm10IBAAAAABAAEAESsAACJWAAACABAAZGF0YQAAAAA=";

export function createSpeaker({ fetchImpl = (...args) => fetch(...args), audio = new Audio(), voice = () => undefined, onChange = () => {} } = {}) {
  let generation = 0;
  let controller = null;
  let queue = [];        // { promise } in speaking order
  let playing = false;
  let finished = true;   // the reply has ended, so an empty queue means silence
  const speaker = { speaking: () => playing || queue.length > 0 || !finished };

  const emit = () => onChange(speaker.speaking());

  async function synthesize(text, mine, signal) {
    const response = await fetchImpl("/api/narration/speak", {
      method: "POST", credentials: "same-origin", signal,
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ text, voice: voice() }),
    });
    if (!response.ok) throw new Error((await response.text().catch(() => "")).trim() || `Speech failed (${response.status})`);
    const url = URL.createObjectURL(await response.blob());
    if (mine !== generation) { URL.revokeObjectURL(url); throw new DOMException("stopped", "AbortError"); }
    return url;
  }

  async function pump(mine) {
    if (playing) return;
    playing = true;
    emit();
    while (queue.length && mine === generation) {
      const item = queue.shift();
      let url;
      try { url = await item.promise; } catch (_) { continue; }
      if (mine !== generation) { URL.revokeObjectURL(url); break; }
      await new Promise((resolve) => {
        audio.onended = audio.onerror = () => resolve();
        audio.src = url;
        audio.play().catch(resolve);
      });
      URL.revokeObjectURL(url);
    }
    if (mine === generation) playing = false;
    emit();
  }

  function enqueue(text, mine) {
    const promise = synthesize(text, mine, controller.signal);
    promise.catch(() => {});
    queue.push({ promise });
    pump(mine);
  }

  Object.assign(speaker, {
    /** Call from a tap or key press, before the first sound, so the browser allows playback. */
    unlock() { audio.src = SILENCE; audio.play().catch(() => {}); },
    warm() { fetchImpl("/api/narration/warm", { method: "POST", credentials: "same-origin", headers: { "Content-Type": "application/json" }, body: JSON.stringify({ voice: voice() }) }).catch(() => {}); },
    stop() {
      generation += 1;
      controller?.abort();
      controller = null;
      queue = [];
      playing = false;
      finished = true;
      audio.pause();
      emit();
    },
    /** Starts speaking a reply that is still arriving: push() text as it streams, then end(). */
    begin() {
      speaker.stop();
      const mine = generation;
      controller = new AbortController();
      finished = false;
      let buffer = "";
      return {
        push(text) { if (mine !== generation) return; buffer += text; const { sentences, rest } = takeSentences(buffer); buffer = rest; for (const s of sentences) enqueue(s, mine); },
        end() { if (mine !== generation) return; const { sentences } = takeSentences(buffer, { final: true }); buffer = ""; for (const s of sentences) enqueue(s, mine); finished = true; if (!queue.length && !playing) emit(); },
      };
    },
    /** Reads a finished message from the start. */
    speakText(text) {
      const reply = speaker.begin();
      reply.push(text);
      reply.end();
    },
  });
  return speaker;
}
