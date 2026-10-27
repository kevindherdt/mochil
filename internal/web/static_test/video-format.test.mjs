import test from "node:test";
import assert from "node:assert/strict";
import {
  preferredVideoTrack,
  videoLanguageCode,
  videoTimeLabel,
  videoTrackLabel,
} from "../static/video-format.js";

test("video language aliases normalize reader preferences", () => {
  assert.equal(videoLanguageCode(" English "), "eng");
  assert.equal(videoLanguageCode("JA"), "jpn");
  assert.equal(videoLanguageCode("ita"), "ita");
  assert.equal(
    preferredVideoTrack([{ language: "eng" }, { language: "jpn" }], "Japanese")
      .language,
    "jpn",
  );
});

test("video track labels remain informative with a safe fallback", () => {
  assert.equal(
    videoTrackLabel({ title: "Main", language: "eng", codec: "aac" }, "Audio"),
    "Main · ENG · AAC",
  );
  assert.equal(videoTrackLabel({}, "Audio 1"), "Audio 1");
});

test("video time labels cover short and long media", () => {
  assert.equal(videoTimeLabel(65.9), "1:05");
  assert.equal(videoTimeLabel(3661), "1:01:01");
  assert.equal(videoTimeLabel(0), "");
});
