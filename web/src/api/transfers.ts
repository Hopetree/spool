import { ApiError, request } from "./client";

export interface Transfer {
  id: string;
  direction: "upload" | "download";
  file_name: string;
  size_bytes: number;
  target_total: number;
  status: string;
  remote_path: string;
  created_by: string;
  created_by_name?: string;
  created_at: number;
  finished_at: number | null;
}

export interface TransferTarget {
  id: string;
  transfer_id: string;
  host_id: string;
  host_name: string;
  remote_path: string;
  status: string;
  bytes_done: number;
  error: string;
  started_at: number | null;
  finished_at: number | null;
}

export interface TransferList {
  items: Transfer[];
  total: number;
  page: number;
  page_size: number;
}

export interface TransferFilters {
  keyword?: string;
  direction?: "upload" | "download";
  status?: string;
  from?: number;
  to?: number;
  page?: number;
  page_size?: number;
}

export function listTransfers(filters: TransferFilters = {}): Promise<TransferList> {
  const sp = new URLSearchParams();
  if (filters.keyword) sp.set("keyword", filters.keyword);
  if (filters.direction) sp.set("direction", filters.direction);
  if (filters.status) sp.set("status", filters.status);
  if (filters.from) sp.set("from", String(filters.from));
  if (filters.to) sp.set("to", String(filters.to));
  sp.set("page", String(filters.page ?? 1));
  sp.set("page_size", String(filters.page_size ?? 20));
  return request<TransferList>("GET", `/transfers?${sp.toString()}`);
}

export function getTransfer(id: string): Promise<{ transfer: Transfer; targets: TransferTarget[] }> {
  return request<{ transfer: Transfer; targets: TransferTarget[] }>("GET", `/transfers/${id}`);
}

export function uploadTransfer(
  form: FormData,
  onProgress?: (loaded: number, total: number) => void,
): Promise<Transfer> {
  return new Promise((resolve, reject) => {
    const xhr = new XMLHttpRequest();
    xhr.open("POST", "/api/v1/transfers/upload");
    xhr.withCredentials = true;
    xhr.upload.onprogress = (event) => {
      onProgress?.(event.loaded, event.lengthComputable ? event.total : 0);
    };
    xhr.onerror = () => reject(new ApiError(0, "network_error", "上传失败，请检查网络连接后重试"));
    xhr.onabort = () => reject(new ApiError(0, "aborted", "上传已取消"));
    xhr.onload = () => {
      if (xhr.status >= 200 && xhr.status < 300) {
        try {
          resolve(JSON.parse(xhr.responseText) as Transfer);
        } catch {
          reject(new ApiError(xhr.status, "invalid_response", "服务端返回异常，请稍后重试"));
        }
        return;
      }
      let body: { code?: string; message?: string; details?: unknown } = {};
      try {
        body = JSON.parse(xhr.responseText) as typeof body;
      } catch {
        // Fall through to the status-based error.
      }
      reject(
        new ApiError(
          xhr.status,
          body.code ?? `http_${xhr.status}`,
          body.message ?? (xhr.status === 413 ? "文件过大，超出服务器限制" : `请求失败 (${xhr.status})`),
          body.details,
        ),
      );
    };
    xhr.send(form);
  });
}

export function cancelTransfer(id: string): Promise<void> {
  return request<void>("POST", `/transfers/${id}/cancel`);
}

export interface PreparedDownload {
  transfer: Transfer;
  download_url: string;
}

export function prepareDownload(hostID: string, remotePath: string): Promise<PreparedDownload> {
  return request<PreparedDownload>("POST", "/transfers/download/prepare", {
    host_id: hostID,
    path: remotePath,
  });
}
