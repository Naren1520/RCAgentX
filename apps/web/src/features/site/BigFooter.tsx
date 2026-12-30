import { Logo } from "@/shared/ui/logo";
import Link from "next/link";

import { legal } from "@/features/legal/site";

import { footerNav } from "./nav";

/**
 * The footer of every public page: what the product is, every page grouped
 * by purpose, and the name set large with a transcript showing through it.
 */
export function BigFooter() {
  return (
    <footer className="bg-ink text-paper">
      <div className="mx-auto grid max-w-6xl gap-12 px-5 pt-16 pb-12 sm:px-8 lg:grid-cols-[1.3fr_2fr]">
        <div>
          <p className="flex items-center gap-2 font-display text-xl font-bold">
            <Logo className="size-7" />
            {legal.product}
          </p>
          <p className="mt-4 max-w-[38ch] text-line">
            Check on the coding agents running on your laptop, and give them the next task, from your phone.
          </p>
          <p className="mt-6 text-sm text-line">
            Questions?{" "}
            <a href={`mailto:${legal.contactEmail}`} className="font-semibold text-paper underline underline-offset-4 hover:text-signal">
              {legal.contactEmail}
            </a>
          </p>
        </div>

        <nav aria-label="Site" className="grid grid-cols-2 gap-x-6 gap-y-10 sm:grid-cols-4">
          {footerNav.map((group) => (
            <div key={group.title}>
              <h2 className="font-sans text-sm font-semibold tracking-normal text-signal">{group.title}</h2>
              <ul className="mt-4 flex flex-col gap-3 text-[0.95rem]">
                {group.links.map((item) => (
                  <li key={item.href}>
                    <Link href={item.href} className="text-line underline-offset-4 hover:text-paper hover:underline">
                      {item.label}
                    </Link>
                  </li>
                ))}
              </ul>
            </div>
          ))}
        </nav>
      </div>

      <div className="mx-auto flex max-w-6xl flex-wrap justify-between gap-x-6 gap-y-2 border-t border-moss px-5 py-5 text-sm text-line sm:px-8">
        <p>
          {legal.product} is operated by{" "}
          {legal.operators.map((person, i) => (
            <span key={person.name}>
              {i > 0 ? " and " : null}
              <Link href={person.social} className="underline underline-offset-4 hover:opacity-80">
                {person.name}
              </Link>
            </span>
          ))}
          .
        </p>
        <p>Works with Claude Code. Thirteen more agents are experimental.</p>
      </div>

      {/* Decorative: the name is already at the top of the footer. */}
      <p
        aria-hidden
        className="wordmark-fill px-[2vw] pb-[3vw] text-center font-display leading-[0.95] font-extrabold tracking-[-0.045em] whitespace-nowrap select-none"
      >
        {legal.product}
      </p>
    </footer>
  );
}
