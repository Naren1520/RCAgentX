import Link from "next/link";
import type { ReactNode } from "react";

const link = "underline underline-offset-4 hover:text-ink";

/** Page footer with the legal links. Optional children sit to the left. */
export function SiteFooter({ children }: { children?: ReactNode }) {
  return (
    <footer className="flex flex-wrap items-center justify-between gap-x-6 gap-y-2 border-t border-line bg-stone px-5 py-6 text-sm text-moss sm:px-8">
      <p>{children}</p>
      <nav aria-label="Legal" className="flex gap-5">
        <Link href="/privacy" className={link}>
          Privacy
        </Link>
        <Link href="/terms" className={link}>
          Terms
        </Link>
      </nav>
    </footer>
  );
}
