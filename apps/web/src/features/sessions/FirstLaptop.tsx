import Link from "next/link";

import { LinkButton } from "@/shared/ui/controls";

const steps = [
  {
    title: "Install the laptop app",
    body: "On the laptop where your coding agents run. It installs for your user only.",
  },
  {
    title: "Choose Sign in in the app",
    body: "Your browser opens with a short code. Check that it matches the one in the app and confirm.",
  },
  {
    title: "Switch it on",
    body: "Pick a project folder and how much agents may do, then flip the switch. The laptop appears here.",
  },
];

/** What a new account sees instead of three empty columns: how to connect a laptop. */
export function FirstLaptop() {
  return (
    <section aria-labelledby="first-laptop-title" className="flex-1 overflow-y-auto">
      <div className="mx-auto max-w-4xl px-5 py-10 sm:px-8 sm:py-16">
        <h1 id="first-laptop-title" className="max-w-[20ch] text-[clamp(1.9rem,4.5vw,3rem)] font-bold tracking-tight">
          Connect your first laptop
        </h1>
        <p className="mt-4 max-w-[56ch] text-lg text-moss">
          Nothing is paired with this account yet. It takes a few minutes, and you only do it once for each laptop.
        </p>

        <ol className="mt-10 grid gap-4 md:grid-cols-3">
          {steps.map((step, i) => (
            <li key={step.title} className="border border-ink bg-paper p-5">
              <p className="font-display text-4xl leading-none font-bold">{i + 1}</p>
              <h2 className="mt-4 text-xl">{step.title}</h2>
              <p className="mt-2 text-moss">{step.body}</p>
            </li>
          ))}
        </ol>

        <div className="mt-8 flex flex-wrap gap-3">
          <LinkButton href="/download" variant="signal">
            Get the laptop app
          </LinkButton>
          <LinkButton href="/pair" variant="quiet">
            Enter a pairing code
          </LinkButton>
        </div>
        <p className="mt-6 text-moss">
          Want every step spelled out? Read the{" "}
          <Link href="/guide" className="font-semibold text-ink underline underline-offset-4">
            getting started guide
          </Link>
          .
        </p>
      </div>
    </section>
  );
}
