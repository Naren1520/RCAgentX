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
 *
 * Both versions are always in the page, one on top of the other in the same
 * grid cell, and only one can be seen or used. The cell is therefore as big
 * as the bigger version from the first paint, and swapping moves nothing
 * around it. `layout` arranges the contents of each version; by default a
 * single button fills the cell, so both versions are the same size.
 */
export function AuthSwitch({
  signedOut,
  signedIn,
  layout = "grid",
}: {
  signedOut: ReactNode;
  signedIn: ReactNode;
  layout?: string;
}) {
  const [isSignedIn, setSignedIn] = useState(false);

  useEffect(() => {
    let live = true;
    const auth = supabase().auth;
    auth
      .getSession()
      .then(({ data }) => {
        if (live) setSignedIn(Boolean(data.session));
      })
      .catch(() => {
        // The session could not be read: the signed-out buttons stay, and they still work.
      });
    // Signing in or out in another tab updates this one too.
    const { data } = auth.onAuthStateChange((_event, session) => setSignedIn(Boolean(session)));
    return () => {
      live = false;
      data.subscription.unsubscribe();
    };
  }, []);

  const layer = (shown: boolean, content: ReactNode) => (
    <div inert={!shown} aria-hidden={!shown} className={`col-start-1 row-start-1 ${layout} ${shown ? "" : "invisible"}`}>
      {content}
    </div>
  );

  return (
    <div className="inline-grid">
      {layer(!isSignedIn, signedOut)}
      {layer(isSignedIn, signedIn)}
    </div>
  );
}
