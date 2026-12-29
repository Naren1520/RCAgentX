"use client";

import { useEffect, useRef, type ReactNode } from "react";

type From = "up" | "left" | "right" | "zoom";

/**
 * Shows its children with a short movement the first time they scroll into
 * view. The styles are in globals.css (.reveal); without JavaScript, or with
 * reduced motion, the content is simply there.
 */
export function Reveal({
  children,
  from = "up",
  delay = 0,
  className = "",
  as: Tag = "div",
}: {
  children: ReactNode;
  from?: From;
  /** Milliseconds to wait, for staggering siblings. */
  delay?: number;
  className?: string;
  as?: "div" | "li" | "section" | "figure";
}) {
  const ref = useRef<HTMLElement | null>(null);

  useEffect(() => {
    const el = ref.current;
    if (!el) return;
    if (!("IntersectionObserver" in window)) {
      el.dataset.in = "true";
      return;
    }
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((e) => e.isIntersecting)) {
          el.dataset.in = "true";
          observer.disconnect();
        }
      },
      { threshold: 0.15, rootMargin: "0px 0px -8% 0px" },
    );
    observer.observe(el);
    return () => observer.disconnect();
  }, []);

  return (
    <Tag
      // One ref type serves every tag this renders.
      ref={ref as never}
      data-from={from}
      className={`reveal ${className}`}
      style={delay ? { transitionDelay: `${delay}ms` } : undefined}
    >
      {children}
    </Tag>
  );
}
