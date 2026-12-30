import type { CSSProperties } from "react";

const rows = [
  { words: "Read it. Reply. Carry on.", from: "0vw", to: "-40vw" },
  { words: "Allow or refuse from anywhere.", from: "-40vw", to: "0vw" },
];

export function ScrollType() {
  return (
    <div className="overflow-clip bg-ink py-8 md:py-12">
      {rows.map((row, i) => (
        <p
          key={row.words}
          className={`sx sx-pan w-max font-display text-[clamp(3rem,11vw,10rem)] leading-none font-extrabold tracking-tighter whitespace-nowrap uppercase ${i ? "text-signal" : "text-paper"}`}
          style={{ "--sx-from": row.from, "--sx-to": row.to } as CSSProperties}
        >
          {row.words} <span aria-hidden>{row.words}</span>
        </p>
      ))}
    </div>
  );
}
