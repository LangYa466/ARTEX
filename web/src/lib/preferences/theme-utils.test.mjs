import { DEFAULT_THEME_MODE } from "./theme.ts";
import { resolveThemeMode } from "./theme-utils.ts";
import assert from "node:assert/strict";
import test from "node:test";

test("explicit themes ignore the OS preference", () => {
  for (const prefersDark of [false, true]) {
    assert.equal(resolveThemeMode("light", prefersDark), "light");
    assert.equal(resolveThemeMode("dark", prefersDark), "dark");
  }
});

test("system tracks the OS in both directions", () => {
  assert.equal(resolveThemeMode("system", true), "dark");
  assert.equal(resolveThemeMode("system", false), "light");
});

test("the default theme follows the OS", () => {
  assert.equal(DEFAULT_THEME_MODE, "system");
});
