import { newPasswordError } from "./password-policy.ts";
import assert from "node:assert/strict";
import test from "node:test";

test("password minimum counts Unicode code points, not UTF-16 units", () => {
  assert.ok(newPasswordError("𠮷".repeat(7)));
  assert.equal(newPasswordError("𠮷".repeat(8)), "");
  assert.ok(newPasswordError("abcdefg"));
  assert.equal(newPasswordError("abcdefgh"), "");
});

test("password maximum counts UTF-8 bytes without trimming", () => {
  const limit = "字".repeat(24);
  assert.equal(newPasswordError(limit), "");
  assert.ok(newPasswordError(`${limit} `));
  assert.equal(newPasswordError("a".repeat(72)), "");
  assert.ok(newPasswordError("a".repeat(73)));
});
