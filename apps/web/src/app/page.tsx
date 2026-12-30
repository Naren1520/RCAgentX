import { AuthSwitch } from "@/features/site/AuthSwitch";
import { BigLine } from "@/features/landing/BigLine";
import { modes, questions, steps } from "@/features/landing/content";
import { Hub } from "@/features/landing/Hub";
import { HeroArt } from "@/features/landing/HeroArt";
import { ScrollType } from "@/features/landing/ScrollType";
import { Showcase } from "@/features/landing/Showcase";
import { PageShell } from "@/features/site/PageShell";
import { Reveal } from "@/features/site/Reveal";
import { LinkButton } from "@/shared/ui/controls";
import { PageTransition } from "@/shared/ui/PageTransition";

const wrap = "mx-auto max-w-6xl px-5 sm:px-8";
const heading = "text-3xl sm:text-5xl";

const actions = ["Read the project", "Change files", "Run commands"];
const allowed: Record<string, ("Yes" | "Asks you" | "No")[]> = {
  "Read only": ["Yes", "No", "No"],
  "Ask me first": ["Yes", "Asks you", "Asks you"],
  "Allow changes": ["Yes", "Yes", "No"],
};
const verdict = {
  Yes: "bg-ink text-paper",
  "Asks you": "bg-signal text-ink",
  No: "border border-line text-moss",
};

const route = [
  { place: "Your laptop", keeps: "Keeps your conversations, your code and your agent logins. It connects outward and accepts no incoming connections." },
  { place: "Our servers", keeps: "Pass messages along and do not store them. They never see your agents’ keys." },
  { place: "Your phone", keeps: "Shows what happened and sends your answer. Remove the laptop from your account and it is cut off at once." },
];

