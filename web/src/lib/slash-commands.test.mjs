import { activeSlash, mainChatSlashCommands, parseSlashCommand, slashCommandMatches } from "./slash-commands.ts";
import assert from "node:assert/strict";
import test from "node:test";

test("activeSlash triggers only for the leading command token", () => {
  assert.deepEqual(activeSlash("/", 1), { start: 0, end: 1, query: "" });
  assert.deepEqual(activeSlash("/comp", 5), { start: 0, end: 5, query: "comp" });
  assert.deepEqual(activeSlash("/compact", 4), { start: 0, end: 8, query: "com" });
  assert.deepEqual(activeSlash("/b question", 2), { start: 0, end: 2, query: "b" });
  assert.equal(activeSlash("hello /compact", 13), null);
  assert.equal(activeSlash("/fork now", 9), null);
  assert.equal(activeSlash("/compact\nnext", 13), null);
});

test("slashCommandMatches filters names and exposes hints", () => {
  assert.deepEqual(
    slashCommandMatches("", mainChatSlashCommands).map((command) => command.name),
    ["compact", "fork", "btw"],
  );
  assert.deepEqual(
    slashCommandMatches("co", mainChatSlashCommands).map((command) => command.name),
    ["compact"],
  );
  assert.deepEqual(
    slashCommandMatches("zz", mainChatSlashCommands).map((command) => command.name),
    [],
  );
  assert.ok(mainChatSlashCommands.every((command) => command.description.length > 0));
});

test("parseSlashCommand supports arguments and rejects plain messages", () => {
  assert.deepEqual(parseSlashCommand("/compact"), { name: "compact", args: "" });
  assert.deepEqual(parseSlashCommand(" /fork "), { name: "fork", args: "" });
  assert.deepEqual(parseSlashCommand("/btw 这是什么"), { name: "btw", args: "这是什么" });
  assert.equal(parseSlashCommand("hello"), null);
  assert.equal(parseSlashCommand("/"), null);
  assert.equal(parseSlashCommand("/123"), null);
});
