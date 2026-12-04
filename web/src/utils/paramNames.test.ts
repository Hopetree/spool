import { describe, expect, it } from "vitest";
import { hasReservedEnvPrefix, isValidEnvName } from "./paramNames";

describe("tool parameter names", () => {
  it("accepts valid environment variable names", () => {
    expect(isValidEnvName("ENV")).toBe(true);
    expect(isValidEnvName("_TARGET_1")).toBe(true);
    expect(isValidEnvName("package_path")).toBe(true);
  });

  it("rejects invalid environment variable names", () => {
    expect(isValidEnvName("")).toBe(false);
    expect(isValidEnvName("1TARGET")).toBe(false);
    expect(isValidEnvName("TARGET-PATH")).toBe(false);
    expect(isValidEnvName(" ENV")).toBe(false);
    expect(isValidEnvName("ENV ")).toBe(false);
    expect(isValidEnvName("目标")).toBe(false);
  });

  it("rejects platform-reserved prefixes case-insensitively", () => {
    expect(hasReservedEnvPrefix("SP_APP_URL")).toBe(true);
    expect(hasReservedEnvPrefix("sp_lower")).toBe(true);
    expect(hasReservedEnvPrefix("SPOOL_HOST")).toBe(true);
    expect(hasReservedEnvPrefix(" spool_x ")).toBe(true);
    expect(hasReservedEnvPrefix("SP")).toBe(false);
    expect(hasReservedEnvPrefix("PATH")).toBe(false);
  });
});
