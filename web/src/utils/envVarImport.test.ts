import { describe, expect, it } from "vitest";
import { parseEnvVarImport } from "./envVarImport";

const header = "变量名,值,说明,敏感\n";

describe("parseEnvVarImport", () => {
  it("parses header, values and sensitivity", () => {
    const rows = parseEnvVarImport(
      header + "SP_APP_URL,http://demo,应用地址,否\nSP_API_TOKEN,secret,接口令牌,是\n",
    );
    expect(rows).toHaveLength(2);
    expect(rows[0]).toMatchObject({
      line: 2,
      name: "SP_APP_URL",
      value: "http://demo",
      description: "应用地址",
      sensitive: false,
    });
    expect(rows[1]).toMatchObject({ name: "SP_API_TOKEN", value: "secret", sensitive: true });
    expect(rows.every((row) => !row.error)).toBe(true);
  });

  it("defaults sensitivity and accepts headerless files", () => {
    const rows = parseEnvVarImport("SP_A,1,说明\n");
    expect(rows[0]).toMatchObject({ name: "SP_A", value: "1", sensitive: false });
    expect(rows[0].error).toBeUndefined();
  });

  it("flags invalid names, missing values and in-file duplicates", () => {
    const rows = parseEnvVarImport(
      header +
        [
          "APP_URL,x,,否",
          "SP_lower,x,,否",
          "SP_EMPTY,,,否",
          "SP_DUP,1,,否",
          "SP_DUP,2,,否",
        ].join("\n"),
    );
    expect(rows[0].error).toContain("SP_");
    expect(rows[1].error).toContain("SP_");
    expect(rows[2].error).toBe("变量值不能为空");
    expect(rows[3].error).toBeUndefined();
    expect(rows[4].error).toBe("与第 5 行变量名重复");
  });

  it("flags names that already exist", () => {
    const rows = parseEnvVarImport(header + "SP_APP_URL,x,,否\n", ["SP_APP_URL"]);
    expect(rows[0].error).toBe("变量名已存在");
  });

  it("keeps surrounding whitespace in values", () => {
    const rows = parseEnvVarImport(header + "SP_SPACED, value ,,否\n");
    expect(rows[0].value).toBe(" value ");
    expect(rows[0].error).toBeUndefined();
  });
});
