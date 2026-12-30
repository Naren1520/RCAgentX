import type { ReactNode } from "react";

/** One grey block standing in for a line of text, a number or a button. */
export function Bone({ className = "" }: { className?: string }) {
  return <span aria-hidden className={`block rounded-control bg-line motion-safe:animate-pulse ${className}`} />;
}

/**
 * Wraps a skeleton so screen readers hear what is loading instead of a row of
 * empty blocks. `what` finishes the sentence "Loading …".
 */
export function Skeleton({ what, className = "", children }: { what: string; className?: string; children: ReactNode }) {
  return (
    <div role="status" className={className}>
      <span className="sr-only">Loading {what}…</span>
      {children}
    </div>
  );
}

/** Rows of a list: a status square, a name and a smaller line under it. */
export function ListSkeleton({ what, rows = 3 }: { what: string; rows?: number }) {
  return (
    <Skeleton what={what}>
      {Array.from({ length: rows }, (_, i) => (
        <div key={i} className="flex items-center gap-3 px-4 py-3">
          <Bone className="size-2.5 shrink-0" />
          <div className="flex-1">
            <Bone className={`h-4 ${i % 2 ? "w-1/2" : "w-2/3"}`} />
            <Bone className="mt-2 h-3 w-2/5" />
          </div>
        </div>
      ))}
    </Skeleton>
  );
}

/** A bordered card with a heading and a few lines, the shape of a form or a panel. */
export function CardSkeleton({ what, lines = 3 }: { what: string; lines?: number }) {
  return (
    <Skeleton what={what} className="border border-line bg-paper p-5 sm:p-7">
      <Bone className="h-7 w-1/2" />
      {Array.from({ length: lines }, (_, i) => (
        <Bone key={i} className={`mt-4 h-4 ${["w-full", "w-5/6", "w-2/3"][i % 3]}`} />
      ))}
      <Bone className="mt-6 h-11 w-40" />
    </Skeleton>
  );
}