export default function Home() {
  return (
    <PageTransition>
      <PageShell>
        <section className="border-b border-line pb-14">
          <div className={`${wrap} grid items-center gap-10 pt-12 text-center lg:grid-cols-[1fr_1.05fr] lg:pt-16 lg:text-left`}>
            <div>
            <h1 className="mx-auto max-w-[17ch] text-[clamp(2.6rem,5.5vw,4.25rem)] lg:mx-0 font-bold tracking-tight text-balance">
              Your agent is still working. You don’t have to sit there.
            </h1>
            <p className="mx-auto mt-6 max-w-[52ch] text-lg text-moss lg:mx-0">
              RCAgentX connects the coding agents on your laptop to your phone. Ask what got done, read the answer, and send
              the next task, from wherever you went.
            </p>
            <div className="mt-8 flex flex-wrap justify-center gap-3 lg:justify-start">
              <AuthSwitch
                signedOut={
                  <LinkButton href="/signup" variant="signal">
                    Create an account
                  </LinkButton>
                }
                signedIn={
                  <LinkButton href="/app" variant="signal">
                    Open your laptops
                  </LinkButton>
                }
              />
              <LinkButton href="/download" variant="quiet">
                Get the laptop app
              </LinkButton>
            </div>
            <p className="mt-4 text-sm text-moss">Free plan to start. The laptop app runs on Windows, macOS and Linux.</p>
            </div>
            <div className="sx sx-sink">
              <HeroArt />
            </div>
          </div>
          <div className="mt-14 text-center">
            <Showcase />
          </div>
        </section>

        <ScrollType />

        <section aria-labelledby="hub-title" className="border-b border-line">
          <div className={`${wrap} py-16 md:py-24`}>
            <Reveal className="text-center">
              <h2 id="hub-title" className={`sx sx-zoom ${heading}`}>
                One app in the middle of it all
              </h2>
              <p className="mx-auto mt-4 mb-12 max-w-[58ch] text-moss">
                The agents you already run on one side, your phone on the other. Claude Code is fully supported; the
                others are experimental.
              </p>
            </Reveal>
            <Hub />
          </div>
        </section>

        <section aria-labelledby="steps-title" className={`${wrap} py-16 md:py-24`}>
          <Reveal>
            <h2 id="steps-title" className={`sx sx-zoom ${heading} text-center`}>
              Three steps, about two minutes
            </h2>
          </Reveal>
          {/* The cable joining the three steps: down the side on a phone, across on a wider screen. */}
          <ol className="relative mt-14 grid gap-10 before:absolute before:top-0 before:bottom-0 before:left-6 before:w-1 before:bg-ink md:grid-cols-3 md:gap-8 md:before:top-6 md:before:right-[16%] md:before:bottom-auto md:before:left-[16%] md:before:h-1 md:before:w-auto">
            {steps.map((step, i) => (
              <Reveal as="li" key={step.title} delay={i * 140} className="relative flex gap-5 md:flex-col md:items-center md:text-center">
                <p className="flex size-13 shrink-0 items-center justify-center rounded-full border-2 border-ink bg-signal font-display text-2xl font-bold">
                  {i + 1}
                </p>
                <div className="flex min-w-0 flex-1 flex-col md:items-center">
                  <h3 className="text-xl">{step.title}</h3>
                  <p className="mt-2 max-w-[36ch] text-moss">{step.body}</p>
                  <p className="mt-4 max-w-full overflow-x-auto rounded-control bg-ink px-3 py-2 font-mono text-sm whitespace-nowrap text-line md:mt-auto">
                    {step.command}
                  </p>
                </div>
              </Reveal>
            ))}
          </ol>
        </section>

        <BigLine />

        <section aria-labelledby="modes-title" className="border-b border-line bg-stone">
          <div className={`${wrap} py-16 md:py-24`}>
            <Reveal className="text-center">
              <h2 id="modes-title" className={`sx sx-zoom ${heading}`}>
                You decide how much an agent may do
              </h2>
              <p className="mx-auto mt-4 max-w-[58ch] text-moss">
                The choice is made in the laptop app, on the laptop itself. It cannot be changed from a phone, a browser or a
                voice call.
              </p>
            </Reveal>
            <ul className="mt-12 grid gap-5 md:grid-cols-3">
              {modes.map((mode, i) => (
                <Reveal as="li" key={mode.name} delay={i * 100} className="flex flex-col border-2 border-ink bg-paper p-6">
                  <h3 className="text-2xl">{mode.name}</h3>
                  <p className="mt-1 text-sm text-moss">{mode.note}</p>
                  <p className="mt-4 mb-6 text-moss">{mode.body}</p>
                  <dl className="mt-auto border-t border-line">
                    {actions.map((action, j) => (
                      <div key={action} className="flex items-center justify-between gap-3 border-b border-line py-2.5 text-sm">
                        <dt>{action}</dt>
                        <dd className={`rounded-full px-3 py-0.5 font-semibold ${verdict[allowed[mode.name][j]]}`}>
                          {allowed[mode.name][j]}
                        </dd>
                      </div>
                    ))}
                  </dl>
                </Reveal>
              ))}
            </ul>
          </div>
        </section>

        <section aria-labelledby="privacy-title" className="bg-ink text-paper">
          <div className={`${wrap} scroll-zoom origin-top py-16 md:py-24`}>
            <h2 id="privacy-title" className={`${heading} text-center`}>
              What stays on your laptop
            </h2>
            <p className="mx-auto mt-4 max-w-[58ch] text-center text-line">
              Remote access to a machine with your code on it deserves plain answers, so here they are.
            </p>
            <ol className="mt-12 grid gap-8 md:grid-cols-3 md:gap-10">
              {route.map((stop, i) => (
                <li key={stop.place} className="relative border-2 border-moss p-6">
                  <h3 className="text-xl text-signal">{stop.place}</h3>
                  <p className="mt-3 text-line">{stop.keeps}</p>
                  {i < route.length - 1 ? (
                    <span aria-hidden className="absolute top-full left-8 h-8 w-1 bg-signal md:top-9 md:left-full md:h-1 md:w-10" />
                  ) : null}
                </li>
              ))}
            </ol>
          </div>
        </section>

        <section aria-labelledby="faq-title" className={`${wrap} grid gap-8 py-16 md:grid-cols-[1fr_1.6fr] md:py-24`}>
          <Reveal from="left">
            <h2 id="faq-title" className={heading}>
              Questions people ask first
            </h2>
          </Reveal>
          <Reveal from="right" className="border-t-2 border-ink">
            {questions.map((item) => (
              <details key={item.q} className="group border-b border-line">
                <summary className="flex cursor-pointer list-none items-center justify-between gap-4 py-4 font-semibold [&::-webkit-details-marker]:hidden">
                  {item.q}
                  <span
                    aria-hidden
                    className="flex size-7 shrink-0 items-center justify-center rounded-full border-2 border-ink font-mono leading-none transition-transform duration-200 group-open:rotate-45 group-open:bg-signal"
                  >
                    +
                  </span>
                </summary>
                <p className="max-w-[62ch] pb-5 text-moss">{item.a}</p>
              </details>
            ))}
          </Reveal>
        </section>

        <section aria-labelledby="start-title" className="border-t-2 border-ink bg-signal">
          <Reveal from="zoom" className={`${wrap} flex flex-col items-center gap-8 py-20 text-center`}>
            <h2 id="start-title" className="max-w-[18ch] text-4xl text-balance sm:text-6xl">
              Leave the laptop running. Take the work with you.
            </h2>
            <div className="flex flex-wrap justify-center gap-3">
              <AuthSwitch
                signedOut={<LinkButton href="/signup">Create an account</LinkButton>}
                signedIn={<LinkButton href="/app">Open your laptops</LinkButton>}
              />
              <LinkButton href="/download" variant="quiet">
                Get the laptop app
              </LinkButton>
            </div>
          </Reveal>
        </section>
      </PageShell>
    </PageTransition>
  );
}
