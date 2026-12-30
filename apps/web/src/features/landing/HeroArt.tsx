const ink = "var(--color-ink)";
const paper = "var(--color-paper)";
const signal = "var(--color-signal)";
const moss = "var(--color-moss)";
const line = "var(--color-line)";

function Screw({ x, y }: { x: number; y: number }) {
  return (
    <g transform={`translate(${x} ${y})`}>
      <circle r="11" fill={paper} stroke={ink} strokeWidth="3" />
      <path d="M-5 -5L5 5M5 -5L-5 5" stroke={ink} strokeWidth="3" />
    </g>
  );
}

export function HeroArt() {
  return (
    <svg
      role="img"
      aria-label="A laptop running a coding agent, wired to a phone that shows the agent asking for permission"
      viewBox="0 0 620 500"
      className="h-auto w-full font-mono"
    >
      <style>{"@keyframes hero-flow{to{stroke-dashoffset:-48}}.hero-flow{animation:hero-flow 1.2s linear infinite}"}</style>

      <path d="M40 40L570 22L598 240L580 462L330 452L322 478L52 466L60 300L24 292Z" fill={signal} />
      <Screw x={66} y={66} />
      <Screw x={548} y={52} />
      <Screw x={84} y={438} />

      <g stroke={ink} strokeWidth="4" fill={paper}>
        <path d="M96 366h58v38a20 20 0 0 1-20 20h-18a20 20 0 0 1-20-20z" />
        <path d="M154 376h8a13 13 0 0 1 0 26h-8" fill="none" />
        <path d="M112 352c-10-12 10-16 0-30M136 352c-10-12 10-16 0-30" fill="none" />
      </g>

      <rect x="92" y="78" width="344" height="222" rx="10" fill={ink} />
      <rect x="104" y="90" width="320" height="198" fill={ink} stroke={moss} strokeWidth="2" />
      <g fontSize="14">
        <text x="120" y="120" fill={paper}>&gt; finish the invoice export</text>
        <text x="120" y="150" fill={line}>Edit  billing/export.go</text>
        <text x="120" y="174" fill={line}>Bash  go test ./billing/...</text>
        <text x="120" y="198" fill={signal}>41 passed</text>
        <text x="120" y="228" fill={line}>Bash  npm run db:migrate</text>
        <text x="120" y="252" fill={signal}>Asking your phone…</text>
      </g>
      <rect x="120" y="264" width="9" height="14" fill={paper} className="animate-pulse" />
      <path d="M62 300h404l22 30a8 8 0 0 1-7 12H47a8 8 0 0 1-7-12z" fill={paper} stroke={ink} strokeWidth="4" />
      <path d="M224 300h80v10h-80z" fill={ink} />

      <path d="M264 342v50c0 46 60 46 110 32s58-20 62-20" fill="none" stroke={ink} strokeWidth="18" strokeLinecap="round" />
      <path d="M264 342v50c0 46 60 46 110 32s58-20 62-20" fill="none" stroke={signal} strokeWidth="6" strokeDasharray="10 14" className="hero-flow" />

      <rect x="426" y="156" width="160" height="300" rx="26" fill={ink} />
      <rect x="436" y="168" width="140" height="276" rx="18" fill={paper} />
      <rect x="480" y="176" width="52" height="8" rx="4" fill={ink} />
      <g fill={ink} fontSize="11.5">
        <text x="448" y="216" fontWeight="700">Claude Code asks</text>
        <text x="448" y="234">to run a command</text>
        <rect x="446" y="248" width="120" height="30" fill={line} />
        <text x="452" y="267">db:migrate</text>
        <rect x="446" y="352" width="120" height="34" rx="4" fill={signal} />
        <text x="506" y="373" textAnchor="middle" fontWeight="700">Allow once</text>
        <rect x="446" y="394" width="120" height="34" rx="4" fill="none" stroke={ink} strokeWidth="2" />
        <text x="506" y="415" textAnchor="middle">Do not allow</text>
      </g>
      <path d="M448 298h104M448 312h84M448 326h96" stroke={line} strokeWidth="6" strokeLinecap="round" />
    </svg>
  );
}
