import { describe, expect, it } from "vitest";

import { GET as greeting } from "@/app/api/greeting/route";
import { GET as healthz } from "@/app/healthz/route";

describe("route handlers", () => {
  it("greets by name", async () => {
    const res = greeting(new Request("http://localhost/api/greeting?name=Ada"));
    expect(res.status).toBe(200);
    expect(await res.json()).toEqual({ message: "Hello, Ada!" });
  });
  it("reports health", async () => {
    expect(await healthz().json()).toEqual({ status: "ok" });
  });
});
