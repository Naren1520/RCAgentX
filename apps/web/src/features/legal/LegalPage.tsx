import Link from "next/link";
import type { ReactNode } from "react";
import { legal } from "./site";

/** Shared frame for the privacy policy and the terms: title, date, and readable body text. */
export function LegalPage({ title, intro, children }: { title: string; intro: string; children: ReactNode }) {
  return (
    <article className="mx-auto w-full max-w-[68ch] px-5 py-12 sm:py-16">
      <h1 className="text-4xl">{title}</h1>
      <p className="mt-3 text-sm text-moss">Last updated {legal.updated}</p>
      <p className="mt-6 text-lg">{intro}</p>
      <div className="mt-4 flex flex-col">{children}</div>
      <p className="mt-12 border-t border-line pt-5 text-sm text-moss">
        Questions about this page? Write to <Mail />. See also the{" "}
        <Link href="/privacy" className="underline underline-offset-4 hover:text-ink">
          privacy policy
        </Link>{" "}
        and the{" "}
        <Link href="/terms" className="underline underline-offset-4 hover:text-ink">
          terms of use
        </Link>
        .
      </p>
    </article>
  );
}

export function Section({ title, children }: { title: string; children: ReactNode }) {
  return (
    <section className="mt-10 flex flex-col gap-3 [&_li]:ml-5 [&_li]:list-disc [&_li]:pl-1 [&_ul]:flex [&_ul]:flex-col [&_ul]:gap-2">
      <h2 className="text-2xl">{title}</h2>
      {children}
    </section>
  );
}

export function Mail() {
  return (
    <a href={`mailto:${legal.contactEmail}`} className="font-semibold underline underline-offset-4">
      {legal.contactEmail}
    </a>
  );
}
