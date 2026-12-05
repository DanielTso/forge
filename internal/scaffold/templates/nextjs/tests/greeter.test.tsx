import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";

import { Greeter } from "@/app/greeter";

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

it("shows the greeting from the API", async () => {
  const fetchMock = vi.fn(async () => Response.json({ message: "Hello, Ada!" }));
  vi.stubGlobal("fetch", fetchMock);
  render(<Greeter />);
  fireEvent.change(screen.getByLabelText("Your name"), { target: { value: "Ada" } });
  fireEvent.click(screen.getByRole("button", { name: "Greet me" }));
  expect(await screen.findByText("Hello, Ada!")).toBeTruthy();
  expect(fetchMock).toHaveBeenCalledWith("/api/greeting?name=Ada");
});
