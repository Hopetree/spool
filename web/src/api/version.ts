import { request } from "./client";

export interface VersionInfo {
  version: string;
  started_at: string;
}

export function getVersion(): Promise<VersionInfo> {
  return request<VersionInfo>("GET", "/version");
}
