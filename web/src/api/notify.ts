import { request } from "./client";

export type ChannelType = "email";

export type EmailTLS = "ssl" | "starttls" | "none";

export interface EmailConfig {
  host: string;
  port: number;
  username: string;
  from: string;
  from_name: string;
  tls: EmailTLS;
}

export interface Channel {
  id: string;
  name: string;
  type: ChannelType;
  email?: EmailConfig;
  has_secret: boolean;
  enabled: boolean;
  created_at: number;
  updated_at: number;
}

export interface ChannelInput {
  name: string;
  type: ChannelType;
  secret?: string;
  email?: EmailConfig;
  enabled: boolean;
}

export interface NotifyRecipient {
  id: string;
  username: string;
  display_name: string;
  enabled: boolean;
  has_email: boolean;
}

export async function listChannels(): Promise<Channel[]> {
  const res = await request<{ items: Channel[] }>("GET", "/notify-channels");
  return res.items;
}

export async function listNotifyRecipients(): Promise<NotifyRecipient[]> {
  const res = await request<{ items: NotifyRecipient[] }>("GET", "/notify-recipients");
  return res.items;
}

export function createChannel(input: ChannelInput): Promise<Channel> {
  return request<Channel>("POST", "/notify-channels", input);
}

export function updateChannel(id: string, input: ChannelInput): Promise<Channel> {
  return request<Channel>("PUT", `/notify-channels/${id}`, input);
}

export function deleteChannel(id: string): Promise<void> {
  return request<void>("DELETE", `/notify-channels/${id}`);
}

export function testChannel(id: string, userID: string): Promise<{ ok: boolean; response: string }> {
  return request<{ ok: boolean; response: string }>("POST", `/notify-channels/${id}/test`, {
    user_id: userID,
  });
}
