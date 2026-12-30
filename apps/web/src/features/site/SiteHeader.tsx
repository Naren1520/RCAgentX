import { AuthSwitch } from "./AuthSwitch";
import { LinkButton, Wordmark } from "@/shared/ui/controls";

/** The header of every public page. The other pages are linked from the footer. */
export function SiteHeader() {
  return (
    // Named so a page change leaves the header where it is (see "Page transitions" in globals.css).
    <header className="sticky top-0 z-10 border-b border-line bg-stone" style={{ viewTransitionName: "site-header" }}>
      <div className="flex items-center justify-between gap-3 px-5 py-3 sm:px-8">
        <Wordmark />
        <div className="flex items-center gap-2">
          <AuthSwitch
            layout="flex items-center justify-end gap-2"
            signedOut={
              <>
                <LinkButton href="/login" variant="quiet">
                  Sign in
                </LinkButton>
                <LinkButton href="/signup" variant="signal" className="max-sm:hidden">
                  Create an account
                </LinkButton>
              </>
            }
            signedIn={
              <LinkButton href="/app" variant="signal">
                Open your laptops
              </LinkButton>
            }
          />
        </div>
      </div>
    </header>
  );
}
