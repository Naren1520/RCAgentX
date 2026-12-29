import { LinkButton, Wordmark } from "@/shared/ui/controls";

export default function NotFound() {
  return (
    <main className="mx-auto flex min-h-dvh max-w-md flex-col justify-center gap-5 px-5">
      <Wordmark />
      <h1 className="text-3xl">That page does not exist</h1>
      <p className="text-moss">The link may be old, or the address was mistyped.</p>
      <LinkButton href="/app" className="self-start">
        Go to your laptops
      </LinkButton>
    </main>
  );
}
