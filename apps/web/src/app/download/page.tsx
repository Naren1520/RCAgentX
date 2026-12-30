import type { Metadata } from "next";
import Link from "next/link";
import { DownloadOptions } from "@/features/download/DownloadOptions";
import { downloadBase } from "@/features/download/builds";
import { PageShell } from "@/features/site/PageShell";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = {
  title: "Get the laptop app",
  description: "Install RCAgentX on the laptop your coding agents run on, then reach it from your phone.",
};

const steps = [
  {
    title: "Install it on the laptop",
    body: "Download the app and open it. It takes a few seconds and needs no administrator password.",
  },
  {
    title: "Sign in",
    body: "Choose Sign in. Your browser opens this website, where you confirm that the code matches. Your password is never typed into the app.",
  },
  {
    title: "Pick a project folder and switch it on",
    body: "Agents work only inside the folder you pick. Switch it off, or sign out, whenever you want the laptop unreachable.",
  },
];

export default function Page() {
  return (
    <PageTransition>
      <PageShell>
        <div className="mx-auto w-full max-w-6xl px-5 py-12 sm:px-8 sm:py-16">
          <div className="grid gap-12 md:grid-cols-[1.1fr_1fr]">
            <div>
              <h1 className="max-w-[16ch] text-[clamp(2.2rem,5vw,3.5rem)] font-bold tracking-tight">Put RCAgentX on your laptop</h1>
              <p className="mt-5 mb-8 max-w-[52ch] text-lg text-moss">
                A small app that sits next to the clock. While it is switched on, you can reach the coding agents on this
                laptop from your account.
              </p>
              <DownloadOptions base={downloadBase(process.env.NEXT_PUBLIC_DOWNLOAD_URL)} />
            </div>

            <div>
              <ol className="flex flex-col gap-7">
                {steps.map((step, i) => (
                  <li key={step.title} className="grid grid-cols-[2.5rem_1fr] border-t-2 border-ink pt-4">
                    <p className="font-display text-3xl leading-none font-bold">{i + 1}</p>
                    <div>
                      <h2 className="text-xl">{step.title}</h2>
                      <p className="mt-1.5 text-moss">{step.body}</p>
                    </div>
                  </li>
                ))}
              </ol>

              <h2 className="mt-12 text-2xl">What it can and cannot do</h2>
              <dl className="mt-4 flex flex-col gap-5">
                <div>
                  <dt className="font-semibold">It reaches one folder</dt>
                  <dd className="mt-1 text-moss">Agents are started inside the project folder you pick, and read-only unless you allow changes in the app.</dd>
                </div>
                <div>
                  <dt className="font-semibold">It keeps its key in your system’s password vault</dt>
                  <dd className="mt-1 text-moss">Signing out, or removing the laptop on this website, ends its access straight away.</dd>
                </div>
                <div>
                  <dt className="font-semibold">It is easy to remove</dt>
                  <dd className="mt-1 text-moss">Uninstall it like any other app. That signs the laptop out and deletes what the app saved.</dd>
                </div>
              </dl>
            </div>
          </div>
          <p className="mt-12 border-t border-line pt-5 text-moss">
            Already installed it?{" "}
            <Link href="/pair" className="font-semibold text-ink underline underline-offset-4">
              Enter the code from the app
            </Link>
            .
          </p>
        </div>
      </PageShell>
    </PageTransition>
  );
}
