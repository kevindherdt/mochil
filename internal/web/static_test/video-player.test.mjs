import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import test from "node:test";
import { retryVideoProgressConflict, videoHLSURL, videoProgressPayload, videoResumePosition } from "../static/video-player.js";

test("video HLS URLs encode every server-controlled path segment", () => {
  assert.equal(
    videoHLSURL(
      { library_id: "TV & anime", id: "episode/1", revision: "rev ?2" },
      3,
    ),
    "/api/video-hls/TV%20%26%20anime/episode%2F1/3/high/index.m3u8?v=rev%20%3F2-7",
  );
});

test("video resume positions reject the end boundary and invalid values", () => {
  assert.equal(videoResumePosition(3600, 125.5), 125.5);
  assert.equal(videoResumePosition(3600, 3595), 0);
  assert.equal(videoResumePosition(3600, -1), 0);
  assert.equal(videoResumePosition(0, 10), 0);
  assert.equal(videoResumePosition(3600, Number.NaN), 0);
});

test("a deliberate browser seek carries one explicit progress claim", () => {
  const payload = videoProgressPayload(
    { library_id: "anime", id: "episode-1" },
    12,
    120,
    "browser",
    false,
    true,
  );
  assert.equal(payload.explicit_seek, true);
  assert.equal(retryVideoProgressConflict(payload, false), true);
  assert.equal(retryVideoProgressConflict({ ...payload, explicit_seek: false }, false), false);
  assert.equal(retryVideoProgressConflict({ ...payload, explicit_seek: false }, true), true);
});

test("closing video relinquishes the active item before pause can save again", async () => {
  const source = await readFile(new URL("../static/video-player.js", import.meta.url), "utf8");
  const closeBody = source.match(/function closePlayer\(\) \{([\s\S]*?)\n  \}/)?.[1] || "";
  const finalSave = closeBody.indexOf("saveProgress(true)");
  const relinquish = closeBody.indexOf("activeItem = null");
  const pause = closeBody.indexOf("video.pause()");
  assert.ok(finalSave >= 0 && relinquish > finalSave && pause > relinquish, closeBody);
});
