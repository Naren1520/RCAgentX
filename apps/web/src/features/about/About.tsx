import { legal } from "@/features/legal/site";
import { PageIntro } from "@/features/site/PageShell";
import { Reveal } from "@/features/site/Reveal";
import { LinkButton } from "@/shared/ui/controls";

const principles = [
  {
    title: "Your code stays where it is",
    body: "Conversations with your agents are saved on your laptop. Our servers pass messages between your phone and your laptop and do not keep them.",
  },
  {
    title: "The laptop is in charge",
    body: "How much an agent may do is chosen on the laptop itself. Nothing on a phone, in a browser or on a voice call can raise it.",
  },
  {
    title: "No is the default",
    body: "An agent that asks and gets no answer is refused. A request that cannot be shown to you in full is refused. A laptop you remove is cut off at once.",
  },
  {
    title: "Plain words",
    body: "Every screen and every error says what happened and what to do next, without making you read a manual first.",
  },
];

export function About() {
  return (
    <>
      <PageIntro title="Built for the hours you are away from the keyboard">
        Coding agents can work for a long time without you. {legal.product} is for the moment you want to know how it is
        going, without walking back to your desk.
      </PageIntro>

      <section className="mx-auto grid max-w-6xl gap-10 px-5 py-16 sm:px-8 md:grid-cols-2 md:py-24">
        <Reveal from="left">
          <h2 className="text-3xl sm:text-4xl">Why it exists</h2>
        </Reveal>
        <Reveal from="right" className="flex max-w-[60ch] flex-col gap-4 text-moss">
          <p>
            You give an agent a task, it starts working, and then you wait. If you leave, you come back to find it finished
            an hour ago, or stopped after two minutes to ask a question nobody answered.
          </p>
          <p>
            {legal.product} keeps a line open between that laptop and your phone. You can read what the agent did, answer
            its question, and hand it the next task, by typing or by voice.
          </p>
          <p>
            It does not replace your agents and it does not run them in the cloud. They keep running on your own machine,
            under your own accounts, in your own project folder.
          </p>
        </Reveal>
      </section>

      <section className="border-y border-line bg-paper">
        <div className="mx-auto max-w-6xl px-5 py-16 sm:px-8 md:py-24">
          <Reveal>
            <h2 className="text-3xl sm:text-4xl">The rules it is built on</h2>
          </Reveal>
          <ul className="mt-10 grid gap-x-10 gap-y-8 md:grid-cols-2">
            {principles.map((p, i) => (
              <Reveal as="li" key={p.title} from="zoom" delay={i * 90} className="border-t-2 border-ink pt-4">
                <h3 className="text-xl">{p.title}</h3>
                <p className="mt-2 max-w-[52ch] text-moss">{p.body}</p>
              </Reveal>
            ))}
          </ul>
        </div>
      </section>

      <section className="mx-auto grid max-w-6xl gap-10 px-5 py-16 sm:px-8 md:grid-cols-2 md:py-24">
        <Reveal from="left">
          <h2 className="text-3xl sm:text-4xl">Who runs it</h2>
        </Reveal>
        <Reveal from="right" className="flex max-w-[60ch] flex-col gap-4 text-moss">
          <p>
            {legal.product} is built and operated by {legal.operator}, from {legal.governingLaw}. It is an independent
            product and is not affiliated with the makers of the agents it works with.
          </p>
          <p>Questions, ideas and problems are all welcome.</p>
          <div className="flex flex-wrap gap-3">
            <LinkButton href="/contact">Get in touch</LinkButton>
            <LinkButton href="/guide" variant="quiet">
              Read the guide
            </LinkButton>
          </div>
        </Reveal>
      </section>
    </>
  );
}
