import { describe, expect, it } from "vitest";
import { parseCSV } from "./csv";

describe("parseCSV", () => {
  it("parses simple rows and trims the trailing newline", () => {
    expect(parseCSV("a,b\n1,2\n")).toEqual([
      ["a", "b"],
      ["1", "2"],
    ]);
  });

  it("handles quoted commas, escaped quotes and CRLF", () => {
    const text = 'name,note\r\n"a,b","say ""hi"""\r\n';
    expect(parseCSV(text)).toEqual([
      ["name", "note"],
      ["a,b", 'say "hi"'],
    ]);
  });

  it("keeps empty cells and drops blank lines", () => {
    expect(parseCSV("a,,c\n\n,,\n")).toEqual([["a", "", "c"]]);
  });
});
