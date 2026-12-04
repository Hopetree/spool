import { describe, expect, it } from "vitest";
import { logWindow } from "./logWindow";

describe("logWindow", () => {
  it("returns all lines when under the limit", () => {
    const lines = [1, 2, 3];
    expect(logWindow(lines, 5)).toEqual({ items: lines, hidden: 0 });
  });

  it("keeps the newest lines and reports hidden count", () => {
    const lines = Array.from({ length: 2000 }, (_, i) => i + 1);
    const result = logWindow(lines, 1200);
    expect(result.hidden).toBe(800);
    expect(result.items).toHaveLength(1200);
    expect(result.items[0]).toBe(801);
    expect(result.items.at(-1)).toBe(2000);
  });

  it("handles empty and invalid limits", () => {
    expect(logWindow([], 100)).toEqual({ items: [], hidden: 0 });
    expect(logWindow([1, 2], 0)).toEqual({ items: [2], hidden: 1 });
  });
});
