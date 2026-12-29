import { LinkButton, Wordmark } from "@/shared/ui/controls";

/** The header of every public page. The other pages are linked from the footer. */
export function SiteHeader() {
  return (
    <header className="sticky top-0 z-10 border-b border-line bg-stone">
      <div className="flex items-center justify-between gap-3 px-5 py-3 sm:px-8">
        <Wordmark />
        <div className="flex items-center gap-2">
          <LinkButton href="/login" variant="quiet">
            Sign in
          </LinkButton>
          <LinkButton href="/signup" variant="signal" className="max-sm:hidden">
            Create an account
          </LinkButton>
        </div>
      </div>
    </header>
  );
}
