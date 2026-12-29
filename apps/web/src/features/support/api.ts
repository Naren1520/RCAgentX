import { request } from "@/shared/api";
import { supabase } from "@/shared/supabase/client";

export type ChatInfo = { name: string; email: string; created_at: string };
export type ChatMessage = { id: number; role: "visitor" | "assistant"; body: string; show_form: boolean; created_at: string };

/** The key is the only thing that opens a chat, so it goes in a header, never in an address. */
const withKey = (key: string) => ({ Authorization: `Support ${key}` });

export async function chatEnabled(): Promise<boolean> {
  const { enabled } = await request<{ enabled: boolean }>("/v1/support");
  return enabled;
}

/**
 * Starts a chat. When the visitor happens to be signed in, their sign-in goes
 * along, and the server gives them back their earlier chat if the email
 * address is their account's.
 */
export async function startChat(name: string, email: string) {
  const { data } = await supabase().auth.getSession();
  const token = data.session?.access_token;
  return request<{ token: string; chat: ChatInfo; messages: ChatMessage[] }>("/v1/support/chats", {
    method: "POST",
    body: { name, email },
    headers: token ? { Authorization: `Bearer ${token}` } : undefined,
  });
}

export function openChat(key: string) {
  return request<{ chat: ChatInfo; messages: ChatMessage[] }>("/v1/support/chat", { headers: withKey(key) });
}

/** Sends a message and waits for the answer, which can take a while to write. */
export function sendMessage(key: string, text: string) {
  return request<{ messages: ChatMessage[] }>("/v1/support/chat/messages", {
    method: "POST",
    body: { text },
    headers: withKey(key),
    timeoutMs: 70_000,
  });
}

export function deleteChat(key: string) {
  return request<void>("/v1/support/chat", { method: "DELETE", headers: withKey(key) });
}
