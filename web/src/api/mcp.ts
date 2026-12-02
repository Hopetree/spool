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
