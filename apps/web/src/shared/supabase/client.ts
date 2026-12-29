import { createBrowserClient } from "@supabase/ssr";
import type { SupabaseClient } from "@supabase/supabase-js";
import { env } from "@/shared/env";

let client: SupabaseClient | undefined;

/** The browser's Supabase client. One instance per tab. */
export function supabase(): SupabaseClient {
  client ??= createBrowserClient(env.supabaseUrl, env.supabaseKey);
  return client;
}
