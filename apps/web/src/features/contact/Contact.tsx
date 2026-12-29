import Link from "next/link";

import { legal } from "@/features/legal/site";
import { PageIntro } from "@/features/site/PageShell";
import { Reveal } from "@/features/site/Reveal";

import { ContactPanel } from "./ContactPanel";

const reasons = [
  {
    title: "Help with the product",
    body: "Something is not working, or you are not sure how to do something. Say which laptop system you use and what you saw on screen."
  },
  {
    title: "Your account and billing",
    body: "Questions about a plan, a payment or an invoice, or a request to see or delete the data we hold about you."
  },
  {
    title: "Security reports",
    body: "If you have found a way to reach a laptop or an account that is not yours, please tell us before telling anyone else. We will reply quickly."
  },
];

export function Contact() {
  return (
    <>
      <PageIntro title="Talk to us">
        Ask the assistant about {legal.product} and get an answer straight away, or write to the person who builds it.
      </PageIntro>

      <section className="mx-auto grid max-w-6xl gap-10 px-5 py-16 sm:px-8 md:grid-cols-[1fr_1.3fr] md:py-24">
        <Reveal from="left">
          <h2 className="font-sans text-sm font-semibold tracking-normal text-moss">Email</h2>
          <a
            href={`mailto:${legal.contactEmail}`}
            className="mt-2 block font-display text-[clamp(1.15rem,2.3vw,1.7rem)] font-bold [overflow-wrap:anywhere] underline decoration-signal decoration-4 underline-offset-8 hover:decoration-ink"
          >
            {legal.contactEmail}
          </a>
          <p className="mt-6 max-w-[40ch] text-moss">
            We answer in the order messages arrive. Requests about your data are acted on within {legal.requestDays} days.
          </p>
          <ul className="mt-10 flex flex-col border-t border-ink">
            {reasons.map((r) => (
              <li key={r.title} className="border-b border-line py-5">
                <h3 className="text-lg">{r.title}</h3>
                <p className="mt-1.5 max-w-[46ch] text-moss">{r.body}</p>
              </li>
            ))}
          </ul>
        </Reveal>

        <Reveal from="right" delay={120}>
          <ContactPanel to={legal.contactEmail} />
        </Reveal>
      </section>

      <section className="border-t border-line bg-paper">
        <Reveal className="mx-auto max-w-6xl px-5 py-12 sm:px-8">
          <h2 className="text-2xl">Before you write</h2>
          <p className="mt-3 max-w-[62ch] text-moss">
            Many questions are answered in the{" "}
            <Link href="/guide" className="font-semibold text-ink underline underline-offset-4">
              getting started guide
            </Link>{" "}
            and in the{" "}
            <Link href="/docs#troubleshooting" className="font-semibold text-ink underline underline-offset-4">
              troubleshooting section
            </Link>{" "}
            of the documentation.
          </p>
        </Reveal>
      </section>
    </>
  );
}
