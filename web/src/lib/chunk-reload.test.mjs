import { isStaleChunkFailure } from "./chunk-reload.ts";
import assert from "node:assert/strict";
import test from "node:test";

test("script errors inside a build chunk are stale-chunk failures", () => {
  assert.equal(isStaleChunkFailure({ filename: "https://artex.example/_next/static/chunks/26haukpm1bcsu.js" }), true);
  assert.equal(isStaleChunkFailure({ filename: "https://artex.example/login" }), false);
  assert.equal(isStaleChunkFailure({ filename: "" }), false);
});

test("chunk load rejections are detected only with a chunk URL in the message", () => {
  assert.equal(isStaleChunkFailure({ message: "Failed to load chunk /_next/static/chunks/abc.js" }), true);
  assert.equal(isStaleChunkFailure({ message: "Failed to load chunk" }), false);
  assert.equal(isStaleChunkFailure({ message: "chunk of data rejected" }), false);
  assert.equal(isStaleChunkFailure({}), false);
});
