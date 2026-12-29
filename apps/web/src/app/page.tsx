import { LinkButton, Wordmark } from "@/shared/ui/controls";
import { SiteFooter } from "@/shared/ui/SiteFooter";

const steps = [
  {
    title: "Install the app on your laptop",
    body: "One small app. It connects outward, so it works on any Wi-Fi with no ports to open.",
    command: "RCAgentX-Setup.exe",
  },
  {
    title: "Sign in and confirm the code",
    body: "The app opens this site in your browser. Confirm the code matches and the laptop is linked to your account.",
    command: "K7QM 2XPD",
  },
  {
    title: "Switch it on and go",
    body: "Pick a project folder and flip the switch. Your agents are now reachable from your phone.",
    command: "On: reachable from your account",
  },
];

export default function Home() {
  return (
    <div className="flex min-h-dvh flex-col">
      <header className="flex items-center justify-between px-5 py-4 sm:px-8">
        <Wordmark />
        <nav className="flex items-center gap-2">
          <LinkButton href="/login" variant="quiet">
            Sign in
          </LinkButton>
        </nav>
      </header>

      <main className="flex-1">
        <section className="mx-auto grid max-w-6xl gap-10 px-5 pt-10 pb-16 sm:px-8 md:grid-cols-[1.1fr_1fr] md:items-end md:pt-20">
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

          {/* A real exchange, as it appears in the app. */}
          <figure className="border border-ink bg-paper">
            <figcaption className="flex items-center gap-2 border-b border-ink px-4 py-2.5 text-sm font-semibold">
              <span aria-hidden className="size-2.5 bg-signal outline outline-1 outline-ink" />
              Work laptop, Claude Code
            </figcaption>
            <ol className="flex flex-col gap-4 p-4 text-[0.95rem]">
              <li className="ml-auto max-w-[85%] rounded-control bg-ink px-3.5 py-2.5 text-paper">Did the invoice export get finished?</li>
              <li className="border-l-2 border-line pl-3 font-mono text-[0.8rem] text-moss">
                <span className="font-semibold text-ink">Bash</span> go test ./billing/...
              </li>
              <li>
                The export is written and 39 of 41 tests pass. The two failures are both in the currency rounding for
                JPY invoices, which the old code rounded to two decimals.
              </li>
              <li className="ml-auto max-w-[85%] rounded-control bg-ink px-3.5 py-2.5 text-paper">Fix the rounding, then run them again.</li>
              <li className="flex items-center gap-2 text-sm text-moss">
                <span aria-hidden className="size-2.5 bg-signal outline outline-1 outline-ink" />
                Working…
              </li>
            </ol>
          </figure>
        </section>

        <section className="border-y border-line bg-paper">
          <div className="mx-auto max-w-6xl px-5 py-14 sm:px-8">
            <h2 className="text-3xl">Three steps, about two minutes</h2>
            <ol className="mt-8 grid gap-8 md:grid-cols-3">
              {steps.map((step, i) => (
                <li key={step.title} className="border-t-2 border-ink pt-4">
                  <p className="font-display text-4xl font-bold">{i + 1}</p>
                  <h3 className="mt-3 text-xl">{step.title}</h3>
                  <p className="mt-2 text-moss">{step.body}</p>
                  <p className="mt-4 overflow-x-auto bg-stone px-3 py-2 font-mono text-sm whitespace-nowrap">{step.command}</p>
                </li>
              ))}
            </ol>
          </div>
        </section>

        <section className="mx-auto grid max-w-6xl gap-10 px-5 py-14 sm:px-8 md:grid-cols-2">
          <div>
            <h2 className="text-3xl">What stays on your laptop</h2>
            <p className="mt-4 max-w-[58ch] text-moss">
              Remote access to a machine with your code on it deserves plain answers, so here they are.
            </p>
          </div>
          <dl className="flex flex-col gap-6">
            <div>
              <dt className="font-semibold">Your code and conversations</dt>
              <dd className="mt-1 text-moss">Transcripts are saved on the laptop. Our servers pass messages along and do not store them.</dd>
            </div>
            <div>
              <dt className="font-semibold">Your agent logins</dt>
              <dd className="mt-1 text-moss">Agents keep running under the accounts already signed in on the laptop. We never see those keys.</dd>
            </div>
            <div>
              <dt className="font-semibold">The decision to allow edits</dt>
              <dd className="mt-1 text-moss">
                Agents are read-only unless you choose otherwise in the app, on the laptop itself: either let them make changes, or have them ask you on your phone before each one. That choice cannot be made remotely.
              </dd>
            </div>
          </dl>
        </section>
      </main>

      <SiteFooter>Works with Claude Code today. Codex, Kiro, Gemini CLI, Cursor CLI, GitHub Copilot CLI and others are experimental.</SiteFooter>
    </div>
  );
}
