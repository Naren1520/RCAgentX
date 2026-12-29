/**
 * The RCAgentX mark: the brand square holding a prompt. Yellow with ink lines.
 * It is drawn inline so it is sharp at any size and costs no request; the
 * same drawing is the tab icon (src/app/icon.png). It is decoration beside
 * the written name, so it is hidden from screen readers.
 */
export function Logo({ className = "size-6" }: { className?: string }) {
  return (
    <svg viewBox="0 0 1024 1024" aria-hidden className={`shrink-0 ${className}`}>
      <rect x="48" y="48" width="928" height="928" rx="120" fill="#14261d" />
      <rect x="112" y="112" width="800" height="800" rx="64" fill="#f4c20d" />
      <path d="M238 334.4 346.5 247.6 613 512 346.5 776.4 238 689.6 451.8 512Z" fill="#14261d" />
      <rect x="560" y="628" width="200" height="114" fill="#14261d" />
    </svg>
  );
}
