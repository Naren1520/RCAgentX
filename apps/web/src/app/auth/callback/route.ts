import { NextResponse, type NextRequest } from "next/server";
import { safeNext } from "@/shared/safe-next";
import { supabaseServer } from "@/shared/supabase/server";

/**
 * Landing point for links in Supabase emails (confirm address, reset
 * password). Exchanges the one-time code for a session cookie.
 */
export async function GET(request: NextRequest) {
  const url = request.nextUrl;
  const code = url.searchParams.get("code");
  const next = safeNext(url.searchParams.get("next"));

  if (code) {
    const supabase = await supabaseServer();
    const { error } = await supabase.auth.exchangeCodeForSession(code);
    if (!error) {
      return NextResponse.redirect(new URL(next, url.origin));
    }
  }
  return NextResponse.redirect(new URL("/login?problem=link", url.origin));
}
