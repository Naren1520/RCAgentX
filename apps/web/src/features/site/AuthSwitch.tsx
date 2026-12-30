"use client";

import { useEffect, useState, type ReactNode } from "react";
import { supabase } from "@/shared/supabase/client";

/**
 * Shows `signedOut` to a visitor and `signedIn` to someone who already has a
 * session, so a public page never asks a signed-in person to sign in.
 *
 * The page is sent with the signed-out version, which is right for most
 * visitors and for search engines, and swaps once the browser's own session
 * has been read. This only picks which buttons to show: the pages behind
 * them are still protected on the server.
 */
export function AuthSwitch({ signedOut, signedIn }: { signedOut: ReactNode; signedIn: ReactNode }) {
  const [isSignedIn, setSignedIn] = useState(false);

  useEffect(() => {
    let live = true;
    const auth = supabase().auth;
    auth.getSession().then(({ data }) => {
      if (live) setSignedIn(Boolean(data.session));
    });
    // Signing in or out in another tab updates this one too.
    const { data } = auth.onAuthStateChange((_event, session) => setSignedIn(Boolean(session)));
    return () => {
      live = false;
      data.subscription.unsubscribe();
    };
  }, []);

  return <>{isSignedIn ? signedIn : signedOut}</>;
}
