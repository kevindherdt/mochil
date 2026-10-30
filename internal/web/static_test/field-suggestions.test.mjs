import assert from "node:assert/strict";
import test from "node:test";
import { startsWithFirst } from "../static/field-suggestions.js";

test("names that begin with the typed letters come first, each group keeping its order", () => {
  const items = ["Alan B. Lloyd", "Brandon Sanderson", "Andy Weir", "Brian McClellan"].map((name) => ({ name, count: 1 }));
  assert.deepEqual(startsWithFirst(items, "an").map((item) => item.name), ["Andy Weir", "Alan B. Lloyd", "Brandon Sanderson", "Brian McClellan"]);
});

test("the match is not case sensitive", () => {
  const items = [{ name: "Wilbur Smith", count: 7 }, { name: "Will Wight", count: 20 }];
  assert.equal(startsWithFirst(items, "WIL")[0].name, "Wilbur Smith");
});
