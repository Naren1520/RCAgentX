const ink = "var(--color-ink)";
const paper = "var(--color-paper)";
const signal = "var(--color-signal)";
const line = "var(--color-line)";

const word = "mx-auto block w-fit cursor-default transition-transform duration-200 motion-safe:hover:scale-105 motion-safe:hover:rotate-0";

/** A laptop left at a desk, still busy: a mug beside it and a line of work on the screen. */
function DeskLaptop({ className }: { className: string }) {
  return (
    <svg aria-hidden viewBox="0 0 260 220" className={className}>
      <path d="M14 30L236 18L250 190L26 204Z" fill={signal} />
      <rect x="50" y="44" width="160" height="104" rx="8" fill={ink} />
      <path d="M66 70h70M66 90h104M66 110h52" stroke={line} strokeWidth="8" strokeLinecap="round" />
      <rect x="126" y="102" width="10" height="16" fill={signal} className="animate-pulse" />
      <path d="M34 148h192l16 24a6 6 0 0 1-5 9H23a6 6 0 0 1-5-9z" fill={paper} stroke={ink} strokeWidth="4" />
    </svg>
  );
}

/** The phone it went to, mid-wave. */
function PocketPhone({ className }: { className: string }) {
  return (
    <svg aria-hidden viewBox="0 0 200 260" className={className}>
      <path d="M22 26L180 40L170 238L34 226Z" fill={signal} />
      <rect x="56" y="34" width="96" height="190" rx="18" fill={ink} />
      <rect x="64" y="44" width="80" height="170" rx="11" fill={paper} />
      <path d="M76 76h56M76 94h40" stroke={line} strokeWidth="7" strokeLinecap="round" />
      <rect x="76" y="150" width="56" height="22" rx="4" fill={signal} stroke={ink} strokeWidth="2" />
      <rect x="76" y="180" width="56" height="22" rx="4" fill="none" stroke={ink} strokeWidth="2" />
      <path d="M160 22l10-16M174 34l18-8M150 16V0" stroke={ink} strokeWidth="5" strokeLinecap="round" />
    </svg>
  );
}

/** One loud line, set crooked on purpose. Each part straightens when pointed at. */
export function BigLine() {
  return (
    <section aria-labelledby="bigline-title" className="overflow-clip border-y-2 border-ink bg-paper">
      <div className="group relative mx-auto max-w-6xl px-5 pt-10 pb-14 text-center sm:px-8 md:py-28">
        {/* A row of their own on a phone; from md up they move out to the sides of the headline. */}
        <div className="mb-8 flex items-end justify-center gap-8 md:contents">
          <DeskLaptop className="sx sx-from-left w-40 -rotate-6 transition-transform duration-300 group-hover:-rotate-12 md:absolute md:top-10 md:-left-6 md:w-44 lg:left-0 lg:w-60" />
          <PocketPhone className="sx sx-from-right w-24 rotate-6 transition-transform duration-300 group-hover:rotate-12 md:absolute md:-right-2 md:bottom-8 md:w-32 lg:right-4 lg:w-44" />
        </div>
        <h2 id="bigline-title" className="relative flex flex-col gap-2 font-display leading-[0.92] font-extrabold tracking-tight uppercase">
          <span className={`sx sx-from-left ${word} -rotate-3 text-[length:clamp(1.75rem,7vw,5rem)]`}>Stuck at the desk?</span>
          <span className={`sx sx-from-right ${word} rotate-2 bg-signal px-3 text-[length:clamp(1.3rem,3.6vw,2.4rem)]`}>more like</span>
          <span className={`sx sx-from-left ${word} -rotate-1 text-[length:clamp(2.25rem,10.5vw,8rem)]`}>out the door</span>
        </h2>
        <p className="sx sx-rise relative mx-auto mt-8 max-w-[54ch] text-base text-moss md:mt-10 md:text-lg">
          Agents take an hour to do what you asked, then wait for one yes. RCAgentX brings that question to your phone, so
          the laptop stays put and you do not.
        </p>
      </div>
    </section>
  );
}
