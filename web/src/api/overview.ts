import { request } from "./client";

export interface OverviewAssetCount {
  total: number;
  enabled: number;
}

export interface OverviewAssets {
  hosts: OverviewAssetCount;
  tools: OverviewAssetCount;
  flows: OverviewAssetCount;
  schedules: OverviewAssetCount;
}

export interface OverviewTrendDay {
  date: string;
  success: number;
  failed: number;
  other: number;
}

export interface OverviewTrend {
  timezone: string;
  total: number;
  success: number;
  failed: number;
  other: number;
  days: OverviewTrendDay[];
}

export interface Overview {
  assets: OverviewAssets;
  trend: OverviewTrend;
}

export function getOverview(): Promise<Overview> {
  return request<Overview>("GET", "/overview");
}
