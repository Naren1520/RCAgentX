import type { ReactNode } from "react";

import { agents, modes, questions, steps } from "@/features/landing/content";
import { ApprovalMock, TranscriptMock, VoiceMock } from "@/features/landing/Mocks";
import { PageShell } from "@/features/site/PageShell";
import { Reveal } from "@/features/site/Reveal";
import { LinkButton } from "@/shared/ui/controls";

const wrap = "mx-auto max-w-6xl px-5 sm:px-8";

/** One capability: words on one side, a picture of it on the other. */
function Feature({ title, children, picture, flip = false }: { title: string; children: ReactNode; picture: ReactNode; flip?: boolean }) {
  return (
    <div className="grid items-center gap-8 md:grid-cols-2 md:gap-14">
      <Reveal from={flip ? "right" : "left"} className={flip ? "md:order-2" : ""}>
        <h3 className="text-2xl sm:text-3xl">{title}</h3>
        <div className="mt-4 flex max-w-[54ch] flex-col gap-3 text-moss">{children}</div>
      </Reveal>
      <Reveal from={flip ? "left" : "right"} delay={120} className={flip ? "md:order-1" : ""}>
        {picture}
      </Reveal>
    </div>
  );
}

export default function Home() {
  return (
    <PageShell>
        <section className={`${wrap} grid gap-10 pt-10 pb-16 md:grid-cols-[1.1fr_1fr] md:items-end md:pt-20`}>
          <div>
            <h1 className="text-[clamp(2.4rem,6vw,4.25rem)] font-bold tracking-tight">Your agent is still working. You don’t have to sit there.</h1>
            <p className="mt-6 max-w-[52ch] text-lg text-moss">
              RCAgentX connects the coding agents on your laptop to your phone. Ask what got done, read the answer, and
              send the next task, from wherever you went.
            </p>
            <div className="mt-8 flex flex-wrap gap-3">
              <LinkButton href="/signup" variant="signal">
                Create an account
              </LinkButton>
              <LinkButton href="/download" variant="quiet">
                Get the laptop app
              </LinkButton>
            </div>
          </div>
          <TranscriptMock />
        </section>

        <section aria-labelledby="agents-title" className="border-y border-line bg-paper">
          <Reveal className={`${wrap} py-10`}>
            <h2 id="agents-title" className="text-xl">
              Works with the agents you already run
            </h2>
            <ul className="mt-5 flex flex-wrap gap-2 text-sm">
              {agents.ready.map((name) => (
                <li key={name} className="flex items-center gap-2 rounded-control bg-ink px-3 py-1.5 font-semibold text-paper">
                  <span aria-hidden className="size-2 bg-signal" />
                  {name}
                </li>
              ))}
              {agents.experimental.map((name) => (
                <li key={name} className="rounded-control border border-line px-3 py-1.5">
                  {name}
                </li>
              ))}
            </ul>
            <p className="mt-4 text-sm text-moss">Claude Code is fully supported. The others are experimental.</p>
          </Reveal>
        </section>

        <section aria-labelledby="phone-title" className={`${wrap} py-16 md:py-24`}>
          <Reveal>
            <h2 id="phone-title" className="max-w-[20ch] text-3xl sm:text-5xl">
              What you can do from your phone
            </h2>
          </Reveal>
          <div className="mt-12 flex flex-col gap-16 md:mt-20 md:gap-28">
            <Feature title="See what got done, in plain words" picture={<TranscriptMock />}>
              <p>Open the session and read what the agent did: the commands it ran, the files it touched, and its own summary.</p>
              <p>Then type the next task. It starts on your laptop straight away, in the same conversation.</p>
            </Feature>
            <Feature title="Say yes or no before it acts" picture={<ApprovalMock />} flip>
              <p>Set the laptop to ask first, and every command or file change waits for you. You see exactly what it wants to do.</p>
              <p>Allow it once, or refuse. If you do not answer in four minutes, the answer is no.</p>
            </Feature>
            <Feature title="Or just call and ask" picture={<VoiceMock />}>
              <p>Start a voice call from the site and talk to your laptop. Ask what happened, hear a short answer, and give the next task out loud.</p>
              <p>A call can start work, but it can never approve an action. That always takes a tap.</p>
            </Feature>
          </div>
        </section>

        <section aria-labelledby="steps-title" className="border-y border-line bg-paper">
          <div className={`${wrap} py-16`}>
            <Reveal>
              <h2 id="steps-title" className="text-3xl sm:text-4xl">
                Three steps, about two minutes
              </h2>
            </Reveal>
            <ol className="mt-10 grid gap-8 md:grid-cols-3">
              {steps.map((step, i) => (
                <Reveal as="li" key={step.title} from="zoom" delay={i * 140} className="border-t-2 border-ink pt-4">
                  <p className="font-display text-4xl font-bold">{i + 1}</p>
                  <h3 className="mt-3 text-xl">{step.title}</h3>
                  <p className="mt-2 text-moss">{step.body}</p>
                  <p className="mt-4 overflow-x-auto bg-stone px-3 py-2 font-mono text-sm whitespace-nowrap">{step.command}</p>
                </Reveal>
              ))}
            </ol>
          </div>
        </section>

        <section aria-labelledby="modes-title" className={`${wrap} py-16 md:py-24`}>
          <Reveal className="grid gap-4 md:grid-cols-2 md:items-end">
            <h2 id="modes-title" className="text-3xl sm:text-4xl">
              You decide how much an agent may do
            </h2>
            <p className="text-moss">
              The choice is made in the laptop app, on the laptop itself. It cannot be changed from a phone, a browser or a
              voice call.
            </p>
          </Reveal>
          <ul className="mt-10 grid gap-4 md:grid-cols-3">
            {modes.map((mode, i) => (
              <Reveal as="li" key={mode.name} from={i === 0 ? "left" : i === 2 ? "right" : "up"} delay={i * 100} className="border border-ink bg-paper p-6">
                <p className="text-sm text-moss">{mode.note}</p>
                <h3 className="mt-2 text-2xl">{mode.name}</h3>
                <p className="mt-3 text-moss">{mode.body}</p>
              </Reveal>
            ))}
          </ul>
        </section>

        <section aria-labelledby="privacy-title" className="bg-ink text-paper">
          <div className={`${wrap} scroll-zoom grid origin-top gap-10 py-16 md:grid-cols-2 md:py-24`}>
            <div>
              <h2 id="privacy-title" className="text-3xl sm:text-4xl">
                What stays on your laptop
              </h2>
              <p className="mt-4 max-w-[52ch] text-line">Remote access to a machine with your code on it deserves plain answers, so here they are.</p>
            </div>
            <dl className="flex flex-col gap-6">
              <div className="border-l-2 border-signal pl-4">
                <dt className="font-semibold">Your code and conversations</dt>
                <dd className="mt-1 text-line">Transcripts are saved on the laptop. Our servers pass messages along and do not store them.</dd>
              </div>
              <div className="border-l-2 border-signal pl-4">
                <dt className="font-semibold">Your agent logins</dt>
                <dd className="mt-1 text-line">Agents keep running under the accounts already signed in on the laptop. We never see those keys.</dd>
              </div>
              <div className="border-l-2 border-signal pl-4">
                <dt className="font-semibold">The network door</dt>
                <dd className="mt-1 text-line">The laptop connects outward and accepts no incoming connections. Remove it from your account and it is cut off at once.</dd>
              </div>
            </dl>
          </div>
        </section>

        <section aria-labelledby="faq-title" className={`${wrap} grid gap-8 py-16 md:grid-cols-[1fr_1.6fr] md:py-24`}>
          <Reveal from="left">
            <h2 id="faq-title" className="text-3xl sm:text-4xl">
              Questions people ask first
            </h2>
          </Reveal>
          <Reveal from="right" className="border-t border-ink">
            {questions.map((item) => (
              <details key={item.q} className="group border-b border-line">
                <summary className="flex cursor-pointer list-none items-center justify-between gap-4 py-4 font-semibold [&::-webkit-details-marker]:hidden">
                  {item.q}
                  <span aria-hidden className="font-mono text-lg leading-none transition-transform duration-200 group-open:rotate-45">
                    +
                  </span>
                </summary>
                <p className="max-w-[62ch] pb-5 text-moss">{item.a}</p>
              </details>
            ))}
          </Reveal>
        </section>

        <section aria-labelledby="start-title" className="border-t border-line bg-signal">
          <Reveal from="zoom" className={`${wrap} flex flex-col items-start gap-6 py-14 md:flex-row md:items-center md:justify-between`}>
            <h2 id="start-title" className="max-w-[22ch] text-3xl sm:text-4xl">
              Leave the laptop running. Take the work with you.
            </h2>
            <div className="flex flex-wrap gap-3">
              <LinkButton href="/signup">Create an account</LinkButton>
              <LinkButton href="/download" variant="quiet">
                Get the laptop app
              </LinkButton>
            </div>
          </Reveal>
        </section>
    </PageShell>
  );
}
