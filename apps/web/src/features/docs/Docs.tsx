import Link from "next/link";

import { PageIntro } from "@/features/site/PageShell";
import { Reveal } from "@/features/site/Reveal";

import { topics } from "./topics";

export function Docs() {
  return (
    <>
      <PageIntro title="Documentation">
        How each part of RCAgentX behaves, in short entries you can jump straight to. New here? Start with the{" "}
        <Link href="/guide" className="font-semibold text-ink underline underline-offset-4">
          getting started guide
        </Link>
        .
      </PageIntro>

      <div className="mx-auto grid max-w-6xl gap-10 px-5 py-12 sm:px-8 md:grid-cols-[15rem_1fr] md:py-20">
        <nav aria-label="Topics" className="md:sticky md:top-24 md:self-start">
          <h2 className="font-sans text-sm font-semibold tracking-normal text-moss">On this page</h2>
          <ol className="mt-3 flex flex-col border-l border-line text-[0.95rem]">
            {topics.map((t) => (
              <li key={t.id}>
                <a href={`#${t.id}`} className="-ml-px block border-l-2 border-transparent py-1.5 pl-4 hover:border-ink hover:font-semibold">
                  {t.title}
                </a>
              </li>
            ))}
          </ol>
        </nav>

        <div className="flex min-w-0 flex-col gap-16">
          {topics.map((t) => (
            <Reveal as="section" key={t.id} className="scroll-mt-24">
              {/* The id sits on the heading so a link lands with the title in view. */}
              <h2 id={t.id} className="scroll-mt-24 text-3xl">
                {t.title}
              </h2>
              <p className="mt-2 text-lg text-moss">{t.summary}</p>
              <dl className="mt-6 border-t border-ink">
                {t.points.map((p) => (
                  <div key={p.term} className="grid gap-x-8 gap-y-1 border-b border-line py-4 sm:grid-cols-[14rem_1fr]">
                    <dt className="font-semibold">{p.term}</dt>
                    <dd className="max-w-[62ch] text-moss">{p.text}</dd>
                  </div>
                ))}
              </dl>
            </Reveal>
          ))}
        </div>
      </div>
    </>
  );
}
