"use client";

import { Logo } from "@/shared/ui/logo";
import Link from "next/link";
import { usePathname, useRouter } from "next/navigation";
import { useEffect, useState, type ReactNode } from "react";

import { supabase } from "@/shared/supabase/client";

const tabs = [
  { href: "/app", label: "Laptops" },
  { href: "/app/account", label: "Plan and usage" },
];

/**
 * The bar across the top of every signed-in page: where you are, who is
 * signed in, and the way out. `children` is a slot for a short status, such
 * as "Reconnecting".
 */
export function AppHeader({ children }: { children?: ReactNode }) {
  const pathname = usePathname();
  const router = useRouter();
  const [email, setEmail] = useState("");

  useEffect(() => {
    let cancelled = false;
    supabase()
      .auth.getSession()
      .then(({ data }) => {
        if (!cancelled) setEmail(data.session?.user.email ?? "");
      });
    return () => {
      cancelled = true;
    };
  }, []);

  async function signOut() {
    await supabase().auth.signOut();
    router.replace("/login");
  }

  // The account tab also covers the pages under it, such as an invoice.
  const active = (href: string) => (href === "/app" ? pathname === "/app" : pathname.startsWith(href));

  return (
    // Named so a page change leaves the bar where it is (see "Page transitions" in globals.css).
    <header
      className="flex items-stretch justify-between gap-3 bg-ink px-4 text-paper sm:px-6 print:hidden"
      style={{ viewTransitionName: "app-header" }}
    >
      <div className="flex min-w-0 items-stretch gap-3 sm:gap-8">
        <Link href="/" className="flex items-center gap-2 py-3 font-display text-lg font-bold tracking-tight">
          <Logo />
          <span className="max-sm:sr-only">RCAgentX</span>
        </Link>
        <nav aria-label="Account" className="flex items-stretch gap-1">
          {tabs.map((tab) => (
            <Link
              key={tab.href}
              href={tab.href}
              aria-current={active(tab.href) ? "page" : undefined}
              className={`flex items-center border-b-[3px] px-2 pt-[3px] text-[0.95rem] font-semibold whitespace-nowrap sm:px-3 ${
                active(tab.href) ? "border-signal text-paper" : "border-transparent text-line hover:text-paper"
              }`}
            >
              {tab.label}
            </Link>
          ))}
        </nav>
      </div>
      <div className="flex min-w-0 items-center gap-4 text-sm">
        {children}
        {email && <span className="truncate text-line max-lg:hidden">{email}</span>}
        <button
          onClick={signOut}
          className="rounded-control border border-moss px-3 py-1.5 font-semibold whitespace-nowrap hover:border-paper"
        >
          Sign out
        </button>
      </div>
    </header>
  );
}
