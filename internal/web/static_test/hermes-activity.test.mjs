import test from "node:test";
import assert from "node:assert/strict";
import { createStreamReader, toolWords } from "../static/hermes-activity.js";

const lines = [
  'data: {"choices":[{"delta":{"role":"assistant"}}]}', "",
  "event: hermes.tool.progress",
  'data: {"tool":"web_search","label":"weather in Brussels","toolCallId":"t1","status":"running"}', "",
  "event: hermes.tool.progress",
  'data: {"tool":"web_search","toolCallId":"t1","status":"completed"}', "",
  'data: {"choices":[{"delta":{"content":"It is "}}]}', "",
  'data: {"choices":[{"delta":{"content":"7 degrees."}}]}', "",
  "data: [DONE]",
];

test("text and tool steps are told apart, and a step keeps its detail until it is done", () => {
  const reader = createStreamReader();
  const results = lines.map((line) => reader.feed(line)).filter(Boolean);
  assert.deepEqual(results.filter((r) => r.text).map((r) => r.text).join(""), "It is 7 degrees.");
  const stepEvents = results.filter((r) => r.steps);
  assert.equal(stepEvents.length, 2);
  assert.deepEqual(stepEvents[0].steps, [{ id: "t1", tool: "web_search", detail: "weather in Brussels", status: "running" }]);
  assert.deepEqual(stepEvents[1].steps, [{ id: "t1", tool: "web_search", detail: "weather in Brussels", status: "done" }]);
});

test("a tool event never leaks into the answer, and bad lines are ignored", () => {
  const reader = createStreamReader();
  reader.feed("event: hermes.tool.progress");
  assert.equal(reader.feed('data: {"tool":"x","choices":[{"delta":{"content":"LEAK"}}]}').text, undefined);
  reader.feed(""); // a blank line ends the event
  assert.equal(reader.feed("data: not json"), null);
  assert.equal(reader.feed(": keep-alive"), null);
  assert.equal(reader.feed('data: {"choices":[{"delta":{}}]}'), null);
});

test("failed steps are marked and tools get readable names", () => {
  const reader = createStreamReader();
  reader.feed("event: hermes.tool.progress");
  const { steps } = reader.feed('data: {"tool":"web_extract","toolCallId":"a","status":"failed"}');
  assert.equal(steps[0].status, "failed");
  assert.equal(toolWords("web_search"), "Searching the web");
  assert.equal(toolWords("terminal_run"), "Terminal run");
});
