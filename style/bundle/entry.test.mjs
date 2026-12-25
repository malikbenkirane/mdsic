// node --test style/bundle/entry.test.mjs
import test from "node:test";
import assert from "node:assert/strict";
import { failuresText } from "./entry.mjs";

test("numbers lines starting at 1", () => {
  const got = failuresText("graph TD\nA < nope".split("\n"));
  assert.equal(got.first, "1| graph TD");
  assert.ok(got.text.includes("2| A < nope"));
});

test("preserves blank source lines verbatim", () => {
  const got = failuresText(["a", "", "b"]);
  assert.equal(got.lines[1], "2| ");
});
