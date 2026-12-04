import { parseCSV } from "./csv";

/** Platform environment variable naming rule (matches the backend). */
export const envVarNamePattern = /^SP_[A-Z_]+$/;

export interface EnvVarImportRow {
  key: string;
  line: number;
  name: string;
  value: string;
  description: string;
  sensitive: boolean;
  error?: string;
}

function parseSensitive(raw: string): boolean {
  const value = raw.trim().toLowerCase();
  return ["1", "true", "yes", "y", "是", "敏感"].includes(value);
}

/**
 * Parses the environment-variable CSV template. The first row may be a header
 * (`变量名,值,说明,敏感`) or data. Rows are validated against the same rules as
 * the API so the preview can block obvious mistakes before submission.
 */
export function parseEnvVarImport(text: string, existingNames: string[] = []): EnvVarImportRow[] {
  const table = parseCSV(text);
  if (table.length === 0) return [];
  const normalized = table[0].map((cell) => cell.replace(/^\uFEFF/, "").trim());
  const nameHeaders = ["变量名", "名称", "环境变量名", "name"];
  const hasHeader = normalized.some((cell) => nameHeaders.includes(cell.toLowerCase()));
  const header = hasHeader ? normalized : ["变量名", "值", "说明", "敏感"];
  const dataRows = hasHeader ? table.slice(1) : table;
  const index = (...names: string[]) => header.findIndex((cell) => names.includes(cell.toLowerCase()));
  const nameIdx = index("变量名", "名称", "环境变量名", "name");
  const valueIdx = index("值", "变量值", "value");
  const descIdx = index("说明", "描述", "description");
  const sensitiveIdx = index("敏感", "sensitive");

  const existing = new Set(existingNames.map((name) => name.toUpperCase()));
  const seen = new Map<string, number>();

  return dataRows.map((cells, i) => {
    const name = (cells[nameIdx >= 0 ? nameIdx : 0] ?? "").trim();
    const value = cells[valueIdx >= 0 ? valueIdx : 1] ?? "";
    const description = descIdx >= 0 ? (cells[descIdx] ?? "").trim() : "";
    const sensitive = sensitiveIdx >= 0 ? parseSensitive(cells[sensitiveIdx] ?? "") : false;
    const line = i + 2;
    const key = name.toUpperCase();

    let error = "";
    if (!name) error = "变量名不能为空";
    else if (name.length > 64) error = "变量名不能超过 64 个字符";
    else if (!envVarNamePattern.test(name)) error = "变量名必须以 SP_ 开头，且只能包含大写字母和下划线";
    else if (value.trim() === "") error = "变量值不能为空";
    else if (value.length > 4096) error = "变量值不能超过 4096 个字符";
    else if (description.length > 200) error = "说明不能超过 200 个字符";
    else if (existing.has(key)) error = "变量名已存在";
    else if (key && seen.has(key)) error = `与第 ${seen.get(key)} 行变量名重复`;
    if (!error && key && !seen.has(key)) seen.set(key, line);

    return { key: `${i}-${name}`, line, name, value, description, sensitive, error: error || undefined };
  });
}
