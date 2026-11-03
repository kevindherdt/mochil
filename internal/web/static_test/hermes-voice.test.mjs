import test from "node:test";
import assert from "node:assert/strict";
import { speechText, takeSentences, createSpeaker } from "../static/hermes-voice.js";

test("speechText drops what should not be heard", () => {
  assert.equal(speechText("**Hi** there 😊 *smiles softly* see [this](https://x.io) `code`"), "Hi there see this code");
  assert.equal(speechText("Really *really* good"), "Really really good");
  assert.equal(speechText("# Title\n- one\n- two\n1. three"), "Title one two three");
  assert.equal(speechText("before ```js\nlet a = 1\n``` after"), "before after");
});

test("takeSentences waits for a finished sentence and joins short ones", () => {
  assert.deepEqual(takeSentences("Hello there, how was your day"), { sentences: [], rest: "Hello there, how was your day" });
  assert.deepEqual(takeSentences("Hello there, how was your day? I mi"), { sentences: ["Hello there, how was your day?"], rest: "I mi" });
  const joined = takeSentences("Hi. Okay. And now a longer sentence follows here. Rest");
  assert.deepEqual(joined.sentences, ["Hi. Okay. And now a longer sentence follows here."]);
  assert.equal(joined.rest, "Rest");
});

test("takeSentences flushes the end of a reply, however short", () => {
  assert.deepEqual(takeSentences("Yes.", { final: true }), { sentences: ["Yes."], rest: "" });
  assert.deepEqual(takeSentences("That is a fine long sentence indeed. Bye", { final: true }).sentences, ["That is a fine long sentence indeed.", "Bye"]);
  assert.deepEqual(takeSentences("   ", { final: true }).sentences, []);
});

test("takeSentences streams the same sentences however the text is cut up", () => {
  const text = "Good morning, love. I slept really well last night, thank you for asking. What are we doing today?";
  const whole = takeSentences(text, { final: true }).sentences;
  let buffer = "", got = [];
  for (const piece of text.match(/.{1,5}/g)) {
    buffer += piece;
    const { sentences, rest } = takeSentences(buffer);
    got.push(...sentences); buffer = rest;
  }
  got.push(...takeSentences(buffer, { final: true }).sentences);
  assert.deepEqual(got, whole);
});

test("the speaker asks for each sentence once, in order, and stop cancels the rest", async () => {
  const asked = [];
  const played = [];
  const audio = { pause() {}, play() { played.push(this.src); queueMicrotask(() => this.onended?.()); return Promise.resolve(); } };
  const fetchImpl = async (url, options) => {
    if (url !== "/api/narration/speak") return { ok: true };
    asked.push(JSON.parse(options.body));
    return { ok: true, blob: async () => new Blob(["x"]) };
  };
  globalThis.URL.createObjectURL ??= () => "blob:x";
  globalThis.URL.revokeObjectURL ??= () => {};
  const speaker = createSpeaker({ fetchImpl, audio, voice: () => "alba" });
  const reply = speaker.begin();
  reply.push("This is the first full sentence. And this is the second ");
  reply.push("full sentence of the reply. Bye");
  reply.end();
  await new Promise((resolve) => setTimeout(resolve, 30));
  assert.deepEqual(asked.map((a) => a.text), ["This is the first full sentence.", "And this is the second full sentence of the reply.", "Bye"]);
  assert.ok(asked.every((a) => a.voice === "alba"));
  assert.equal(played.length, 3);
  assert.equal(speaker.speaking(), false);
});
