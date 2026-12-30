import type { Metadata } from "next";
import Link from "next/link";
import { SignupForm } from "@/features/auth/forms";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = { title: "Create account" };

export default function Page() {
  return (
    <PageTransition>
      <>
        <h1 className="text-3xl">Create your account</h1>
        <p className="mt-3 mb-8 text-moss">One account for every laptop you want to reach.</p>
        <SignupForm />
        <p className="mt-8 border-t border-line pt-5 text-sm">Already have an account? <Link href="/login" className="font-semibold underline underline-offset-4">Sign in</Link></p>
      </>
    </PageTransition>
  );
}
