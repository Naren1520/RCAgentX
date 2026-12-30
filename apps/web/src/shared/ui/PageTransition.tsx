import { ViewTransition, type ReactNode } from "react";

/**
 * Wraps the content of a page so that moving between routes cross-fades
 * instead of cutting. It goes in each `page.tsx`, not in a layout: layouts
 * stay mounted across navigations, so they never enter or leave.
 *
 * The fade itself (`page-fade`) is defined in app/globals.css, where it is
 * also switched off for people who ask for reduced motion. Anything else that
 * changes inside a page (a list loading, a form saving) is left alone.
 */
export function PageTransition({ children }: { children: ReactNode }) {
  return (
    <ViewTransition enter="page-fade" exit="page-fade" default="none">
      {children}
    </ViewTransition>
  );
}
