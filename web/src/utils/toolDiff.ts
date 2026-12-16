import type { ToolParam, ToolSummary, ToolVersion } from "../api/tools";

export function formatParam(param: ToolParam): string {
  const parts = [
    `${param.name}（${param.label || param.name}）`,
    `类型=${param.type}`,
  ];
  if (param.type === "multiline") parts.push(`行数=${param.rows ?? 3}`);
  parts.push(
    `必填=${param.required ? "是" : "否"}`,
    `默认=${param.default || "—"}`,
    `候选项=${param.options.length ? param.options.join(", ") : "—"}`,
    `敏感=${param.sensitive ? "是" : "否"}`,
    `说明=${param.description || "—"}`,
  );
  return parts.join(" ");
}

export function versionInfoText(version: ToolVersion): string {
  const lines = [
    `版本号: v${version.version_no}`,
    `类型: ${version.type === "python" ? "Python" : "Shell"}`,
    `解释器: ${version.interpreter || "—"}`,
    `超时: ${version.timeout_sec} 秒`,
    `sudo -n: ${version.sudo ? "是" : "否"}`,
    `变更说明: ${version.change_note || "—"}`,
    `创建人: ${version.created_by_name || version.created_by || "—"}`,
  ];
  if (version.params.length === 0) {
    lines.push("参数: 无");
  } else {
    lines.push("参数:");
    version.params.forEach((param, index) => {
      lines.push(`  ${index + 1}. ${formatParam(param)}`);
    });
  }
  return lines.join("\n");
}

export function toolCompareInfoText(tool: ToolSummary, version: ToolVersion): string {
  return [
    `工具名称: ${tool.name}`,
    `分类: ${tool.category || "默认"}`,
    `描述: ${tool.description || "—"}`,
    `状态: ${tool.enabled ? "启用" : "停用"}`,
    versionInfoText(version),
  ].join("\n");
}
