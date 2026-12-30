import type { Metadata } from "next";
import Link from "next/link";
import { LoginForm } from "@/features/auth/forms";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = { title: "Sign in" };

export default function Page() {
  return (
    <PageTransition>
      <>
        <h1 className="text-3xl">Sign in</h1>
        <p className="mt-3 mb-8 text-moss">Pick up where your laptop left off.</p>
        <LoginForm />
        <p className="mt-8 border-t border-line pt-5 text-sm">New here? <Link href="/signup" className="font-semibold underline underline-offset-4">Create an account</Link></p>
      </>
    </PageTransition>
  );
}
