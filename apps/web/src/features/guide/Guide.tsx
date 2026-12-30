import { AuthSwitch } from "@/features/site/AuthSwitch";
import Link from "next/link";
import type { ReactNode } from "react";

import { PageIntro } from "@/features/site/PageShell";
import { Reveal } from "@/features/site/Reveal";
import { LinkButton } from "@/shared/ui/controls";

const a = "font-semibold text-ink underline underline-offset-4";

const steps: { title: string; body: ReactNode; note?: string }[] = [
  {
    title: "Create your account",
    body: (
      <>
        <Link href="/signup" className={a}>
          Sign up
        </Link>{" "}
        with an email address and a password, then open the confirmation link we email you.
      </>
    ),
  },
  {
    title: "Install the laptop app",
    body: (
      <>
        On the laptop where your coding agents run,{" "}
        <Link href="/download" className={a}>
          download the app
        </Link>{" "}
        and open it. It installs for your user only and needs no administrator password.
      </>
    ),
    note: "At least one agent, such as Claude Code, must already be installed and signed in on that laptop.",
  },
  {
    title: "Link the laptop to your account",
    body: "In the app choose Sign in. Your browser opens this site and shows a short code. Check that it matches the code in the app and confirm. Your password is never typed into the app.",
    note: "A code is valid for ten minutes.",
  },
  {
    title: "Pick a project folder",
    body: "Choose the folder your agents should work in. They are started inside it and it is the only place they may change files.",
  },
  {
    title: "Choose how much agents may do",
    body: "Read only lets agents read and answer. Ask me first sends every command and file change to your phone for a yes or no. Allow changes lets them edit files in the project folder without asking.",
    note: "This is set on the laptop and cannot be changed from anywhere else.",
  },
  {
    title: "Switch it on",
    body: "Flip the switch in the app. The laptop now shows as online in your account. Leave it awake and connected to the internet.",
  },
  {
    title: "Open it on your phone",
    body: (
      <>
        <Link href="/login" className={a}>
          Sign in
        </Link>{" "}
        on your phone, choose the laptop, choose an agent and type a task. You see the agent&rsquo;s work appear as it happens.
      </>
    ),
  },
  {
    title: "Answer when it asks",
    body: "In Ask me first mode a card appears when the agent wants to act. It shows the exact command or change. Allow it once, or refuse. With no answer in four minutes it is refused.",
  },
  {
    title: "Or call it",
    body: "Press Call in a session to talk instead of type. Ask what happened and give the next task out loud. A call can start work but can never approve an action.",
  },
  {
    title: "When you are done",
    body: "Switch the app off and the laptop is unreachable. To cut a laptop off for good, remove it from your laptops list; it loses access at once.",
  },
];

export function Guide() {
  return (
    <>
      <PageIntro title="From nothing to your first task, in ten steps">
        Follow these in order the first time. It takes a few minutes, and after that you only need the last four.
      </PageIntro>

      <section className="mx-auto max-w-6xl px-5 py-16 sm:px-8 md:py-24">
        <ol className="flex flex-col">
          {steps.map((step, i) => (
            <Reveal
              as="li"
              key={step.title}
              from={i % 2 === 0 ? "left" : "right"}
              className="grid gap-x-8 gap-y-2 border-t border-line py-8 md:grid-cols-[5rem_1fr_1.4fr]"
            >
              <p className="font-display text-5xl leading-none font-bold">{i + 1}</p>
              <h2 className="text-2xl">{step.title}</h2>
              <div className="max-w-[60ch]">
                <p className="text-moss">{step.body}</p>
                {step.note && <p className="mt-3 border-l-2 border-signal pl-3 text-sm">{step.note}</p>}
              </div>
            </Reveal>
          ))}
        </ol>
      </section>

      <section className="border-t border-line bg-signal">
        <Reveal from="zoom" className="mx-auto flex max-w-6xl flex-col items-start gap-6 px-5 py-14 sm:px-8 md:flex-row md:items-center md:justify-between">
          <h2 className="max-w-[22ch] text-3xl sm:text-4xl">Ready to try it?</h2>
          <div className="flex flex-wrap gap-3">
            <AuthSwitch
              signedOut={<LinkButton href="/signup">Create an account</LinkButton>}
              signedIn={<LinkButton href="/app">Open your laptops</LinkButton>}
            />
            <LinkButton href="/docs" variant="quiet">
              Read the documentation
            </LinkButton>
          </div>
        </Reveal>
      </section>
    </>
  );
}
