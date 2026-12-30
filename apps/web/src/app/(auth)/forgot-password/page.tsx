import type { Metadata } from "next";
import Link from "next/link";
import { ForgotPasswordForm } from "@/features/auth/forms";
import { PageTransition } from "@/shared/ui/PageTransition";

export const metadata: Metadata = { title: "Reset password" };

export default function Page() {
  return (
    <PageTransition>
      <>
        <h1 className="text-3xl">Reset your password</h1>
        <p className="mt-3 mb-8 text-moss">Enter your email and we will send a link to choose a new one.</p>
        <ForgotPasswordForm />
        <p className="mt-8 border-t border-line pt-5 text-sm"><Link href="/login" className="font-semibold underline underline-offset-4">Back to sign in</Link></p>
      </>
    </PageTransition>
  );
}
