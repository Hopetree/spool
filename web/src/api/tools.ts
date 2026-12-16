import { ApiError, parseApiError, request } from "./client";

export type ParamType = "string" | "int" | "bool" | "select" | "multiline" | "host";
export type ToolType = "shell" | "python";

export interface HostParam {
  default_host_ids: string[];
}

export interface ToolParam {
  name: string;
  label: string;
  type: ParamType;
  required: boolean;
  default: string;
  options: string[];
  rows?: number;
  description: string;
  sensitive: boolean;
}

export const paramTypeLabels: Record<ParamType, string> = {
  string: "字符串",
  int: "整数",
  bool: "布尔",
  select: "枚举",
  multiline: "多行文本",
  host: "主机",
};

export function paramTypeLabel(type: ParamType): string {
  return paramTypeLabels[type] ?? type;
}

export interface ToolSummary {
  id: string;
  name: string;
  category: string;
  description: string;
  enabled: boolean;
  version_no: number;
  type: ToolType;
  interpreter: string;
  timeout_sec: number;
  sudo: boolean;
  content_hash: string;
  param_count: number;
  params: ToolParam[];
  host_param: HostParam;
  created_at: number;
  updated_at: number;
}

export interface ToolVersion {
  id: string;
  tool_id: string;
  version_no: number;
  type: ToolType;
  interpreter: string;
  content: string;
  params: ToolParam[];
  host_param: HostParam;
  timeout_sec: number;
  sudo: boolean;
  content_hash: string;
  change_note: string;
  created_by: string;
  created_by_name?: string;
  created_at: number;
}

export interface ToolDetail extends ToolSummary {
  version: ToolVersion;
}

export interface ToolInput {
  name: string;
  category: string;
  description: string;
  type: ToolType;
  interpreter: string;
  content: string;
  params: ToolParam[];
  host_param: HostParam;
  timeout_sec: number;
  sudo: boolean;
  change_note: string;
  version_no?: number | null;
}

export interface ToolImportPreview {
  action: "create" | "update";
  tool_id: string;
  name: string;
  category: string;
  description: string;
  enabled: boolean;
  type: ToolType;
  version_no: number;
  current_version_no?: number;
  param_count: number;
  conflicts: string[];
  warnings: string[];
}

export interface ToolImportResult {
  action: "created" | "updated";
  tool_id: string;
  name: string;
  version_no: number;
  warnings: string[];
}

export interface ToolList {
  items: ToolSummary[];
  total: number;
  page: number;
  page_size: number;
}

export interface ToolFilters {
  keyword?: string;
  category?: string;
  uncategorized?: boolean;
  enabled?: boolean;
  type?: string;
  page?: number;
  page_size?: number;
}

export interface ToolCategory {
  path: string;
  count: number;
}

export interface ToolReferenceFlow {
  flow_id: string;
  flow_name: string;
  flow_enabled: boolean;
  node_name: string;
}

export interface ToolReferenceSchedule {
  id: string;
  name: string;
  cron_expr: string;
  enabled: boolean;
}

export interface ToolReferences {
  flows: ToolReferenceFlow[];
  schedules: ToolReferenceSchedule[];
}

function qs(params: object): string {
  const sp = new URLSearchParams();
  Object.entries(params as Record<string, string | number | boolean | undefined | null>).forEach(([k, v]) => {
    if (v !== undefined && v !== "") sp.set(k, String(v));
  });
  const s = sp.toString();
  return s ? `?${s}` : "";
}

export function listTools(filters: ToolFilters = {}): Promise<ToolList> {
  return request<ToolList>("GET", `/tools${qs(filters)}`);
}

export function getTool(id: string): Promise<ToolDetail> {
  return request<ToolDetail>("GET", `/tools/${id}`);
}

export function createTool(input: ToolInput): Promise<ToolDetail> {
  return request<ToolDetail>("POST", "/tools", input);
}

export function updateTool(id: string, input: ToolInput): Promise<ToolDetail> {
  return request<ToolDetail>("PUT", `/tools/${id}`, input);
}

export function setToolEnabled(id: string, enabled: boolean): Promise<void> {
  return request<void>("POST", `/tools/${id}/enabled`, { enabled });
}

export function deleteTool(id: string): Promise<void> {
  return request<void>("DELETE", `/tools/${id}`);
}

export function copyTool(id: string): Promise<ToolDetail> {
  return request<ToolDetail>("POST", `/tools/${id}/copy`);
}

export async function listVersions(id: string): Promise<ToolVersion[]> {
  const res = await request<{ items: ToolVersion[] }>("GET", `/tools/${id}/versions`);
  return res.items;
}

export function rollbackTool(id: string, versionNo: number, note = ""): Promise<ToolDetail> {
  return request<ToolDetail>("POST", `/tools/${id}/rollback`, { version_no: versionNo, note });
}

export function deleteToolVersion(id: string, versionNo: number): Promise<void> {
  return request<void>("DELETE", `/tools/${id}/versions/${versionNo}`);
}

export async function listToolCategories(): Promise<ToolCategory[]> {
  const res = await request<{ items: ToolCategory[] }>("GET", "/tool-categories");
  return res.items;
}

export function getToolReferences(id: string): Promise<ToolReferences> {
  return request<ToolReferences>("GET", `/tools/${id}/references`);
}

async function uploadToolPackage<T>(path: string, file: File): Promise<T> {
  const form = new FormData();
  form.append("file", file);
  let res: Response;
  try {
    res = await fetch(`/api/v1${path}`, { method: "POST", credentials: "same-origin", body: form });
  } catch {
    throw new ApiError(0, "network_error", "无法连接服务器，请检查网络后重试");
  }
  if (!res.ok) throw await parseApiError(res);
  return (await res.json()) as T;
}

export function previewToolImport(file: File): Promise<ToolImportPreview> {
  return uploadToolPackage<ToolImportPreview>("/tools/import/preview", file);
}

export function importToolPackage(file: File): Promise<ToolImportResult> {
  return uploadToolPackage<ToolImportResult>("/tools/import", file);
}

function exportFileName(disposition: string | null, fallback: string): string {
  if (disposition) {
    const encoded = /filename\*=UTF-8''([^;]+)/i.exec(disposition);
    if (encoded) {
      try {
        return decodeURIComponent(encoded[1]);
      } catch {
        // Fall through to unencoded filename.
      }
    }
    const quoted = /filename="([^"]*)"/i.exec(disposition);
    if (quoted?.[1]) return quoted[1];
  }
  return fallback;
}

export async function downloadToolExport(id: string): Promise<{ blob: Blob; fileName: string }> {
  let res: Response;
  try {
    res = await fetch(`/api/v1/tools/${id}/export`, { credentials: "same-origin" });
  } catch {
    throw new ApiError(0, "network_error", "无法连接服务器，请检查网络后重试");
  }
  if (!res.ok) throw await parseApiError(res);
  let blob: Blob;
  try {
    blob = await res.blob();
  } catch {
    throw new ApiError(0, "download_failed", "下载中断，请稍后重试");
  }
  return {
    blob,
    fileName: exportFileName(res.headers.get("Content-Disposition"), `tool-${id}.tar.gz`),
  };
}
