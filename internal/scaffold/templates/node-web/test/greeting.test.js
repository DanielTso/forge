import assert from "node:assert/strict";
import { test } from "node:test";

import { greet, MAX_NAME_LENGTH } from "../src/lib/greeting.js";

test("greet a name", () => {
  assert.equal(greet("Ada"), "Hello, Ada!");
});

test("greet the world when the name is empty or blank", () => {
  assert.equal(greet(), "Hello, world!");
  assert.equal(greet("   "), "Hello, world!");
});

test("greet trims and caps the name", () => {
  assert.equal(greet("  Ada  "), "Hello, Ada!");
  assert.equal(greet("x".repeat(500)), `Hello, ${"x".repeat(MAX_NAME_LENGTH)}!`);
});
