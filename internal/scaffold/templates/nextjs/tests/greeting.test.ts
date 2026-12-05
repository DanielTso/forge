import { describe, expect, it } from "vitest";

import { greet, MAX_NAME_LENGTH } from "@/lib/greeting";

describe("greet", () => {
  it("greets a name", () => expect(greet("Ada")).toBe("Hello, Ada!"));
  it("greets the world when empty", () => expect(greet("  ")).toBe("Hello, world!"));
  it("caps the name", () => expect(greet("x".repeat(500))).toBe(`Hello, ${"x".repeat(MAX_NAME_LENGTH)}!`));
});
