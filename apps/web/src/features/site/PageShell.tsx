import type { ReactNode } from "react";

import { BigFooter } from "./BigFooter";
import { SiteHeader } from "./SiteHeader";

/** Header, content and footer of a public page. */
export function PageShell({ children, tone = "stone" }: { children: ReactNode; tone?: "stone" | "paper" }) {
  return (
    <div className={`flex min-h-dvh flex-col ${tone === "paper" ? "bg-paper" : ""}`}>
      {/* Without JavaScript nothing would ever scroll into view, so show it all. */}
      <noscript>
        <style>{".reveal{opacity:1;transform:none}"}</style>
      </noscript>
      <SiteHeader />
      {/* Sideways reveals must not widen the page on small screens. */}
      <main className="flex-1 overflow-x-clip">{children}</main>
      <BigFooter />
    </div>
  );
}

/** The opening of a content page: its title and one or two sentences on what it is for. */
export function PageIntro({ title, children }: { title: string; children: ReactNode }) {
  return (
    <div className="border-b border-line bg-paper">
      <div className="mx-auto max-w-6xl px-5 py-12 sm:px-8 sm:py-20">
        <h1 className="max-w-[18ch] text-[clamp(2.2rem,5.5vw,4rem)] font-bold tracking-tight">{title}</h1>
        <p className="mt-5 max-w-[58ch] text-lg text-moss">{children}</p>
      </div>
    </div>
  );
}
