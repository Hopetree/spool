import { request } from "./client";

export interface MCPToken {
  id: string;
  user_id: string;
  username: string;
  display_name: string;
  name: string;
  scopes: string[];
  created_at: number;
  expires_at: number | null;
  last_used_at: number | null;
  last_used_ip: string;
  last_used_client: string;
  revoked: boolean;
}

export interface MCPTokenCreated {
  token: string;
  item: MCPToken;
}

export interface MCPTool {
  name: string;
  title?: string;
  category?: string;
  description: string;
  scope: string;
  role: string;
}

export interface MCPCapabilities {
  protocol_version: string;
  tools: MCPTool[];
}

export interface MCPTokenInput {
  name: string;
  user_id?: string;
  scopes: string[];
  expires_in_days: number;
}

export function listMCPTokens(): Promise<{ items: MCPToken[]; total: number }> {
  return request("GET", "/mcp/tokens");
}

export function createMCPToken(input: MCPTokenInput): Promise<MCPTokenCreated> {
  return request("POST", "/mcp/tokens", input);
}

export interface MCPTokenUpdateInput {
  name: string;
  scopes: string[];
  expires_at: number | null;
}

export function updateMCPToken(id: string, input: MCPTokenUpdateInput): Promise<{ item: MCPToken }> {
  return request("PUT", `/mcp/tokens/${id}`, input);
}

export function rotateMCPToken(id: string): Promise<MCPTokenCreated> {
  return request("POST", `/mcp/tokens/${id}/rotate`);
}

export function deleteMCPToken(id: string): Promise<void> {
  return request("DELETE", `/mcp/tokens/${id}`);
}

export function revokeMCPToken(id: string): Promise<void> {
  return request("POST", `/mcp/tokens/${id}/revoke`);
}

export function listMCPCapabilities(): Promise<MCPCapabilities> {
  return request("GET", "/mcp/capabilities");
}

export type MCPFeedbackStatus = "open" | "in_progress" | "resolved" | "ignored";

export interface MCPFeedback {
  id: string;
  category: string;
  severity: string;
  tool_name: string;
  title: string;
  detail: string;
  suggestion: string;
  status: MCPFeedbackStatus;
  resolution_note: string;
  submitter_id: string;
  submitter_username: string;
  submitter_name: string;
  submitter_role: string;
  token_id: string;
  token_name: string;
  token_scopes: string[];
  client: string;
  client_ip: string;
  platform_version: string;
  created_at: number;
  updated_at: number;
  updated_by: string;
  updated_by_name: string;
}

export interface MCPFeedbackPage {
  items: MCPFeedback[];
  total: number;
  page: number;
  page_size: number;
  status_counts: Record<string, number>;
}

export interface MCPFeedbackFilters {
  status?: string;
  category?: string;
  severity?: string;
  keyword?: string;
  page?: number;
  page_size?: number;
}

export function listMCPFeedback(filters: MCPFeedbackFilters = {}): Promise<MCPFeedbackPage> {
  const sp = new URLSearchParams();
  if (filters.status) sp.set("status", filters.status);
  if (filters.category) sp.set("category", filters.category);
  if (filters.severity) sp.set("severity", filters.severity);
  if (filters.keyword) sp.set("keyword", filters.keyword);
  if (filters.page) sp.set("page", String(filters.page));
  if (filters.page_size) sp.set("page_size", String(filters.page_size));
  return request("GET", `/mcp/feedback?${sp.toString()}`);
}

export function updateMCPFeedback(
  id: string,
  input: { status: MCPFeedbackStatus; resolution_note: string },
): Promise<MCPFeedback> {
  return request("PUT", `/mcp/feedback/${id}`, input);
}

export function deleteMCPFeedback(id: string): Promise<void> {
  return request("DELETE", `/mcp/feedback/${id}`);
}

export function bulkDeleteMCPFeedback(ids: string[]): Promise<{ deleted: number; ids: string[] }> {
  return request("POST", "/mcp/feedback/bulk-delete", { ids });
}
